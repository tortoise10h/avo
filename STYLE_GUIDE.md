# STYLE_GUIDE.md — avo TUI Design

Minimalist inline TUI inspired by an avocado. Every screen must look calm, fast to scan, and uncluttered.

## Avocado Palette

| Token | Hex | Role |
|---|---|---|
| Primary Green | `#83C092` | Outer frame border, `avo` brand, `❯` cursor, active row, filled values, `[✓]` toggles |
| Secondary Cream | `#E8D4A2` | `{placeholders}`, focused field label, flags, keybinding hints, focused live-preview token |
| Ink on Green | `#151C18` | Text on `#83C092` fills (active `select` pill, active editor chip) |
| Ink on Cream | `#1A160E` | Text on `#E8D4A2` fills (focused token in live preview) |
| Moss Divider | `#3A4740` | Subtle horizontal `─` dividers |
| Bright Text | `#F2EFE6` | Command binary, focused input value, screen title |
| Body Text | `#D9D5C9` | Default readable text & active row description |
| Muted Text | `#7F8F84` | Unfocused field labels, file paths |
| Dim Text | `#5A685F` | Descriptions, `$ ` prefix, help labels, disabled/omitted flags |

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
