# STYLE_GUIDE.md — avo TUI Design

Minimalist inline TUI inspired by an avocado. Every screen must look calm, fast to scan, and uncluttered.

## Avocado Palette

`avo` adapts automatically to dark and light terminal backgrounds via Bubble Tea v2 `tea.RequestBackgroundColor` / `tea.BackgroundColorMsg` and `lipgloss.LightDark`.

| Token | Dark Hex | Light Hex | Role |
|---|---|---|---|
| Primary Green | `#83C092` | `#3B7A50` | Outer frame border, `avo` brand, `❯` cursor, active row, filled values, `[✓]` toggles |
| Secondary Cream / Ochre | `#E8D4A2` | `#9A6B16` | `{placeholders}`, focused field label, keybinding hints |
| Ink on Green | `#151C18` | `#F7FAF7` | Text on green accent fills (active `select` pill, active editor chip) |
| Focused Token Fill / Ink | `#E8D4A2` / `#1A160E` | `#EFE0B6` / `#2A2112` | Focused token highlight in `$ ...` live preview |
| Moss Divider | `#3A4740` | `#C8D1CA` | Subtle horizontal `─` dividers |
| Bright Text | `#F2EFE6` | `#1A221D` | Command binary, focused input value, screen title |
| Body Text | `#D9D5C9` | `#2E3832` | Default readable text |
| Muted Text | `#7F8F84` | `#5E6E64` | Unfocused field labels, file paths, flags, active command description |
| Dim Text | `#5A685F` | `#8C9A91` | `$ ` prefix, help labels, placeholders, disabled/omitted flags |

## Layout Rules
- **Inline only**: never use `AltScreen`. The TUI appears directly below the user's prompt so prior terminal output stays visible.
- **Full terminal width**: span `m.width` (minimum floor `60` cols; no artificial 96-col cap).
- **Single outer frame**: one `lipgloss.RoundedBorder()` in `#83C092` with `Padding(0, 2)`. **No nested boxes inside.** Separate sections with a single `─` divider or a blank line.
- **Native terminal background**: never fill the frame or preview area with an opaque background color — let the user's terminal theme show through cleanly.

## Minimalism Rules (Strict)
- **No tags** in command lists.
- **No metadata clutter**: no `Step X/Y`, no `commands.json` path, no `inline mode`, no `schema v1`, no `shell: ...`, no `saves to avo history`.
- **No type pills** (`text`, `select`, `bool`, `file`) next to form fields — let the control itself communicate its type.
- **No warning banners or button bars** that duplicate the bottom keybinding help line.
- **Typography over background blocks**: avoid putting background rectangles on inputs, tokens, or buttons. Reserve solid background fills strictly for:
  1. Active option in a `select` row (`#83C092` bg)
  2. Currently focused value in the `$ ...` live preview (`#E8D4A2` bg)
  3. Currently focused token chip in `avo edit` (`#83C092` bg)

## Visual Patterns
- **Header**: `avo / <screen-or-command>` (or `avo  ❯ search commands...` with `1/5` right-aligned on Search).
- **Search list**: full-width command names (no fixed description column) so natural-language names stay readable; the active command's optional description and `$ ...` template appear below a `─` divider.
- **Live preview**: prefixed with dim `$ `, updated on every keystroke/toggle.
- **Selection**: `❯ ` in `#83C092` bold; no full-row background block needed.
- **Help footer**: one single quiet line at the bottom (`↑↓ move   ↵ select   esc quit`), cream keys + dim labels.

## Approved Visual References
Inspect `screenshots/` before implementing any screen:
- [01-search.png](screenshots/01-search.png) — Search list + bottom template preview
- [02-form.png](screenshots/02-form.png) — Typed parameter form + live preview
- [03-file-picker.png](screenshots/03-file-picker.png) — Inline `file` fuzzy picker
- [04-confirm.png](screenshots/04-confirm.png) — Confirm preview + `+ pipe`
- [05-save.png](screenshots/05-save.png) — `avo save` from shell history
- [06-token-edit.png](screenshots/06-token-edit.png) — Token-based parameterizer
- [07-last.png](screenshots/07-last.png) — `avo last` recent runs

Reference Go mockup code lives on branch `mockup/tui`.
