package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	content := "# Windows\r\n" +
		"\r\n" +
		"windows:\r\n" +
		"  - name: editor\r\n" +
		"    command:  vim .  \r\n" +
		"  # indented comment\n" +
		"  - name: queue\n" +
		"    command: php artisan queue:work\n" +
		"  - name: shell\n" +
		"  - name: api server.v2\n" +
		"    command: 'npm run dev # not a comment' # a comment\n" +
		"  - name: \"a: b\"\n" +
		"    command: yes\n" +
		"  - name: empty\n" +
		"    command:\n" +
		"  - name: folded\n" +
		"    command: >-\n" +
		"      FOO=1\n" +
		"      npm test\n" +
		"  - {name: last, command: tail -f log}" // No trailing newline.

	windows, focus, err := parseConfig(strings.NewReader(content))
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}

	want := []window{
		{name: "editor", command: "vim ."},
		{name: "queue", command: "php artisan queue:work"},
		{name: "shell", command: ""},
		{name: "api server.v2", command: "npm run dev # not a comment"},
		{name: "a: b", command: "yes"},
		{name: "empty", command: ""},
		{name: "folded", command: "FOO=1 npm test"},
		{name: "last", command: "tail -f log"},
	}

	if !reflect.DeepEqual(windows, want) {
		t.Errorf("windows = %#v\nwant %#v", windows, want)
	}

	if focus != 0 {
		t.Errorf("focus = %d, want 0", focus)
	}
}

func TestParseConfigFocus(t *testing.T) {
	content := "focus: logs\nwindows:\n  - name: editor\n  - name: logs\n  - name: shell\n"

	_, focus, err := parseConfig(strings.NewReader(content))
	if err != nil || focus != 1 {
		t.Errorf("focus = %d, err = %v; want 1, nil", focus, err)
	}
}

func TestParseConfigErrors(t *testing.T) {
	tests := []struct {
		content string
		want    string
	}{
		{"", ".tex.yml defines no windows"},
		{"# only comments\n\n", ".tex.yml defines no windows"},
		{"windows:\n", ".tex.yml defines no windows"},
		{"windows: []\n", ".tex.yml defines no windows"},
		{"focus: a\n", ".tex.yml defines no windows"},
		{"windows:\n  - name: a\n\t- name: b\n", ".tex.yml:2: found a tab character that violates indentation"},
		{"- name: a\n", ".tex.yml:1: expected a mapping with 'windows'"},
		{"windows:\n  - name: a\nfocsu: a\n", ".tex.yml:3: unknown key 'focsu'"},
		{"windows:\n  - name: a\n    cmd: vim\n", ".tex.yml:3: unknown key 'cmd'"},
		{"windows: editor\n", ".tex.yml:1: 'windows' must be a list"},
		{"windows:\n  - editor\n", ".tex.yml:2: window must be a mapping with 'name'"},
		{"windows:\n  - command: vim .\n", ".tex.yml:2: window name is empty"},
		{"windows:\n  - name: ''\n", ".tex.yml:2: window name is empty"},
		{"windows:\n  - name: [a]\n", ".tex.yml:2: 'name' must be a string"},
		{"windows:\n  - name: a\n    command: {x: y}\n", ".tex.yml:3: 'command' must be a string"},
		{"windows:\n  - name: a\n    command: |\n      one\n      two\n", ".tex.yml:3: 'command' must be one line"},
		{"windows:\n  - name: a\n  - name: b\n  - name: a\n", ".tex.yml:4: duplicate window 'a'"},
		{"windows:\n  - name: a\n    name: b\n", ".tex.yml:3: duplicate key 'name'"},
		{"windows:\n  - name: a\nwindows:\n  - name: b\n", ".tex.yml:3: duplicate key 'windows'"},
		{"focus: b\nwindows:\n  - name: a\n", ".tex.yml:1: focus window 'b' is not defined"},
		{"focus: [a]\nwindows:\n  - name: a\n", ".tex.yml:1: 'focus' must be a string"},
	}

	for _, test := range tests {
		_, _, err := parseConfig(strings.NewReader(test.content))
		if err == nil || err.Error() != test.want {
			t.Errorf("parseConfig(%q) error = %v, want %q", test.content, err, test.want)
		}
	}
}

func TestReadConfig(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		_, _, found, err := readConfig(t.TempDir())
		if found || err != nil {
			t.Errorf("found = %v, err = %v; want false, nil", found, err)
		}
	})

	t.Run("broken symlink is missing", func(t *testing.T) {
		directory := t.TempDir()
		if err := os.Symlink("nowhere", filepath.Join(directory, ".tex.yml")); err != nil {
			t.Fatal(err)
		}

		_, _, found, err := readConfig(directory)
		if found || err != nil {
			t.Errorf("found = %v, err = %v; want false, nil", found, err)
		}
	})

	t.Run("directory", func(t *testing.T) {
		directory := t.TempDir()
		if err := os.Mkdir(filepath.Join(directory, ".tex.yml"), 0o755); err != nil {
			t.Fatal(err)
		}

		_, _, found, err := readConfig(directory)
		if !found || err != errCannotReadConfig {
			t.Errorf("found = %v, err = %v; want true, %v", found, err, errCannotReadConfig)
		}
	})

	t.Run("valid", func(t *testing.T) {
		directory := t.TempDir()
		writeFile(t, directory, ".tex.yml", "windows:\n  - name: one\n    command: vim\n")

		windows, _, found, err := readConfig(directory)
		if !found || err != nil || len(windows) != 1 {
			t.Errorf("windows = %v, found = %v, err = %v", windows, found, err)
		}
	})
}

func TestFormatConfigRoundTrips(t *testing.T) {
	windows := []window{
		{name: "main editor", command: "vim ."},
		{name: "a: b", command: "echo a: b # not a comment"},
		{name: "test", command: "[ -f .env ] && npm test"},
		{name: "quote", command: `'single' "double"`},
		{name: "yes", command: "yes"},
		{name: "1", command: "-t x --help"},
		{name: "shell"},
	}

	content, err := formatConfig(windows)
	if err != nil {
		t.Fatalf("formatConfig: %v", err)
	}

	if !strings.HasPrefix(string(content), configHeader+"\n") {
		t.Errorf("content does not start with the header:\n%s", content)
	}

	parsed, focus, err := parseConfig(strings.NewReader(string(content)))
	if err != nil {
		t.Fatalf("parseConfig: %v\n%s", err, content)
	}

	if !reflect.DeepEqual(parsed, windows) || focus != 0 {
		t.Errorf("round trip = %#v, focus %d\nwant %#v\ncontent:\n%s", parsed, focus, windows, content)
	}
}

func TestWriteConfig(t *testing.T) {
	windows := []window{{name: "one"}}

	t.Run("new", func(t *testing.T) {
		directory := t.TempDir()

		if err := writeConfig(directory, windows); err != nil {
			t.Fatalf("writeConfig: %v", err)
		}

		parsed, _, found, err := readConfig(directory)
		if !found || err != nil || !reflect.DeepEqual(parsed, windows) {
			t.Errorf("windows = %v, found = %v, err = %v", parsed, found, err)
		}
	})

	t.Run("existing file", func(t *testing.T) {
		directory := t.TempDir()
		writeFile(t, directory, ".tex.yml", "keep")

		if err := writeConfig(directory, windows); err != errConfigExists {
			t.Errorf("err = %v, want %v", err, errConfigExists)
		}

		if content, _ := os.ReadFile(filepath.Join(directory, ".tex.yml")); string(content) != "keep" {
			t.Errorf("content = %q", content)
		}
	})

	t.Run("broken symlink", func(t *testing.T) {
		directory := t.TempDir()
		if err := os.Symlink("nowhere", filepath.Join(directory, ".tex.yml")); err != nil {
			t.Fatal(err)
		}

		if err := writeConfig(directory, windows); err != errConfigExists {
			t.Errorf("err = %v, want %v", err, errConfigExists)
		}

		if _, err := os.Lstat(filepath.Join(directory, "nowhere")); err == nil {
			t.Error("followed the symlink")
		}
	})
}

func writeFile(t *testing.T, directory, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
