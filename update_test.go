package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testAsset = "tex-linux-amd64"

// release serves a fake GitHub API and release download for tag, with files
// keyed by asset name.
func release(t *testing.T, tag string, files map[string]string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			fmt.Fprintf(w, `{"tag_name": %q}`, tag)
			return
		}

		content, ok := files[strings.TrimPrefix(r.URL.Path, "/download/"+tag+"/")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		fmt.Fprint(w, content)
	}))
	t.Cleanup(server.Close)

	return server
}

func checksum(content string) string {
	sum := sha256.Sum256([]byte(content))

	return hex.EncodeToString(sum[:])
}

// testUpdater targets a symlink to an installed binary holding "old", and
// returns the updater and the installed binary's path.
func testUpdater(t *testing.T, server *httptest.Server, current string) (updater, string) {
	t.Helper()

	directory := t.TempDir()
	installed := filepath.Join(directory, "tex")
	link := filepath.Join(directory, "link")

	if err := os.WriteFile(installed, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(installed, link); err != nil {
		t.Fatal(err)
	}

	return updater{
		client:      server.Client(),
		latestURL:   server.URL + "/latest",
		downloadURL: server.URL + "/download",
		version:     current,
		executable:  link,
		asset:       testAsset,
	}, installed
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != want {
		t.Errorf("%s = %q, want %q", path, data, want)
	}
}

// assertOnlyFile checks that no temporary files were left next to path.
func assertOnlyFile(t *testing.T, path string) {
	t.Helper()

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if name := entry.Name(); name != filepath.Base(path) && name != "link" {
			t.Errorf("unexpected file %s", name)
		}
	}
}

func TestUpdateReplacesBinary(t *testing.T) {
	server := release(t, "v1.1.0", map[string]string{
		checksumsFile: checksum("other") + "  tex-darwin-arm64\n" + checksum("new") + "  " + testAsset + "\n",
		testAsset:     "new",
	})
	u, installed := testUpdater(t, server, "v1.0.0")

	var stdout bytes.Buffer
	if err := u.update(&stdout); err != nil {
		t.Fatal(err)
	}

	if got := stdout.String(); got != "Updated tex from v1.0.0 to v1.1.0.\n" {
		t.Errorf("stdout = %q", got)
	}

	assertFile(t, installed, "new")
	assertOnlyFile(t, installed)

	info, err := os.Lstat(u.executable)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink was replaced: %v, %v", info, err)
	}

	if info, err := os.Stat(installed); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("installed mode = %v, %v", info, err)
	}
}

func TestUpdateAlreadyLatest(t *testing.T) {
	server := release(t, "v1.0.0", nil)
	u, installed := testUpdater(t, server, "v1.0.0")

	var stdout bytes.Buffer
	if err := u.update(&stdout); err != nil {
		t.Fatal(err)
	}

	if got := stdout.String(); got != "Already up to date (v1.0.0).\n" {
		t.Errorf("stdout = %q", got)
	}

	assertFile(t, installed, "old")
}

func TestUpdateErrors(t *testing.T) {
	tests := []struct {
		name    string
		version string
		files   map[string]string
		want    string
	}{
		{
			name:    "development build",
			version: "v1.0.0-3-gabc1234-dirty",
			want:    "development build; update with git pull && make build",
		},
		{
			name:    "missing checksums",
			version: "v1.0.0",
			files:   map[string]string{testAsset: "new"},
			want:    "cannot download checksums.txt: HTTP 404 Not Found",
		},
		{
			name:    "asset not in checksums",
			version: "v1.0.0",
			files:   map[string]string{checksumsFile: checksum("new") + "  tex-darwin-arm64\n"},
			want:    "no checksum for tex-linux-amd64 in v1.1.0",
		},
		{
			name:    "missing asset",
			version: "v1.0.0",
			files:   map[string]string{checksumsFile: checksum("new") + "  " + testAsset + "\n"},
			want:    "cannot download tex-linux-amd64: HTTP 404 Not Found",
		},
		{
			name:    "checksum mismatch",
			version: "v1.0.0",
			files: map[string]string{
				checksumsFile: checksum("expected") + "  " + testAsset + "\n",
				testAsset:     "corrupt",
			},
			want: "checksum mismatch for tex-linux-amd64",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := release(t, "v1.1.0", test.files)
			u, installed := testUpdater(t, server, test.version)

			var stdout bytes.Buffer
			err := u.update(&stdout)
			if err == nil || err.Error() != test.want {
				t.Errorf("error = %v, want %q", err, test.want)
			}

			if stdout.Len() != 0 {
				t.Errorf("stdout = %q", stdout.String())
			}

			assertFile(t, installed, "old")
			assertOnlyFile(t, installed)
		})
	}
}

func TestUpdateLatestReleaseUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	u, installed := testUpdater(t, server, "v1.0.0")

	err := u.update(&bytes.Buffer{})
	if err == nil || err.Error() != "cannot check latest release: HTTP 404 Not Found" {
		t.Errorf("error = %v", err)
	}

	assertFile(t, installed, "old")
}

func TestUpdatePermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	server := release(t, "v1.1.0", map[string]string{
		checksumsFile: checksum("new") + "  " + testAsset + "\n",
		testAsset:     "new",
	})
	u, installed := testUpdater(t, server, "v1.0.0")

	directory := filepath.Dir(installed)
	if err := os.Chmod(directory, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0o755) })

	want := "cannot replace " + installed + ": permission denied (try sudo tex update)"
	if err := u.update(&bytes.Buffer{}); err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}

	assertFile(t, installed, "old")
}

func TestFindChecksum(t *testing.T) {
	checksums := []byte("AAAA  tex-darwin-arm64\nbbbb *tex-linux-amd64\n\nmalformed\n")

	if got, ok := findChecksum(checksums, "tex-darwin-arm64"); !ok || got != "aaaa" {
		t.Errorf("darwin = %q, %v", got, ok)
	}

	if got, ok := findChecksum(checksums, "tex-linux-amd64"); !ok || got != "bbbb" {
		t.Errorf("binary-mode linux = %q, %v", got, ok)
	}

	if _, ok := findChecksum(checksums, "tex-linux"); ok {
		t.Error("matched a prefix")
	}
}
