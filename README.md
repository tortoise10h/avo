# avo

An inline, minimalist terminal command runner written in Go with Charm (`bubbletea/v2`, `lipgloss/v2`).

## Why
Shell fuzzy history (`Ctrl+R`) is fast, but it only stores literal static commands. Re-running a long `docker run`, `kubectl`, `ffmpeg`, or `ssh` command with different ports, passwords, or files forces tedious manual cursor editing.

`avo` stores reusable **parameterized command templates** in clean JSON:

```sh
docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} [-d] -p {dest_port}:3306 [-v {volume}] mysql:{image_tag}
```

Run `avo`, fuzzy-search the command, fill typed inputs while watching the command assemble live, confirm (or append a one-off `| jq`), and execute.

## Core Features
- **Inline TUI**: renders directly under your prompt (no fullscreen hijack).
- **Typed parameters**: `text` (with defaults), `select`, `combobox`, `boolean`, paired optional `flag+val` (e.g. `-v {volume}`), and inline `file` fuzzy picker.
- **Live command preview**: see the final command update on every keystroke or toggle.
- **One-off pipe/append**: tack on `| jq .` or extra flags at confirmation without changing the template.
- **Zero-friction capture (`avo save`)**: grabs your last unexpanded command from Fish/Zsh/Bash history.
- **Run history (`avo last [N]`)**: deduplicated recent 20 runs for instant re-run or re-edit.
- **Agent-friendly JSON**: stored in `~/.config/avo/commands.json` so humans and coding agents can easily read or generate templates.

## Planned CLI
```sh
avo                   # inline fuzzy search -> form -> confirm -> run
avo save              # capture last command from shell history (or: avo save "<cmd>")
avo edit <name>       # token-based quick parameterization
avo last [N]          # re-run latest command or pick from last N runs
```

## Project Docs
- [goal.org](goal.org) — Full roadmap & milestones
- [STYLE_GUIDE.md](STYLE_GUIDE.md) — Avocado TUI design guide & palette
- [AGENTS.md](AGENTS.md) — Architecture, constraints & agent instructions
- `screenshots/` — Visual reference for all 7 TUI screens (static prototype on branch `mockup/tui`)
