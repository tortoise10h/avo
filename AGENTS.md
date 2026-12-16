# AGENTS.md — avo

`avo` is an inline Go TUI CLI for saving, parameterizing, previewing, and running complex terminal commands.

## Tech Stack
- **Go 1.26+** (`module github.com/tortoise10h/avo`)
- **Charm v2 only**: `charm.land/bubbletea/v2` and `charm.land/lipgloss/v2` (do **not** use deprecated `github.com/charmbracelet/*` v1).
- **Bubble Tea / Lipgloss v2 gotchas**:
  - `Model.View()` returns `tea.View` via `tea.NewView(s)` (`AltScreen` defaults to `false` — keep it `false`).
  - `lipgloss.Style.Width(w)` sets the **total outer width including border and padding**.

## Source of Truth
- **Roadmap**: [goal.org](goal.org) — implement incrementally on `main`, one milestone/slice at a time.
- **TUI Taste & Colors**: [STYLE_GUIDE.md](STYLE_GUIDE.md) and `screenshots/01-search.png`..`07-last.png` (**must read before touching any UI**).
- **Static TUI Reference**: git branch `mockup/tui` (inspect with `git show mockup/tui:internal/ui/model.go`).

## Scope Boundary
- Built for complex, multi-parameter commands (`docker`, `kubectl`, `ffmpeg`, `ssh`, `curl`, `pg_dump`).
- Out of scope: shell builtins (`cd`, `export`) and simple daily commands (`git status`).

## Architecture & Guardrails
- **Suggested package layout**: `main.go`, `internal/config`, `internal/store`, `internal/template`, `internal/runner`, `internal/history`, `internal/ui`.
- **Inline TUI only**: never enable `AltScreen`.
- **JSON storage**: `~/.config/avo/commands.json` — clean, strict, human- and AI-agent-friendly JSON schema (no bespoke DSL).
- **Paired optional flags**: represent both standalone flags (`-d`) and paired flag+value options (`-v {volume}`) in the schema so toggling a flag OFF removes both the flag and its argument cleanly.
- **Low-friction capture (`avo save`)**:
  - Default (no args or `--last`): read the last command directly from Fish/Zsh/Bash history so `$ENV_VAR` stays unexpanded and users avoid quote-escaping bugs.
  - Explicit form: `avo save "<raw command>"`.
- **Safe TTY execution (`internal/runner`)**:
  - Fully exit/teardown Bubble Tea (restoring cooked terminal mode) **before** spawning the child process.
  - Wire `os.Stdin`, `os.Stdout`, `os.Stderr` directly so interactive commands (`ssh`, `docker exec -it`, `psql`) work properly.
  - Run through the user's configured shell (`fish`/`zsh`/`bash`) so aliases/functions work, with interactive mode (`-i`) configurable to avoid slow shell startup latency.
- **Run history**: keep the latest 20 executed commands deduplicated (`avo last`, `avo last <N>`).
- **Single-pass ANSI highlighting**: always tokenize raw template text in one pass before applying Lipgloss styles — never run regexes over already-styled ANSI strings.

## Workflow & Verification
- Work incrementally in small, tested commits on `main` (or feature branches per milestone).
- After changes, run `go test ./...` and `go build .` (do not commit the compiled `avo` binary).
- For UI changes, verify exact column alignment across narrow and wide widths (e.g. `80` and `140` cols) and check for leaked ANSI sequences.
