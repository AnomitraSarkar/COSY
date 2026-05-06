# COSY

> A Go-based terminal UI code editor with integrated file explorer, Git panel, and embedded terminal — blending the best of Vim and Emacs into a single, focused TUI.

```
┌─────────────────────────────────────────────────────────────────┐
│  tabs: main.go  explorer.go  model.go                          │
├──────────────┬──────────────────────────────────────────────────┤
│ 󰙅  cosy      │  1  package main                                │
│  ↑ .. (bsp)  │  2                                               │
│ ─────────── │  3  import (                                      │
│ ▾ internal   │  4      "fmt"                                    │
│   ▾ editor   │  5      "os"                                     │
│     editor.go│  6  )                                            │
│   ▾ explorer │                                                   │
│     explr.go │                                                   │
│   ▸ model    │                                                   │
├──────────────┴──────────────┬───────────────────────────────────┤
│  Git: main ↑0 ↓2            │  $ go build ./...                 │
│  M  internal/editor/...     │  $ ./cosy .                       │
│  ?? README.md               │                                   │
└─────────────────────────────┴───────────────────────────────────┘
│  main.go  Go  Ln 1, Col 1                           12:34  main │
```

## Philosophy

Cosy is built around a single idea: **your editor should stay out of your way**.

Most TUI editors are either minimal (no Git, no terminal) or heavy (LSP servers, plugin managers, config languages). Cosy occupies the middle ground — a self-contained binary that opens in any directory and immediately gives you a file tree, a real editing surface, an embedded shell, and Git status, all keyboard-driven and laid out on one screen.

The editing model is a **deliberate mix of Vim and Emacs**:

- **Vim motions** are available on demand (`Ctrl+V` to toggle). `h/j/k/l`, word jumps, `dd`, `yy`, `gg/G`, undo — muscle memory transfers instantly.
- **Normal-mode editing** works like a modern editor when Vim mode is off: arrow keys, `Home/End`, `PgUp/PgDn`, auto-indent on `Enter`, and `Ctrl+S` to save — no mode switching required.
- **Emacs-style panel focus** with `Ctrl+` chords lets you jump between explorer, editor, terminal, and Git without reaching for the mouse.

Everything is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). No config files, no plugins, no daemon processes. One binary, one terminal window.

---

## Features

| Feature | Details |
|---|---|
| **File Explorer** | Tree view with expand/collapse, hidden-file toggle, new file (`a`), delete (`d`), re-root (`O`) |
| **Code Editor** | Syntax highlighting via [Chroma](https://github.com/alecthomas/chroma) for 30+ languages, block cursor, auto-indent, undo |
| **Vim Mode** | Toggle with `Ctrl+V` — motions, operators, yank/paste, undo |
| **Tabs / Buffers** | Multiple open files, fuzzy buffer picker (`Ctrl+B`), `Alt+1-9` direct jump |
| **Integrated Terminal** | Full PTY shell embedded in the bottom panel |
| **Git Panel** | Branch list, checkout, stage all, commit, push, pull — all without leaving the editor |
| **Zen Mode** | `Ctrl+R` fullscreens the active panel for distraction-free work |
| **Status Bar** | File language, cursor position, branch name, live clock |
| **Mouse Support** | Click to focus panels, click files to open, scroll the editor |

---

## Keyboard Shortcuts

### Global

| Key | Action |
|---|---|
| `Ctrl+Q` | Quit |
| `Ctrl+S` | Save current file (prompts for name if unsaved) |
| `Ctrl+F` | Focus **File Explorer** |
| `Ctrl+E` | Focus **Editor** |
| `Ctrl+G` | Focus **Git** panel |
| `Ctrl+`` ` / `Ctrl+\` / `Ctrl+J` | Toggle **Terminal** panel |
| `Ctrl+T` | New tab |
| `Ctrl+W` | Close current tab |
| `Ctrl+N` / `Ctrl+Tab` | Next tab |
| `Ctrl+P` / `Ctrl+Shift+Tab` | Previous tab |
| `Alt+1` … `Alt+9` | Jump to tab by number |
| `Ctrl+B` | Open buffer picker (fuzzy filter, `1-9` to pick) |
| `Ctrl+V` | Toggle **Vim mode** in editor |
| `Ctrl+R` | Toggle **Zen mode** (fullscreen active panel) |
| `Ctrl+/` / `Ctrl+?` | Toggle help overlay |

### File Explorer

| Key | Action |
|---|---|
| `j` / `↓` | Move cursor down |
| `k` / `↑` | Move cursor up |
| `gg` | Jump to top of tree |
| `G` | Jump to bottom of tree |
| `l` / `→` | Expand directory / open file |
| `h` / `←` | Collapse directory / move to parent dir |
| `Enter` | Toggle directory / open file (opens all selected) |
| `Space` | Select / deselect item |
| `a` | Create new file in current directory |
| `r` | Rename file or directory |
| `d` | Delete file or directory (confirmation dialog) |
| `.` | Toggle hidden files |
| `O` | Re-root explorer at selected directory |
| `Backspace` / `-` | Navigate up to parent directory |

### Editor — Normal Mode

| Key | Action |
|---|---|
| `↑ ↓ ← →` | Move cursor |
| `Home` / `End` | Start / end of line |
| `PgUp` / `PgDn` | Scroll by page |
| `Enter` | Insert newline (auto-indented) |
| `Tab` | Insert 4 spaces |
| `Backspace` | Delete backward (joins lines at column 0) |
| `Delete` | Delete forward |

### Editor — Vim Mode (`Ctrl+V` to toggle)

**Motion**

| Key | Action |
|---|---|
| `h j k l` | Left / down / up / right |
| `w` | Next word start |
| `b` | Previous word start |
| `e` | Word end |
| `0` | Start of line |
| `$` | End of line |
| `^` | First non-whitespace |
| `gg` | Top of file |
| `G` | Bottom of file |

**Editing**

| Key | Action |
|---|---|
| `x` | Delete character under cursor |
| `X` | Delete character before cursor |
| `dd` | Delete (cut) current line |
| `dw` | Delete to next word start |
| `d$` | Delete to end of line |
| `d0` | Delete to start of line |
| `yy` | Yank (copy) current line |
| `p` | Paste yanked line below |
| `P` | Paste yanked line above |
| `u` | Undo |
| `Esc` | Clear pending operator |

### Git Panel

| Key | Action |
|---|---|
| `j` / `↓` | Move down branch list |
| `k` / `↑` | Move up branch list |
| `Enter` | Checkout selected branch |
| `Ctrl+A` | Stage all changes (`git add -A`) |
| `Ctrl+C` | Open commit message input, `Enter` to confirm |
| `Ctrl+B` | Open merge branch picker — select a branch and `Enter` to merge into current |
| `Ctrl+P` | Push to remote |
| `Ctrl+F` | Pull from remote |

---

## Build from Source

**Prerequisites**

- Go 1.21 or later
- A terminal with true-color support (iTerm2, Alacritty, Kitty, Windows Terminal, etc.)

**Clone and build**

```sh
git clone https://github.com/your-username/cosy.git
cd cosy
go build -o cosy .
```

**Run**

```sh
# Open in current directory
./cosy

# Open a specific directory
./cosy /path/to/project
```

**Install to PATH**

```sh
go install .
# Then run from anywhere:
cosy
```

**Run without installing**

```sh
go run . /path/to/project
```

---

## Dependencies

| Package | Purpose |
|---|---|
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | Elm-architecture TUI framework |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | Layout and styling |
| [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | Viewport component |
| [alecthomas/chroma](https://github.com/alecthomas/chroma) | Syntax highlighting |
| [creack/pty](https://github.com/creack/pty) | PTY for embedded terminal |

---

## License

Apache 2.0 — see [LICENSE](LICENSE).
