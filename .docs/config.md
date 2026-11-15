# `.tex.yml`

A `.tex.yml` file in the directory where you run `tex` defines that project's windows. When it exists, it **replaces** the built-in layout completely: no `editor`, `opencode`, `terminal`, or auto-detected windows are created unless the file lists them.

## Creating one

Run `tex init` to write the layout tex would otherwise detect for this directory, then edit it:

```bash
tex init      # prints: Created .tex.yml.
```

`tex init` never overwrites an existing `.tex.yml` (it fails with `tex: .tex.yml already exists`), does not start a session, and does not need tmux or the layout's tools installed.

## Example

```yaml
# Windows open in this order.
focus: editor

windows:
  - name: editor
    command: vim .
  - name: ai
    command: opencode
  - name: shell
  - name: queue
    command: php artisan queue:work
  - name: api server
    command: npm run dev
```

## Format

The file is YAML. The top level is a mapping with these keys:

| Key | Required | Meaning |
| --- | --- | --- |
| `windows` | Yes | List of windows, opened in list order. |
| `focus` | No | Name of the window selected when tex attaches. Defaults to the first window. |

Each window is a mapping with these keys:

| Key | Required | Meaning |
| --- | --- | --- |
| `name` | Yes | Window name. Must be unique. Spaces, dots and colons are allowed. |
| `command` | No | Command typed into the window's shell. Missing, empty or `null` opens a plain interactive shell. |

- Unknown keys are errors, so typos such as `cmd:` are caught.
- Whitespace around names and commands is trimmed.
- Values keep their literal text: `command: yes` runs `yes`, and `name: 1` names a window `1`.
- A command must be a single line. A folded scalar (`>-`) may span several lines in the file because it joins them into one.
- Every window starts in the project directory.

Standard YAML quoting rules apply. Quote a command when it contains `: ` or ` #`, or when it starts with a character such as `[`, `{`, `*`, `&`, `!`, `|`, `>`, `'`, `"`, `%`, or `@`:

```yaml
  - name: build
    command: 'make # keep this'
  - name: test
    command: "[ -f .env ] && npm test"
```

Commands are typed into the window's shell exactly as written, so shell aliases, functions, `&&`, and environment prefixes (`FOO=1 npm run dev`) all work.

## Lookup

tex only reads `.tex.yml` from the exact current directory. It does not search parent directories, the Git root, or any global location. Other spellings such as `.tex.yaml` are not read.

## Applying changes

If the session is already running, `tex` attaches to it and ignores `.tex.yml`. To apply edits:

```bash
tex stop && tex
```

## Errors

tex validates the whole file before creating a session. Any of these errors stops tex without creating a session:

| Problem | Message |
| --- | --- |
| Invalid YAML | `tex: .tex.yml:2: <parser message>` |
| The top level is not a mapping | `tex: .tex.yml:1: expected a mapping with 'windows'` |
| An unknown key | `tex: .tex.yml:3: unknown key 'cmd'` |
| A key repeats in one mapping | `tex: .tex.yml:3: duplicate key 'name'` |
| `windows` is not a list | `tex: .tex.yml:1: 'windows' must be a list` |
| A window is not a mapping | `tex: .tex.yml:2: window must be a mapping with 'name'` |
| `name`, `command` or `focus` is not a string | `tex: .tex.yml:2: 'name' must be a string` |
| A command spans several lines | `tex: .tex.yml:3: 'command' must be one line` |
| The window name is missing or empty | `tex: .tex.yml:2: window name is empty` |
| A window name repeats | `tex: .tex.yml:4: duplicate window 'editor'` |
| `focus` names no window | `tex: .tex.yml:1: focus window 'logs' is not defined` |
| The file contains no windows | `tex: .tex.yml defines no windows` |
| `.tex.yml` is not a readable file | `tex: cannot read .tex.yml` |

Invalid-YAML messages and line numbers come from the YAML parser and may point at the line before the actual mistake.

## Dependencies

tex does not check that the programs in `.tex.yml` commands are installed. A missing program shows up as `command not found` in its window. Only `tmux` is required.

## Security

tex runs `.tex.yml` commands without asking. Before running `tex` in a repository you did not write, read its `.tex.yml`, just as you would read its `package.json` scripts.
