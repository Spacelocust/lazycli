# Lazycli

![lazycli — run a command, act on its rows with your own keys](docs/assets/banner.png)

![CI](https://github.com/Spacelocust/lazycli/actions/workflows/ci.yml/badge.svg)
![Latest release](https://img.shields.io/github/v/release/Spacelocust/lazycli)

A terminal UI that runs a command you register in `config.yml`, shows its output as
rows, and lets you act on the selected row with config-driven key bindings — delete,
open in an editor, change directory, and more. No shell is involved: actions run as
direct argument arrays.

## Demo

![Demo: browse command output as rows, open the key-help overlay, create a Move key binding, and use it](docs/assets/demo.gif)

## Install

Linux and macOS (amd64/arm64):

```bash
curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh
```

The installer detects your OS/architecture, resolves the latest release, downloads the
matching archive, verifies its sha256 checksum against the release's `checksums.txt`,
and installs the binary into `~/.local/bin` — no sudo. It installs only the binary: it
does not manage config and never touches your files. It warns if the install directory
is not on your `PATH`.

After install, create your config and try Lazycli:

```bash
# Creates the Global config with Starter config content and opens it in your
# editor; then run the starter profile:
lazycli config edit
lazycli ls
```

`lazycli config edit` creates the config at the per-OS **Global config** path (see
[Configuration](#configuration-configyml)) and opens it in your editor. Upgrades rerun
the same installer: only the binary is replaced, and existing files are never
overwritten.

Pin a specific version by passing the release tag. Locally:

```bash
./scripts/install.sh v0.2.0
```

Or through the one-liner:

```bash
curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh -s -- v0.2.0
```

Use `-b <dir>` to install into a different directory, e.g.
`./scripts/install.sh -b "$HOME/bin"`.

### Windows

The install script is POSIX-only. On Windows, download the Windows zip
(`lazycli_<version>_windows_<arch>.zip`) from the
[releases page](https://github.com/Spacelocust/lazycli/releases), extract `lazycli.exe`,
and put it somewhere on your `PATH`. Then run:

```bash
lazycli.exe config edit   # creates %AppData%\lazycli\config.yml with starter content
lazycli.exe ls            # try the starter profile
```

`lazycli.exe config edit` creates `%AppData%\lazycli\config.yml` with **Starter
config** content and opens it in your editor — the same first-run path as on Linux and
macOS.

## Requirements

- Go 1.25 or newer (to build)
- [just](https://github.com/casey/just) (for the development recipes)
- A terminal for the TUI

## Build and run

```bash
go build -o lazycli ./cmd/lazycli
./lazycli config edit   # first run only: create the Global config and edit it
./lazycli ls -al
```

- The config is loaded from the **Global config** path (see
  [Configuration](#configuration-configyml)), not the current directory. The directory
  you run from remains the initial **Workspace** for actions.
- No config yet: exits with `no config found at <path>; run "lazycli config edit" to
  create one`.
- The arguments are the command invocation. It selects the profile whose
  `registered_commands` match it exactly (whitespace-normalized). For example
  `./lazycli ls -al` selects the profile that registers `ls -al`.
- `./lazycli --version` (first argument position only) prints the version, commit,
  and build date, then exits: `dev` with empty commit and date for unstamped local
  builds; release binaries are stamped from the release tag.
- No arguments: exits with `no command provided`.
- Unknown invocation: exits with `command not registered: <command>`.
- Invalid `config.yml`: exits before the TUI with an error naming the profile,
  binding, field, and reason.

## Configuration (`config.yml`)

The **Config** lives in one per-user location — the **Global config** — shared across
all directories; it is not loaded from the current directory:

| OS | Global config path |
|---|---|
| Linux | `$XDG_CONFIG_HOME/lazycli/config.yml` (default `~/.config/lazycli/config.yml`) |
| macOS | `~/Library/Application Support/lazycli/config.yml` |
| Windows | `%AppData%\lazycli\config.yml` |

Set `LAZYCLI_CONFIG` to a file path to override the location for every command; a
relative value resolves against the invocation directory, and an empty value is treated
as unset. `lazycli help` shows the effective path.

First run: `lazycli config edit` creates the file (including parent directories) with
**Starter config** content — a minimal working `ls` **Profile** — and opens it in your
editor: `$VISUAL`, then `$EDITOR`, then a platform default (`vi` on Linux/macOS,
`notepad` on Windows). Lazycli waits for the editor to exit and validates the file
afterwards, so GUI editors may need a wait flag (e.g. `EDITOR="code --wait"`). An
invalid edit stays on disk exactly as saved, with a parse error; re-run `config edit`
to fix it. `lazycli create keybinding` adds a **Key binding** to an existing **Profile**
through guided prompts.

Upgrading from v0.1.0: the old per-directory `config.yml` (**Local config**) is no
longer read — silently, with no automatic migration. Move your content to the **Global
config** path yourself; the schema is unchanged, so existing content stays valid. The
invocation directory remains the initial **Workspace** for actions.

A complete example (mirrors the profiles in this repo):

```yaml
profiles:
  - name: ls
    registered_commands:          # invocations that select this profile
      - ls -1
      - ls -a
      - ls
    key_bindings:
      - key: d
        label: delete             # optional; blank/omitted falls back to the command
        command: rm -rf $0
        confirm: true             # optional, default false: ask before running
      - key: o
        command: nano $0
        interactive: true         # optional, default false: hand the terminal to the command
      - key: u
        command: cd $0            # exact "cd $N" = Move: change the logical directory

  - name: ls -l
    registered_commands: [ls -al, ls -l]
    lines_to_skip: 1              # drop the first output line ("total N") from the Rows
    show_header: true             # optional, default false: show skipped lines as a header
    key_bindings:
      - key: d
        command: rm -rf $8
        confirm: true
      - key: o
        command: nano $8
        interactive: true
      - key: u
        command: cd $8

  - name: podman ps
    registered_commands: [podman ps, podman ps -a]
    lines_to_skip: 1              # skip the column-header line
    show_header: true             # ...but keep it visible above the list
    key_bindings:
      - key: d
        command: podman rm ${0}   # ${N} = exactly field N, even in last position
        confirm: true
```

### Profile fields

| Field | Meaning |
|---|---|
| `name` | Profile name (duplicate names are allowed). |
| `registered_commands` | Invocations that select this profile. Duplicates (after whitespace normalization) are rejected anywhere in the file. |
| `key_bindings` | The profile's keys. May be empty (read-only profile). |
| `lines_to_skip` | Drop the first N output lines from the Rows. Must be >= 0. |
| `show_header` | `true` renders the skipped lines as a static, non-selectable header above the list. Row indexing is unchanged. Default `false`. |

### Key binding fields

| Field | Meaning |
|---|---|
| `key` | One printable, non-whitespace character, or a named key: `enter`, `esc`, `tab`, `shift+tab`, `backspace`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdown`, `delete`, `insert`, `f1`–`f12`. Case-sensitive. Exact duplicates within one profile are rejected; `ctrl+c` is reserved. |
| `label` | Help label. Optional; blank or omitted falls back to the command text. |
| `command` | The action, as direct argv (no shell). See *Placeholders* and *Move* below. |
| `confirm` | `true`/`false` only (exact lowercase). Default `false`. Shows a confirmation modal before running. |
| `interactive` | `true`/`false` only (exact lowercase). Default `false`. Hands the terminal to the command (for editors, shells, full-screen tools). |

The YAML is strict: unknown fields, duplicate mapping keys, and second documents are
rejected. `confirm` and `interactive` accept only exact lowercase `true`/`false` —
`yes`, `True`, quoted values, and numbers are rejected.

### Placeholders

Placeholders insert fields of the selected row into the command. Fields are
**zero-based** and whitespace-separated.

| Form | Position | Meaning |
|---|---|---|
| `$N` | not last | Exactly field N. |
| `$N` | last | **Trailing placeholder**: field N *through the end of the row*, as one argument. Preserves repeated/trailing spaces, so filenames with spaces survive. Final `$0` = the whole row. |
| `${N}` | any | Exactly field N, always — including in last position. |

Rules: a placeholder must occupy a whole argument; indices use canonical decimal
notation (no leading zeros) from `0` to `2147483647`; any other `$` form is rejected
when the config loads.

Example — row `a1b2c3  nginx  Up 2 hours  myweb` (fields: `0=a1b2c3 1=nginx 2=Up 3=2 4=hours 5=myweb`):

| Command | Argument passed |
|---|---|
| `podman rm ${0}` | `a1b2c3` |
| `podman rm $0` | `a1b2c3  nginx  Up 2 hours  myweb` (whole row) |
| `podman rm $0 --force` | `a1b2c3` (not last, so exactly field 0) |
| `echo $2` | `Up 2 hours  myweb` (field 2 through end of row) |

Use `${N}` for columnar output (`podman ps`, `ls -l`) when you want one field; use
final `$N` when the rest of the row *is* the target (plain `ls`, filenames with
spaces).

### Move (`cd $N`)

Only the exact form `cd $N` is a Move. The target must be an existing directory;
relative targets resolve against the current logical directory. A successful Move
changes the directory used for the next refresh and later actions — the process
working directory never changes, and a failed Move leaves it unchanged. Every other
`cd` form (including `cd ${N}`) is rejected at load.

### Background vs interactive actions

- **Background** (default): no stdin, successful stdout is discarded, stderr is
  included in the error message on failure.
- **Interactive** (`interactive: true`): the TUI yields the terminal to the child,
  which inherits terminal I/O and owns input until it exits. The TUI is restored
  before the exit result is reported. Interactive programs need a capable terminal
  type — if nano/vim complain about the terminal, start lazycli with
  `TERM=xterm-256color ./lazycli ...`.

## Using the TUI

### Keys

| Key | Action |
|---|---|
| `↑` / `k`, `↓` / `j` | Move selection up / down |
| `←` / `h` / `pgup` / `b` / `u` | Previous page |
| `→` / `l` / `pgdn` / `f` / `d` | Next page |
| `g` / `home`, `G` / `end` | Jump to start / end |
| `r` | Refresh rows (re-runs the registered command in the current directory) |
| `?` | Open the full Help overlay (from idle, unless the profile claims `?`) |
| `q` / `esc` | Quit (`esc` first closes the overlay or cancels a confirmation) |
| `ctrl+c` | Always quit |
| profile keys | Your configured bindings — they **override** the defaults on conflict (e.g. binding `d` replaces the default next-page `d`) |

The bottom line shows short help for the current profile plus the core keys.
Filtering is disabled.

### Help overlay

`?` opens a full-screen help view listing the enabled bindings with key, label,
command, and confirmation columns. `?` or `esc` closes it, `q`/`ctrl+c` quit,
`↑`/`↓` scroll one row and `pgup`/`pgdown` scroll one page when the content
overflows. Opening help never runs an action or a refresh, and any error banner
stays visible above it.

### Confirmation

With `confirm: true`, a modal freezes the selected row and the prepared command
before anything runs. `y`/`enter` executes exactly that frozen operation,
`n`/`esc` cancels, `q` is ignored, `ctrl+c` quits.

### Results and errors

- Every successful action causes exactly one refresh in the current logical
  directory — no success popup.
- A failed action shows an error and is never repeated automatically; `r` refreshes
  rows only. A failed refresh shows a distinct error and `r` retries the refresh.
- While work is in progress, action and refresh keys are ignored (no duplicate
  children); `q` cancels and quits except during confirmation, and a duplicate `r`
  during a refresh is ignored.

## Development

```bash
just lint    # golangci-lint run — default linters + gofmt (config: .golangci.yml)
just test    # go test -race ./... — needs a C compiler for the race detector
just build   # go build ./...
```

CI pins golangci-lint v2.16.0 exactly (the golangci-lint-action `version` input,
install-only, then `just lint`). Locally, `just lint` runs whatever `golangci-lint`
is on your `PATH`, so install v2.16.0 to match CI.

Commits must follow [conventional commits](https://www.conventionalcommits.org/):
`fix:` = patch, `feat:` = minor, a breaking-change marker = major. release-please
computes version bumps from these messages, and CI enforces the format with
commitlint on pull requests. A squash-merged PR title becomes the commit message
release-please reads, so PR titles must be conventional too.

Package map: `internal/config` (strict YAML + validation), `internal/action`
(command grammar + row preparation), `internal/command` (immutable `Cmd` + Runner),
`internal/workspace` (logical directory), `internal/ui/keys` (merged keys model),
`internal/ui/models` (the List TUI), `internal/ui` (terminal handoff, messages,
styles).

## Inspiration

Inspired by [jesseduffield/lazycli](https://github.com/jesseduffield/lazycli) — “Turn
static CLI commands into TUIs with ease”, written in Rust. Lazycli is a rewrite of that
idea in Go, with improvements of its own: a per-user Global config, guided key-binding
creation, and safe, comment-preserving config mutation.
