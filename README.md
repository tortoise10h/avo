<p align="center">
  <img src="assets/avo-logo.png" alt="avo" width="360" />
</p>

## Contents

- [Introduction](#introduction)
- [Quick look](#quick-look)
- [Features](#features)
- [Usage](#usage)
- [Keybindings](#keybindings)
- [Installation](#installation)
  - [Quick install (macOS & Linux)](#quick-install-macos--linux)
  - [Install with Go](#install-with-go)
  - [Build from source](#build-from-source)
  - [Homebrew](#homebrew)
- [Configuration](#configuration)
  - [Commands file](#commands-file)
  - [History file](#history-file)
  - [Shell settings](#shell-settings)
- [Tech stack](#tech-stack)
- [Roadmap](#roadmap)
- [Credits](#credits)

## Introduction

avo is an inline terminal command runner written in Go for saving, parameterizing, previewing, and running complex shell commands.

Shell fuzzy history (`Ctrl+R`) has great UX when you want to re-run the exact same command — one trigger, type a few letters, hit Enter. But when you're working with long `docker run`, `kubectl`, `ffmpeg`, `ssh`, or `pg_dump` invocations day by day, you rarely want the exact same arguments twice. You need a different port, a fresh password, another namespace, or a new input file.

Normally, you'd dig through shell history, hold down the arrow keys to hunt down the flag you want to change, delete the old value, and hope you didn't break a quote. Or you'd keep a messy scratchpad of commands in a notes app and copy-paste them back and forth into your terminal.

That's where avo comes in. It lets you store reusable, parameterized command templates in a clean local JSON file. Run `avo` and a lightweight TUI opens right below your prompt — no fullscreen hijack. Fuzzy-search the command you want, fill in typed fields or pick local files while watching the final command assemble live, toggle optional flags on or off, confirm, and run.

avo is built specifically for complex, multi-parameter commands — it doesn't try to replace shell builtins or simple daily commands like `cd` or `git status`.

## Quick look

<img width="1680" height="573" alt="image" src="https://github.com/user-attachments/assets/1cddab9d-9449-4d45-9e5d-e7b69a52f3ac" />

<img width="1675" height="369" alt="image" src="https://github.com/user-attachments/assets/08348f49-7916-49a2-a6e0-f2a3282e708b" />


## Features

- Inline TUI that renders directly under your prompt without hijacking the full terminal screen
- Case-insensitive fuzzy search across command names, tags, descriptions, and templates (with multi-term matching), automatically sorting recently run commands to the top via `last_run_at`
- Typed parameter forms: `text` inputs with defaults, `select` option lists, fuzzy-searchable `combobox` presets with custom free-text fallback, `boolean` flag toggles, and an inline fuzzy `file` picker
- Inline file picker that walks the current directory (skipping `.git`, `node_modules`, `vendor`, and similar noise) and lists explicit `/`, `~/`, and `../` paths on demand
- Toggleable standalone flags (like `-d`) and paired optional flag+value options (like `-v {volume}` or `-vf scale={value}`) — turning one off strips both the flag and its argument cleanly without leaving stray spaces
- Live command preview that updates on every keystroke or toggle and highlights the currently focused parameter
- Optional per-command confirmation screen (`confirm: true`) so you can inspect the final command before it executes
- Built-in execution history (`~/.config/avo/history.json`, latest 20 deduplicated runs) with quick re-runs via `avo last` (alias `avo r`), optional `--confirm` / `-c` preview, and an inline selector via `avo last <N>`
- Safe TTY handoff: completely tears down the TUI before handing off to your shell (`fish`, `zsh`, `bash`, or `sh`) via `syscall.Exec` on Unix, so interactive commands like `ssh`, `docker exec -it`, and `psql` work natively
- Runs through your shell in interactive mode (`-i`) by default so your aliases and shell functions work, with a config toggle to opt out if your shell startup is slow
- Strict, human- and AI-agent-friendly local JSON storage (`~/.config/avo/commands.json`) with no bespoke DSL

## Usage

| Command | Description |
| --- | --- |
| `avo` | Open the inline fuzzy search TUI for saved commands |
| `avo last` / `avo r` | Immediately re-run the most recent command executed via `avo` |
| `avo last -c` / `avo r -c` | Preview and confirm (`--confirm`) the most recent command before re-running |
| `avo last <N>` / `avo r <N>` | Open an inline selector for the last `N` executed commands (supports `-c` / `--confirm`) |
| `avo version` | Print the installed avo version |

## Keybindings

Keyboard shortcuts available across avo:

| Keybinding | Description |
| --- | --- |
| `↑` / `↓` or `Ctrl+P` / `Ctrl+N` | Move selection in search or `avo last <N>` (`j`/`k` also work in `avo last`), switch form fields, or navigate `combobox` / `file` picker results |
| `PgUp` / `PgDn` | Jump a page up or down in search results, `avo last <N>`, or `combobox` / `file` picker |
| `Tab` / `Shift+Tab` | Move to the next or previous form field (also commits/exits open `combobox` or `file` pickers) |
| `←` / `→` | Cycle options in `select` (`h`/`l` also work), or move the cursor in text, `combobox`, and `file` inputs |
| `Space` / `Ctrl+T` | Toggle a `boolean` flag or include/exclude an optional parameter |
| `↵` | Select a command, pick a highlighted `combobox` preset or `file`, submit the form, or run on the confirm screen |
| `Ctrl+A` / `Ctrl+E` (or `Home` / `End`) | Jump to the start or end of the current input |
| `Ctrl+W` / `Ctrl+U` | Delete the previous word, or clear to the start of the line |
| `Esc` | Go back to the previous screen (or quit from search / `avo last`; `q` also quits `avo last`) |
| `Ctrl+C` | Quit avo immediately from any screen |

## Installation

### Quick install (macOS & Linux)

Downloads the latest prebuilt binary from [GitHub Releases](https://github.com/tortoise10h/avo/releases) and verifies its SHA-256 checksum:

```sh
curl -fsSL https://raw.githubusercontent.com/tortoise10h/avo/main/install.sh | sh
```

You can optionally pin a version or custom directory:

```sh
curl -fsSL https://raw.githubusercontent.com/tortoise10h/avo/main/install.sh | AVO_VERSION=v0.1.0 AVO_INSTALL_DIR="$HOME/.local/bin" sh
```

Windows binaries (`.zip`) are available directly on the [Releases](https://github.com/tortoise10h/avo/releases) page.

### Install with Go

Requires [Go](https://go.dev/) 1.26 or newer.

```bash
go install github.com/tortoise10h/avo@latest
```

Run `avo` once and it will auto-initialize an empty `~/.config/avo/commands.json` file. Add your commands there (see [Configuration](#configuration)) and run `avo` again.

### Build from source

```bash
git clone https://github.com/tortoise10h/avo.git
cd avo
make install
```

You can also run `make build` to compile a local `./avo` binary, or `make dev` to run directly with `go run .`.

### Homebrew

*A Homebrew formula isn't published yet — we'll add prebuilt binaries and a tap once the core milestones are complete.*

## Configuration

### Commands file

avo stores your command templates in `~/.config/avo/commands.json` (respecting `$AVO_CONFIG_DIR` first, then `$XDG_CONFIG_HOME/avo`). The file uses a strict, plain JSON schema — easy to edit by hand or let an AI coding agent generate templates for you.

```json
{
  "version": 1,
  "commands": [
    {
      "id": "mysql-docker",
      "name": "mysql-docker",
      "description": "Spin up a local MySQL container with custom port & volume",
      "tags": ["docker", "db"],
      "template": "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} {detached} -p {dest_port}:3306 {volume} mysql:{image_tag}",
      "confirm": true,
      "params": [
        { "key": "name", "type": "text", "default": "mysql" },
        { "key": "password", "type": "text", "default": "secret" },
        { "key": "dest_port", "label": "Host port", "type": "combobox", "default": "3306", "options": ["3306", "3307", "13306"] },
        { "key": "image_tag", "label": "Image tag", "type": "select", "default": "8.4", "options": ["8.4", "8.0", "latest"] },
        { "key": "detached", "label": "Detached", "type": "boolean", "flag": "-d", "default": true },
        { "key": "volume", "label": "Volume", "type": "text", "optional": true, "flag": "-v", "default": "mysql-vol:/var/lib/mysql" }
      ]
    },
    {
      "id": "ffmpeg-compress",
      "name": "ffmpeg-compress",
      "description": "Compress and rescale a local video recording",
      "tags": ["video", "ffmpeg"],
      "template": "ffmpeg -i {input} {scale} {output}",
      "confirm": false,
      "params": [
        { "key": "input", "type": "file" },
        { "key": "scale", "type": "select", "optional": true, "format": "-vf scale={value}", "options": ["1080:-2", "720:-2", "480:-2"], "default": "1080:-2" },
        { "key": "output", "type": "text", "default": "out.mp4" }
      ]
    }
  ]
}
```

Every `{placeholder}` in `template` maps to a parameter in `params`. Double-brace expressions like `{{.Names}}` (used by `docker`/`kubectl` `--format`) and `\{escaped}` tokens are left untouched as literal text. When you execute a command through `avo`, avo automatically records a UTC `last_run_at` timestamp on that command so your most recently used commands float to the top next time you open `avo`.

| Parameter type | What it does |
| --- | --- |
| `text` | Free-text input with an optional `default` value |
| `select` | Pick from a fixed list of `options` |
| `combobox` | Fuzzy-search and pick from preset `options` inline, or type any custom value |
| `boolean` | Toggle a standalone `flag` (e.g. `"-d"`) on or off |
| `file` | Fuzzy-pick a local file or directory path inline |

Any value parameter (`text`, `select`, `combobox`, `file`) can set `"optional": true` along with `"flag"` (e.g. `"-v"` or `"--env="`) or `"format"` (e.g. `"-vf scale={value}"`) so toggling it off omits both the flag and its value cleanly.

### History file

Executed commands are automatically recorded to `~/.config/avo/history.json` (with `0600` permissions) right before shell execution. avo keeps the latest **20** unique commands ordered most-recent first; re-running an older command promotes it to the top without creating duplicates.

```json
{
  "version": 1,
  "entries": [
    {
      "command": "docker run --name mysql -e MYSQL_ROOT_PASSWORD=secret -d -p 3307:3306 mysql:8.4",
      "command_id": "mysql-docker",
      "ran_at": "2026-12-17T14:09:37Z"
    }
  ]
}
```

### Shell settings

Optional runtime preferences live in `~/.config/avo/config.json`:

```json
{
  "shell": "fish",
  "interactive": true
}
```

Supported shells are `fish`, `zsh`, `bash`, and `sh`. When `shell` is omitted, avo auto-detects from `$SHELL` (falling back to `/bin/sh`). Set `"interactive": false` if your shell's interactive startup is slow and you don't need shell aliases or functions.

You can also override settings with environment variables:

| Variable | Description |
| --- | --- |
| `AVO_CONFIG_DIR` | Override the config directory directly (takes precedence over `XDG_CONFIG_HOME`) |
| `AVO_SHELL` | Override the shell used to execute commands (`fish`, `zsh`, `bash`, `sh`) |
| `AVO_SHELL_INTERACTIVE` | Override interactive `-i` shell mode (`true` or `false`) |

## Tech stack

avo is deliberately lightweight:

- **Go** (1.26+) — compiles to a single fast binary with zero runtime dependencies
- **Charm v2** ([Bubble Tea v2](https://charm.land/bubbletea/v2) and [Lipgloss v2](https://charm.land/lipgloss/v2)) for the inline TUI and single-pass ANSI highlighting
- **Cobra** for CLI routing and flags
- **Plain local JSON** on disk — no database, no background daemon, no accounts, no external services
- **Native `syscall.Exec`** handoff on Unix so the executed command owns your terminal directly

## Roadmap

avo is being built incrementally — see [goal.org](goal.org) for the full milestone checklist. Coming up next:

- One-off pipe/append field in the confirmation step (e.g. tacking on `| jq .` or `--dry-run` without changing the template)
- Low-friction command capture straight from Fish/Zsh/Bash history (`avo save`)
- Interactive TUI command creator and token-based quick parameterizer (`avo new`, `avo edit`)
- Official `avo.schema.json` for editor autocomplete and repo-local `.avo.json` project runbooks
- Optional shell integration hooks (Fish, Zsh, Bash) and dynamic command-backed options

## Credits

avo is inspired by the speed of Fish's `Ctrl+R` fuzzy history search and command snippet runners like [pet](https://github.com/knqyf263/pet) and [navi](https://github.com/denisidoro/navi), paired with a calm, uncluttered inline TUI built on [Charm](https://charm.sh).
