package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The .tex.yml format is specified in .docs/config.md. Keep the two in sync.

const configFile = ".tex.yml"

var (
	errCannotReadConfig  = errors.New("cannot read " + configFile)
	errCannotWriteConfig = errors.New("cannot write " + configFile)
	errConfigExists      = errors.New(configFile + " already exists")
	errNoWindows         = errors.New(configFile + " defines no windows")
)

const configHeader = `# tex layout. Windows open in this order, and the first one is selected.
# Add "focus: <name>" to select another window. Apply edits with: tex stop && tex
`

// readConfig parses the .tex.yml in directory. found is false when the file
// does not exist, in which case the built-in layout applies. focus is the
// index of the window to select before attaching.
func readConfig(directory string) (windows []window, focus int, found bool, err error) {
	path := filepath.Join(directory, configFile)

	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, false, nil
	}

	if err != nil || !info.Mode().IsRegular() {
		return nil, 0, true, errCannotReadConfig
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, 0, true, errCannotReadConfig
	}
	defer file.Close()

	windows, focus, err = parseConfig(file)

	return windows, focus, true, err
}

// parseConfig validates the whole file and returns its windows in order and
// the index of the focused window.
func parseConfig(r io.Reader) ([]window, int, error) {
	var document yaml.Node

	if err := yaml.NewDecoder(r).Decode(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, 0, errNoWindows
		}

		return nil, 0, syntaxError(err)
	}

	root := document.Content[0]
	if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" {
		return nil, 0, errNoWindows
	}

	if root.Kind != yaml.MappingNode {
		return nil, 0, configError(root, "expected a mapping with 'windows'")
	}

	var windows []window
	var focusNode *yaml.Node

	err := eachField(root, func(key, value *yaml.Node) (err error) {
		switch key.Value {
		case "windows":
			windows, err = parseWindows(value)
		case "focus":
			focusNode = value
		default:
			err = configError(key, "unknown key '%s'", key.Value)
		}

		return err
	})
	if err != nil {
		return nil, 0, err
	}

	if len(windows) == 0 {
		return nil, 0, errNoWindows
	}

	if focusNode == nil {
		return windows, 0, nil
	}

	focus, err := scalar(focusNode, "focus")
	if err != nil {
		return nil, 0, err
	}

	for index, w := range windows {
		if w.name == focus {
			return windows, index, nil
		}
	}

	return nil, 0, configError(focusNode, "focus window '%s' is not defined", focus)
}

func parseWindows(node *yaml.Node) ([]window, error) {
	if node.Kind == yaml.ScalarNode && node.ShortTag() == "!!null" {
		return nil, nil
	}

	if node.Kind != yaml.SequenceNode {
		return nil, configError(node, "'windows' must be a list")
	}

	seen := map[string]bool{}
	windows := []window{}

	for _, item := range node.Content {
		if item.Kind != yaml.MappingNode {
			return nil, configError(item, "window must be a mapping with 'name'")
		}

		var w window
		hasName := false

		err := eachField(item, func(key, value *yaml.Node) (err error) {
			switch key.Value {
			case "name":
				hasName = true
				w.name, err = scalar(value, "name")
			case "command":
				w.command, err = scalar(value, "command")
				if err == nil && strings.ContainsAny(w.command, "\r\n") {
					err = configError(value, "'command' must be one line")
				}
			default:
				err = configError(key, "unknown key '%s'", key.Value)
			}

			return err
		})
		if err != nil {
			return nil, err
		}

		if !hasName || w.name == "" {
			return nil, configError(item, "window name is empty")
		}

		if seen[w.name] {
			return nil, configError(item, "duplicate window '%s'", w.name)
		}

		seen[w.name] = true
		windows = append(windows, w)
	}

	return windows, nil
}

// eachField calls visit for every key and value of mapping, rejecting
// repeated keys.
func eachField(mapping *yaml.Node, visit func(key, value *yaml.Node) error) error {
	seen := map[string]bool{}

	for index := 0; index+1 < len(mapping.Content); index += 2 {
		key, value := mapping.Content[index], mapping.Content[index+1]

		if seen[key.Value] {
			return configError(key, "duplicate key '%s'", key.Value)
		}

		seen[key.Value] = true

		if err := visit(key, value); err != nil {
			return err
		}
	}

	return nil
}

// scalar returns node's text, trimmed. Values such as `yes` or `1` keep their
// literal text, and a null value is empty.
func scalar(node *yaml.Node, field string) (string, error) {
	if node.Kind != yaml.ScalarNode {
		return "", configError(node, "'%s' must be a string", field)
	}

	if node.ShortTag() == "!!null" {
		return "", nil
	}

	return strings.TrimSpace(node.Value), nil
}

func configError(node *yaml.Node, format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", configFile, node.Line, fmt.Sprintf(format, args...))
}

// syntaxError rewrites the parser's "yaml: line 3: message" as
// ".tex.yml:3: message".
func syntaxError(err error) error {
	message := strings.TrimPrefix(err.Error(), "yaml: ")

	if rest, ok := strings.CutPrefix(message, "line "); ok {
		if line, text, ok := strings.Cut(rest, ": "); ok {
			return fmt.Errorf("%s:%s: %s", configFile, line, text)
		}
	}

	return fmt.Errorf("%s: %s", configFile, message)
}

// formatConfig renders windows as .tex.yml content.
func formatConfig(windows []window) ([]byte, error) {
	type configWindow struct {
		Name    string `yaml:"name"`
		Command string `yaml:"command,omitempty"`
	}

	config := struct {
		Windows []configWindow `yaml:"windows"`
	}{}

	for _, w := range windows {
		config.Windows = append(config.Windows, configWindow{Name: w.name, Command: w.command})
	}

	var buffer bytes.Buffer
	buffer.WriteString(configHeader + "\n")

	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)

	if err := encoder.Encode(config); err != nil {
		return nil, err
	}

	if err := encoder.Close(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

// writeConfig creates .tex.yml in directory. It never replaces an existing
// file, including a broken symlink.
func writeConfig(directory string, windows []window) error {
	content, err := formatConfig(windows)
	if err != nil {
		return errCannotWriteConfig
	}

	path := filepath.Join(directory, configFile)

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return errConfigExists
	}

	if err != nil {
		return errCannotWriteConfig
	}

	_, err = file.Write(content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(path)

		return errCannotWriteConfig
	}

	return nil
}
