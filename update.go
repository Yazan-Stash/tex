package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// version is set at build time with -ldflags "-X main.version=...". Release
// builds carry their tag, such as v1.2.0.
var version = "dev"

const repository = "Yazan-Stash/tex"

// checksumsFile lists the SHA-256 of every binary in a release, in
// sha256sum format.
const checksumsFile = "checksums.txt"

var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// updater replaces a release binary with the latest GitHub release. Its URLs
// and target are fields so tests can point them at a local server.
type updater struct {
	client      *http.Client
	latestURL   string // GitHub API endpoint for the latest release.
	downloadURL string // Prefix of release assets, followed by /<tag>/<file>.
	version     string
	executable  string // Path of the running binary; symlinks are followed.
	asset       string // Release file for this OS and architecture.
}

func newUpdater() (updater, error) {
	executable, err := os.Executable()
	if err != nil {
		return updater{}, fmt.Errorf("cannot locate tex: %w", err)
	}

	return updater{
		client:      &http.Client{Timeout: 2 * time.Minute},
		latestURL:   "https://api.github.com/repos/" + repository + "/releases/latest",
		downloadURL: "https://github.com/" + repository + "/releases/download",
		version:     version,
		executable:  executable,
		asset:       "tex-" + runtime.GOOS + "-" + runtime.GOARCH,
	}, nil
}

func (u updater) update(stdout io.Writer) error {
	if !releaseVersion.MatchString(u.version) {
		return errors.New("development build; update with git pull && make build")
	}

	var latest struct {
		Tag string `json:"tag_name"`
	}

	body, err := u.get(u.latestURL)
	if err == nil {
		err = json.Unmarshal(body, &latest)
	}
	if err == nil && latest.Tag == "" {
		err = errors.New("no tag in response")
	}
	if err != nil {
		return fmt.Errorf("cannot check latest release: %w", err)
	}

	if latest.Tag == u.version {
		fmt.Fprintf(stdout, "Already up to date (%s).\n", u.version)

		return nil
	}

	checksums, err := u.get(u.downloadURL + "/" + latest.Tag + "/" + checksumsFile)
	if err != nil {
		return fmt.Errorf("cannot download %s: %w", checksumsFile, err)
	}

	want, ok := findChecksum(checksums, u.asset)
	if !ok {
		return fmt.Errorf("no checksum for %s in %s", u.asset, latest.Tag)
	}

	binary, err := u.get(u.downloadURL + "/" + latest.Tag + "/" + u.asset)
	if err != nil {
		return fmt.Errorf("cannot download %s: %w", u.asset, err)
	}

	if sum := sha256.Sum256(binary); hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("checksum mismatch for %s", u.asset)
	}

	target, err := filepath.EvalSymlinks(u.executable)
	if err != nil {
		return fmt.Errorf("cannot locate tex: %w", err)
	}

	if err := replaceFile(target, binary); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("cannot replace %s: permission denied (try sudo tex update)", target)
		}

		return fmt.Errorf("cannot replace %s: %w", target, err)
	}

	fmt.Fprintf(stdout, "Updated tex from %s to %s.\n", u.version, latest.Tag)

	return nil
}

func (u updater) get(url string) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	request.Header.Set("User-Agent", "tex/"+u.version)

	response, err := u.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", response.Status)
	}

	return io.ReadAll(response.Body)
}

// findChecksum returns the hex SHA-256 of name from sha256sum output.
func findChecksum(checksums []byte, name string) (string, bool) {
	scanner := bufio.NewScanner(bytes.NewReader(checksums))

	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), true
		}
	}

	return "", false
}

// replaceFile atomically replaces target with an executable holding data,
// using a temporary file in the same directory.
func replaceFile(target string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(target), ".tex-update-*")
	if err != nil {
		return err
	}

	name := temporary.Name()
	defer os.Remove(name)

	_, err = temporary.Write(data)
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(name, 0o755)
	}
	if err == nil {
		err = os.Rename(name, target)
	}

	return err
}
