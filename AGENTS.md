# AGENTS.md

## Project Overview

`tex` is a small Go command that creates or attaches to a tmux development session for the exact directory from which it is invoked. `make build` compiles it to `./tex`, which is git-ignored and available globally through this symlink:

```text
/usr/local/bin/tex -> /Users/yazanstash/personal/Code/tex/tex
```

Keep the command generic. Do not add assumptions tied to one application or repository.

## Command Interface

```text
tex          Create the current directory's session, or attach if it exists.
tex init     Write the detected built-in layout to .tex.yml for editing.
tex stop     Stop the current directory's session.
tex update   Replace a release binary with the latest GitHub release.
tex version  Print `tex <version>`. Also `tex -v` and `tex --version`.
```

Any other arguments print `Usage: tex [init|stop|update|version]` and exit 1. `init`, `update` and `version` do not require tmux.

The project directory is the exact physical current working directory, not the Git root. The session name is the directory basename with every character other than letters, digits, `_` and `-` replaced by underscores. Basename collisions are accepted behavior.

All tmux commands that target a session by name use the exact-match form `=name`. A bare name also matches by prefix, so `foo` would resolve to a running `foobar`.

Attachment intentionally replaces the process with plain `tmux attach-session`. Do not switch clients or force nested tmux sessions. Running `tex` from inside tmux may therefore fail with tmux's normal nested-session warning.

## Versions and Updates

`make` stamps the binary with `-X main.version=$(VERSION)`, which defaults to `git describe --tags --always --dirty`. A build from an exact `vX.Y.Z` tag is a release build; anything else (`v1.2.0-3-gabc1234`, `-dirty`, a bare hash, or `dev` when built without `make`) is a development build.

`tex update` (in `update.go`):

- Refuses development builds with `tex: development build; update with git pull && make build`.
- Reads the latest release tag from the GitHub API for `Yazan-Stash/tex`, without authentication. If it equals the current version, it prints `Already up to date (<version>).`
- Downloads `checksums.txt` and `tex-<GOOS>-<GOARCH>` from that release and verifies the SHA-256 before touching the installed file.
- Follows symlinks from the running executable and atomically renames a temporary file from the same directory over the real file, mode `0755`. It prints `Updated tex from <old> to <new>.`
- Errors: `cannot check latest release: <cause>`, `cannot download <file>: <cause>`, `no checksum for <asset> in <tag>`, `checksum mismatch for <asset>`, `cannot replace <path>: permission denied (try sudo tex update)`, and `cannot replace <path>: <cause>`. Nothing is replaced after any error.

Release tags must be `vX.Y.Z`; other tags publish binaries that consider themselves development builds.

## Project Layout File

If `.tex.yml` exists in the exact current directory, it fully replaces the built-in layout below. No auto-detection runs. Its format, parsing rules and error messages are specified in [`.docs/config.md`](.docs/config.md); keep that file in sync with the parser.

Key rules for `.tex.yml`:

- YAML with a top-level `windows` list and an optional `focus`. Each window has a required `name` and an optional one-line `command`; a missing or empty command opens a plain shell.
- Unknown keys are errors. Scalars keep their literal text, so `yes` or `1` are not converted.
- The whole file is validated before tmux starts. Invalid YAML, unknown or repeated keys, wrong value types, empty or duplicate names, an undefined `focus`, an empty file, or an unreadable file fail without creating a session.
- Commands are not dependency-checked. Only `tmux` is required.
- The `focus` window, or the first window when `focus` is absent, is selected before attachment.
- An existing session is attached unchanged. Edits apply after `tex stop && tex`.
- There is no parent-directory or global lookup, and no trust prompt.
- `tex init` writes the built-in layout detected for the current directory, generated with the YAML encoder so commands are quoted correctly. It never overwrites an existing `.tex.yml` (including a broken symlink), needs neither tmux nor the layout's tools, and does not start a session. It prints `Created .tex.yml.`; an existing file fails with `tex: .tex.yml already exists`.

## Session Layout

Without a `.tex.yml`, every new session contains these windows:

| Window | Command |
| --- | --- |
| `editor` | `vim .` |
| `opencode` | `opencode` |
| `terminal` | Interactive shell only |

Conditional windows are created in this order:

| Condition | Window | Command |
| --- | --- | --- |
| Current directory is in a Git worktree | `lazygit` | `lazygit` |
| `package.json` defines `scripts.watch` | `watch` | `npm run watch` |
| No `watch`, but `package.json` defines `scripts.dev` | `dev` | `npm run dev` |
| An `artisan` file exists and `composer.json` declares `laravel/pail` | `logs` | `php artisan pail` |
| An `artisan` file exists without `laravel/pail` | `logs` | `tail -f storage/logs/laravel.log` |
| An `artisan` file exists and `composer.json` declares `laravel/horizon` | `horizon` | `php artisan horizon` |

`watch` always takes precedence over `dev`; never run both. Composer packages are detected in both `require` and `require-dev`. Both files are parsed in Go, so detection needs neither `node` nor `php`. An invalid `package.json` is an error; an invalid `composer.json` declares no packages.

## Code Layout

| File | Responsibility |
| --- | --- |
| `main.go` | Arguments, session name, init/stop/version/attach/create flow, error output |
| `config.go` | `.tex.yml` reading, validation, and writing for `tex init` |
| `layout.go` | Built-in layout detection (`detectLayout`) and dependency checks (`defaultLayout`) |
| `tmux.go` | All tmux calls |
| `update.go` | Build version and `tex update` |
| `*_test.go` | Unit tests, plus `integration_test.go` against a real tmux server |

## Implementation Constraints

- Third-party dependencies are allowed when they are pure Go. The binary must stay a single static file (`CGO_ENABLED=0`). YAML parsing uses `go.yaml.in/yaml/v3`; Docker keeps downloaded modules in the `tex-go-mod-cache` volume.
- Never use a local Go toolchain. Build, vet and test only through `make`, which runs everything in Docker (see `Dockerfile`).
- Keep error messages and stdout text exactly as documented here and in `.docs/config.md`. Errors print as `tex: <message>` and exit 1.
- Validate applicable command dependencies of the built-in layout before creating a session.
- Both the built-in layout and `.tex.yml` build the same ordered `[]window`. One loop in `tmux.createSession` creates the windows, targeting them by tmux window ID so names may contain spaces or dots, and sends commands with `send-keys -l --`.
- Remove a partially constructed session when creation fails. Never remove it after creation succeeds, so a non-interactive or nested attach failure leaves the session running.
- Before attachment, select the `focus` window from `.tex.yml`, or otherwise the first window in the list (`editor` for the built-in layout).
- Prefer small inline detection logic. `.tex.yml` is the only configuration file; do not add others or additional runtime files.
- Do not modify or replace the `/usr/local/bin/tex` symlink unless the installation path changes explicitly.

## Verification

Every behavior change needs an automated test. Run everything in Docker:

```bash
make test    # gofmt check, go vet, unit tests, tmux integration tests (Linux)
make build   # cross-compiles ./tex for the host OS and architecture
make dist    # cross-compiles dist/tex-{darwin,linux}-{amd64,arm64} and dist/checksums.txt (git-ignored)
```

`./tex` only runs on the OS that built it. To install on another machine, copy the matching `dist/tex-<os>-<arch>` binary instead.

`.github/workflows/build.yml` runs `make test` and `make dist` on every push to `master` and on `v*` tags. Only a `v*` tag publishes the binaries, as a GitHub Release with the four `tex-<os>-<arch>` files and `checksums.txt` attached. Checkout fetches full history so `git describe` sees the tags.

Integration tests build `tex`, run it in temporary directories against an isolated tmux server (`TMUX_TMPDIR`), and replace `vim`, `opencode`, `lazygit`, `npm`, `php` and `tail` with stubs that log their arguments. Add a case there for any change to session creation, detection, or `.tex.yml` handling.

`update_test.go` serves fake releases with `httptest`; tests never contact GitHub. When changing `tex update`, cover each error message, confirm the installed file is unchanged and no temporary file remains, and confirm a symlinked install keeps its symlink. Docker runs tests as root, which skips the permission test; run it once as a non-root user (`docker run --user 1000:1000 -e HOME=/tmp -e GOCACHE=/tmp/gocache ...`).

When changing detection logic, cover each affected branch, including precedence cases such as a `package.json` containing both `watch` and `dev`.

When changing `.tex.yml` handling, cover:

- A valid file with comments, blank lines, a colon inside a command, an empty or missing command, and names containing spaces or dots. Confirm window order and that the first window is active.
- A `focus` naming a later window. Confirm that window is active.
- A `.tex.yml` inside a Git repository with `package.json` scripts. Only the file's windows should appear.
- CRLF line endings and a missing trailing newline.
- Each error case. Confirm exit status 1, the expected message, and that no session was created.
- For `tex init`: the exact generated file for a detected layout, that the file round-trips through the parser, and that an existing file is left unchanged.

After `make build`, smoke-test the real binary on the host. Use uniquely named temporary directories so no existing session is touched. In a non-interactive agent shell, the final attach is expected to report `open terminal failed: not a terminal`; the completed session should remain available for inspection:

```bash
tmux list-windows -t '=SESSION' -F '#{window_name}:#{window_active}:#{pane_current_command}'
tmux capture-pane -p -t '=SESSION:WINDOW'
tex stop
```
