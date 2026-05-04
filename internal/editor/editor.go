package editor

import (
	"fmt"
	"strings"

	"gotide/internal/styles"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	chromaStyles "github.com/alecthomas/chroma/v2/styles"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// LangExtMap maps file extensions to Chroma lexer names.
var LangExtMap = map[string]string{
	".go":    "Go",
	".py":    "Python",
	".js":    "JavaScript",
	".ts":    "TypeScript",
	".tsx":   "TypeScript",
	".jsx":   "JavaScript",
	".rs":    "Rust",
	".c":     "C",
	".cpp":   "C++",
	".h":     "C",
	".java":  "Java",
	".rb":    "Ruby",
	".sh":    "Bash",
	".bash":  "Bash",
	".zsh":   "Bash",
	".yaml":  "YAML",
	".yml":   "YAML",
	".json":  "JSON",
	".toml":  "TOML",
	".md":    "Markdown",
	".html":  "HTML",
	".css":   "CSS",
	".scss":  "SCSS",
	".sql":   "SQL",
	".proto": "Protobuf",
	".lua":   "Lua",
	".kt":    "Kotlin",
	".swift": "Swift",
	".php":   "PHP",
	".r":     "R",
}

// undoState captures editor state for undo.
type undoState struct {
	Lines []string
	Row   int
	Col   int
}

// Model is the code editor model.
type Model struct {
	Viewport  viewport.Model
	Content   string
	Lines     []string  // raw (unhighlighted) content lines
	HLLines   []string  // highlighted lines (ANSI)
	Filename  string
	Language  string
	Focused   bool
	Width     int
	Height    int
	CursorRow int // 0-based line index
	CursorCol  int // 0-based column index
	VimMode    bool
	VimPending string     // partial multi-key: "g", "d", "y", ""
	YankLine   string     // last yanked line (for p/P)
	UndoStack  []undoState
}

// New creates a new editor model.
func New() Model {
	vp := viewport.New(80, 20)
	return Model{
		Viewport: vp,
		Language: "text",
	}
}

// SetContent sets the content and re-highlights.
func (m *Model) SetContent(content, filename, lang string) {
	m.Content = content
	m.Filename = filename
	m.Language = lang
	m.CursorRow = 0
	m.CursorCol = 0
	m.Lines = strings.Split(content, "\n")
	m.HLLines = highlightLines(content, lang)
	m.rebuildViewport()
	m.Viewport.GotoTop()
}

// Resize updates the viewport dimensions.
func (m *Model) Resize(w, h int) {
	m.Width = w
	m.Height = h
	m.Viewport.Width = w - 4
	m.Viewport.Height = h - 4
	m.rebuildViewport()
}

// rebuildViewport re-renders all lines with cursor highlight and block cursor char.
func (m *Model) rebuildViewport() {
	if len(m.HLLines) == 0 {
		m.Viewport.SetContent(m.Content)
		return
	}

	lineBG := lipgloss.Color("#2C313A")
	cursorBG := styles.ColorYellow

	var sb strings.Builder
	for i, hlLine := range m.HLLines {
		if i == m.CursorRow {
			// Use raw (un-highlighted) line so we can inject block cursor cleanly
			raw := ""
			if i < len(m.Lines) {
				raw = m.Lines[i]
			}
			col := m.CursorCol
			if col > len(raw) {
				col = len(raw)
			}

			before := raw[:col]
			cursorChar := " " // cursor at EOL
			after := ""
			if col < len(raw) {
				cursorChar = string(raw[col])
				after = raw[col+1:]
			}

			// Pad to viewport width
			padLen := m.Viewport.Width - len(before) - 1 - len(after)
			if padLen < 0 {
				padLen = 0
			}

			beforeS := lipgloss.NewStyle().Background(lineBG).Foreground(styles.ColorForeground).Render(before)
			cursorS := lipgloss.NewStyle().Background(cursorBG).Foreground(styles.ColorDark).Bold(true).Render(cursorChar)
			afterS := lipgloss.NewStyle().Background(lineBG).Foreground(styles.ColorForeground).Render(after)
			padS := lipgloss.NewStyle().Background(lineBG).Render(strings.Repeat(" ", padLen))

			sb.WriteString(beforeS + cursorS + afterS + padS)
		} else {
			sb.WriteString(strings.TrimRight(hlLine, "\n"))
		}
		if i < len(m.HLLines)-1 {
			sb.WriteByte('\n')
		}
	}
	m.Viewport.SetContent(sb.String())
}

// scrollToCursor ensures the cursor line is visible in the viewport.
func (m *Model) scrollToCursor() {
	top := m.Viewport.YOffset
	bottom := top + m.Viewport.Height - 1
	if m.CursorRow < top {
		m.Viewport.SetYOffset(m.CursorRow)
	} else if m.CursorRow > bottom {
		m.Viewport.SetYOffset(m.CursorRow - m.Viewport.Height + 1)
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update handles key messages — navigation + full text editing.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.Focused {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.VimMode {
			m.handleVimKey(msg.String())
			return m, nil
		}
		switch msg.Type {
		// ── Navigation ────────────────────────────────────────────
		case tea.KeyUp:
			if m.CursorRow > 0 {
				m.CursorRow--
				m.clampCol()
				m.rebuildViewport()
				m.scrollToCursor()
			}
			return m, nil
		case tea.KeyDown:
			if m.CursorRow < len(m.Lines)-1 {
				m.CursorRow++
				m.clampCol()
				m.rebuildViewport()
				m.scrollToCursor()
			}
			return m, nil
		case tea.KeyLeft:
			if m.CursorCol > 0 {
				m.CursorCol--
			} else if m.CursorRow > 0 {
				m.CursorRow--
				m.CursorCol = len(m.Lines[m.CursorRow])
				m.rebuildViewport()
				m.scrollToCursor()
			}
			return m, nil
		case tea.KeyRight:
			if m.CursorRow < len(m.Lines) {
				lineLen := len(m.Lines[m.CursorRow])
				if m.CursorCol < lineLen {
					m.CursorCol++
				} else if m.CursorRow < len(m.Lines)-1 {
					m.CursorRow++
					m.CursorCol = 0
					m.rebuildViewport()
					m.scrollToCursor()
				}
			}
			return m, nil
		case tea.KeyPgUp:
			m.CursorRow -= m.Viewport.Height
			if m.CursorRow < 0 {
				m.CursorRow = 0
			}
			m.clampCol()
			m.rebuildViewport()
			m.scrollToCursor()
			return m, nil
		case tea.KeyPgDown:
			m.CursorRow += m.Viewport.Height
			if m.CursorRow >= len(m.Lines) {
				m.CursorRow = len(m.Lines) - 1
			}
			m.clampCol()
			m.rebuildViewport()
			m.scrollToCursor()
			return m, nil
		case tea.KeyHome:
			m.CursorCol = 0
			m.rebuildViewport()
			return m, nil
		case tea.KeyEnd:
			if m.CursorRow < len(m.Lines) {
				m.CursorCol = len(m.Lines[m.CursorRow])
			}
			m.rebuildViewport()
			return m, nil

		// ── Editing ───────────────────────────────────────────────
		case tea.KeyRunes:
			m.insertText(string(msg.Runes))
			return m, nil
		case tea.KeySpace:
			m.insertText(" ")
			return m, nil
		case tea.KeyEnter:
			m.insertNewline()
			return m, nil
		case tea.KeyBackspace:
			m.deleteBackward()
			return m, nil
		case tea.KeyDelete:
			m.deleteForward()
			return m, nil
		case tea.KeyTab:
			m.insertText("    ") // 4-space tab
			return m, nil
		}
	}
	// Mouse scroll
	var cmd tea.Cmd
	m.Viewport, cmd = m.Viewport.Update(msg)
	return m, cmd
}

// ── Editing helpers ───────────────────────────────────────────────────────────

func (m *Model) insertText(s string) {
	if m.CursorRow >= len(m.Lines) {
		return
	}
	line := m.Lines[m.CursorRow]
	col := m.CursorCol
	if col > len(line) {
		col = len(line)
	}
	m.Lines[m.CursorRow] = line[:col] + s + line[col:]
	m.CursorCol = col + len(s)
	m.syncContent()
}

func (m *Model) insertNewline() {
	if m.CursorRow >= len(m.Lines) {
		return
	}
	line := m.Lines[m.CursorRow]
	col := m.CursorCol
	if col > len(line) {
		col = len(line)
	}
	// Auto-indent: carry leading whitespace from current line
	indent := leadingWhitespace(line)
	before := line[:col]
	after := line[col:]
	m.Lines[m.CursorRow] = before
	newLine := indent + after
	rest := append([]string{newLine}, m.Lines[m.CursorRow+1:]...)
	m.Lines = append(m.Lines[:m.CursorRow+1], rest...)
	m.CursorRow++
	m.CursorCol = len(indent)
	m.syncContent()
}

func (m *Model) deleteBackward() {
	if m.CursorRow >= len(m.Lines) {
		return
	}
	if m.CursorCol > 0 {
		line := m.Lines[m.CursorRow]
		col := m.CursorCol
		m.Lines[m.CursorRow] = line[:col-1] + line[col:]
		m.CursorCol--
		m.syncContent()
	} else if m.CursorRow > 0 {
		// Join with previous line
		prev := m.Lines[m.CursorRow-1]
		curr := m.Lines[m.CursorRow]
		m.CursorCol = len(prev)
		m.Lines[m.CursorRow-1] = prev + curr
		m.Lines = append(m.Lines[:m.CursorRow], m.Lines[m.CursorRow+1:]...)
		m.CursorRow--
		m.syncContent()
	}
}

func (m *Model) deleteForward() {
	if m.CursorRow >= len(m.Lines) {
		return
	}
	line := m.Lines[m.CursorRow]
	col := m.CursorCol
	if col < len(line) {
		m.Lines[m.CursorRow] = line[:col] + line[col+1:]
		m.syncContent()
	} else if m.CursorRow < len(m.Lines)-1 {
		// Join with next line
		next := m.Lines[m.CursorRow+1]
		m.Lines[m.CursorRow] = line + next
		m.Lines = append(m.Lines[:m.CursorRow+1], m.Lines[m.CursorRow+2:]...)
		m.syncContent()
	}
}

// syncContent rebuilds Content from Lines, re-highlights, and refreshes viewport.
func (m *Model) syncContent() {
	m.Content = strings.Join(m.Lines, "\n")
	m.HLLines = highlightLines(m.Content, m.Language)
	m.rebuildViewport()
	m.scrollToCursor()
}

func leadingWhitespace(s string) string {
	for i, c := range s {
		if c != ' ' && c != '\t' {
			return s[:i]
		}
	}
	if len(s) > 0 {
		return s // whole line is whitespace
	}
	return ""
}

// clampCol ensures cursor column doesn't exceed the current line length.
func (m *Model) clampCol() {
	if m.CursorRow < len(m.Lines) {
		lineLen := len(m.Lines[m.CursorRow])
		if m.CursorCol > lineLen {
			m.CursorCol = lineLen
		}
	}
}

// View renders the editor panel.
func (m Model) View() string {
	inner := m.Viewport.View()
	box := styles.EditorPanelBox(m.Focused, m.Width, m.Height) // purple border
	title := styles.PanelTitleStyle.Render("  " + fileIcon(m.Language) + " " + m.Filename)

	// Cursor position badge — vibrant magenta
	cursorBadge := lipgloss.NewStyle().
		Foreground(styles.ColorMagenta).
		Bold(true).
		Render(fmt.Sprintf("  %d:%d", m.CursorRow+1, m.CursorCol+1))

	titleLine := title + cursorBadge
	if m.VimMode {
		vimBadge := lipgloss.NewStyle().Foreground(styles.ColorPurple).Bold(true).Render("  VIM")
		titleLine = titleLine + vimBadge
	}

	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(strings.Repeat("─", m.Width-4))

	full := titleLine + "\n" + sep + "\n" + inner
	return box.Render(full)
}


// ── Vim mode ──────────────────────────────────────────────────────────────────

// pushUndo saves current state to the undo stack (capped at 50).
func (m *Model) pushUndo() {
	lines := make([]string, len(m.Lines))
	copy(lines, m.Lines)
	m.UndoStack = append(m.UndoStack, undoState{Lines: lines, Row: m.CursorRow, Col: m.CursorCol})
	if len(m.UndoStack) > 50 {
		m.UndoStack = m.UndoStack[1:]
	}
}

// handleVimKey dispatches a vim key press.
func (m *Model) handleVimKey(key string) bool {
	switch m.VimPending {
	case "g":
		if key == "g" {
			m.CursorRow = 0
			m.CursorCol = 0
			m.rebuildViewport()
			m.Viewport.GotoTop()
		}
		m.VimPending = ""
		return true
	case "d":
		switch key {
		case "d":
			m.pushUndo()
			if len(m.Lines) == 1 {
				m.Lines[0] = ""
			} else {
				m.Lines = append(m.Lines[:m.CursorRow], m.Lines[m.CursorRow+1:]...)
				if m.CursorRow >= len(m.Lines) {
					m.CursorRow = len(m.Lines) - 1
				}
			}
			m.clampCol()
			m.syncContent()
		case "w":
			m.pushUndo()
			if m.CursorRow < len(m.Lines) {
				line := m.Lines[m.CursorRow]
				next := nextWordStart(line, m.CursorCol)
				m.Lines[m.CursorRow] = line[:m.CursorCol] + line[next:]
				m.syncContent()
			}
		case "$":
			m.pushUndo()
			if m.CursorRow < len(m.Lines) {
				line := m.Lines[m.CursorRow]
				if m.CursorCol < len(line) {
					m.Lines[m.CursorRow] = line[:m.CursorCol]
					m.syncContent()
				}
			}
		case "0":
			m.pushUndo()
			if m.CursorRow < len(m.Lines) {
				line := m.Lines[m.CursorRow]
				m.Lines[m.CursorRow] = line[m.CursorCol:]
				m.CursorCol = 0
				m.syncContent()
			}
		}
		m.VimPending = ""
		return true
	case "y":
		if key == "y" && m.CursorRow < len(m.Lines) {
			m.YankLine = m.Lines[m.CursorRow]
		}
		m.VimPending = ""
		return true
	}

	// Normal vim commands (no pending prefix)
	switch key {
	case "h":
		if m.CursorCol > 0 {
			m.CursorCol--
			m.rebuildViewport()
		}
	case "l":
		if m.CursorRow < len(m.Lines) && m.CursorCol < len(m.Lines[m.CursorRow]) {
			m.CursorCol++
			m.rebuildViewport()
		}
	case "j":
		if m.CursorRow < len(m.Lines)-1 {
			m.CursorRow++
			m.clampCol()
			m.rebuildViewport()
			m.scrollToCursor()
		}
	case "k":
		if m.CursorRow > 0 {
			m.CursorRow--
			m.clampCol()
			m.rebuildViewport()
			m.scrollToCursor()
		}
	case "w":
		if m.CursorRow < len(m.Lines) {
			line := m.Lines[m.CursorRow]
			next := nextWordStart(line, m.CursorCol)
			if next == m.CursorCol && m.CursorRow < len(m.Lines)-1 {
				m.CursorRow++
				m.CursorCol = 0
			} else {
				m.CursorCol = next
			}
			m.rebuildViewport()
			m.scrollToCursor()
		}
	case "b":
		if m.CursorRow < len(m.Lines) {
			next := prevWordStart(m.Lines[m.CursorRow], m.CursorCol)
			if next == m.CursorCol && m.CursorRow > 0 {
				m.CursorRow--
				m.CursorCol = len(m.Lines[m.CursorRow])
			} else {
				m.CursorCol = next
			}
			m.rebuildViewport()
			m.scrollToCursor()
		}
	case "e":
		if m.CursorRow < len(m.Lines) {
			line := m.Lines[m.CursorRow]
			next := wordEnd(line, m.CursorCol)
			if next == m.CursorCol && m.CursorRow < len(m.Lines)-1 {
				m.CursorRow++
				m.CursorCol = wordEnd(m.Lines[m.CursorRow], 0)
			} else {
				m.CursorCol = next
			}
			m.rebuildViewport()
			m.scrollToCursor()
		}
	case "0":
		m.CursorCol = 0
		m.rebuildViewport()
	case "$":
		if m.CursorRow < len(m.Lines) {
			m.CursorCol = len(m.Lines[m.CursorRow])
			if m.CursorCol > 0 {
				m.CursorCol--
			}
			m.rebuildViewport()
		}
	case "^":
		if m.CursorRow < len(m.Lines) {
			line := m.Lines[m.CursorRow]
			for i, c := range line {
				if c != ' ' && c != '\t' {
					m.CursorCol = i
					m.rebuildViewport()
					return true
				}
			}
			m.CursorCol = 0
			m.rebuildViewport()
		}
	case "G":
		m.CursorRow = len(m.Lines) - 1
		if m.CursorRow < 0 {
			m.CursorRow = 0
		}
		m.clampCol()
		m.rebuildViewport()
		m.scrollToCursor()
	case "x":
		m.pushUndo()
		m.deleteForward()
	case "X":
		m.pushUndo()
		m.deleteBackward()
	case "u":
		if len(m.UndoStack) > 0 {
			state := m.UndoStack[len(m.UndoStack)-1]
			m.UndoStack = m.UndoStack[:len(m.UndoStack)-1]
			m.Lines = make([]string, len(state.Lines))
			copy(m.Lines, state.Lines)
			m.CursorRow = state.Row
			m.CursorCol = state.Col
			m.syncContent()
		}
	case "p":
		if m.YankLine != "" {
			m.pushUndo()
			insert := m.CursorRow + 1
			newLines := make([]string, 0, len(m.Lines)+1)
			newLines = append(newLines, m.Lines[:insert]...)
			newLines = append(newLines, m.YankLine)
			newLines = append(newLines, m.Lines[insert:]...)
			m.Lines = newLines
			m.CursorRow++
			m.CursorCol = 0
			m.syncContent()
		}
	case "P":
		if m.YankLine != "" {
			m.pushUndo()
			newLines := make([]string, 0, len(m.Lines)+1)
			newLines = append(newLines, m.Lines[:m.CursorRow]...)
			newLines = append(newLines, m.YankLine)
			newLines = append(newLines, m.Lines[m.CursorRow:]...)
			m.Lines = newLines
			m.CursorCol = 0
			m.syncContent()
		}
	case "esc":
		m.VimPending = ""
	case "g":
		m.VimPending = "g"
	case "d":
		m.VimPending = "d"
	case "y":
		m.VimPending = "y"
	default:
		return false
	}
	return true
}

// nextWordStart returns the index of the start of the next word after pos.
func nextWordStart(s string, pos int) int {
	n := len(s)
	i := pos
	for i < n && s[i] != ' ' && s[i] != '\t' {
		i++
	}
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// prevWordStart returns the index of the start of the previous/current word.
func prevWordStart(s string, pos int) int {
	if pos <= 0 {
		return 0
	}
	i := pos - 1
	for i > 0 && (s[i] == ' ' || s[i] == '\t') {
		i--
	}
	for i > 0 && s[i-1] != ' ' && s[i-1] != '\t' {
		i--
	}
	return i
}

// wordEnd returns the index of the last char of the current/next word.
func wordEnd(s string, pos int) int {
	n := len(s)
	if n == 0 || pos >= n {
		return pos
	}
	i := pos
	if s[i] == ' ' || s[i] == '\t' {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
	}
	for i < n-1 && s[i+1] != ' ' && s[i+1] != '\t' {
		i++
	}
	return i
}

// HandleMouseClick moves the cursor to the clicked position.
// localX/localY are relative to the editor panel's top-left corner.
func (m *Model) HandleMouseClick(localX, localY int) {
	contentRow := localY - 3 + m.Viewport.YOffset
	contentCol := localX - 1
	if contentRow < 0 {
		contentRow = 0
	}
	if contentRow >= len(m.Lines) {
		contentRow = len(m.Lines) - 1
	}
	if contentRow < 0 {
		contentRow = 0
	}
	if contentCol < 0 {
		contentCol = 0
	}
	if contentRow < len(m.Lines) && contentCol > len(m.Lines[contentRow]) {
		contentCol = len(m.Lines[contentRow])
	}
	m.CursorRow = contentRow
	m.CursorCol = contentCol
	m.rebuildViewport()
	m.scrollToCursor()
}

// highlightLines tokenizes content and returns one string per line with ANSI codes.
func highlightLines(content, lang string) []string {
	highlighted := highlight(content, lang)
	return strings.Split(highlighted, "\n")
}


func fileIcon(lang string) string {
	icons := map[string]string{
		"Go":         "",
		"Python":     "",
		"JavaScript": "",
		"TypeScript": "",
		"Rust":       "",
		"C":          "",
		"C++":        "",
		"Java":       "",
		"Ruby":       "",
		"Bash":       "",
		"YAML":       "",
		"JSON":       "",
		"TOML":       "",
		"Markdown":   "",
		"HTML":       "",
		"CSS":        "",
		"text":       "",
	}
	if icon, ok := icons[lang]; ok {
		return icon
	}
	return ""
}

func highlight(content, lang string) string {
	if lang == "text" || lang == "" {
		return content
	}

	// Use chroma lexers package to get lexer by name
	l := lexers.Get(lang)
	if l == nil {
		l = lexers.Fallback
	}

	style := chromaStyles.Get("one-dark")
	if style == nil {
		style = chromaStyles.Fallback
	}

	formatter := formatters.Get("terminal256")
	if formatter == nil {
		formatter = formatters.Fallback
	}

	iterator, err := l.Tokenise(nil, content)
	if err != nil {
		return content
	}

	var sb strings.Builder
	if err := formatter.Format(&sb, style, iterator); err != nil {
		return content
	}
	return sb.String()
}
