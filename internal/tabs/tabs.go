package tabs

import (
	"fmt"
	"strings"

	"gotide/internal/styles"

	"github.com/charmbracelet/lipgloss"
)

// Buffer represents an open file in the editor.
type Buffer struct {
	Filename string
	Filepath string
	Content  string
	Modified bool
	Language string
}

// Model is the tab bar model.
type Model struct {
	Buffers    []Buffer
	Active     int
	MaxWidth   int
}

// New creates a tab bar with a welcome buffer.
func New() Model {
	return Model{
		Buffers: []Buffer{
			{Filename: "welcome", Filepath: "", Content: welcomeContent, Language: "text"},
		},
		Active:   0,
		MaxWidth: 80,
	}
}

// NewTab adds a new empty buffer and switches to it.
func (m *Model) NewTab() {
	m.Buffers = append(m.Buffers, Buffer{
		Filename: fmt.Sprintf("untitled-%d", len(m.Buffers)+1),
		Filepath: "",
		Content:  "",
		Language: "text",
	})
	m.Active = len(m.Buffers) - 1
}

// CloseTab closes the active tab.
func (m *Model) CloseTab() {
	if len(m.Buffers) == 1 {
		m.Buffers[0] = Buffer{Filename: "welcome", Filepath: "", Content: welcomeContent, Language: "text"}
		return
	}
	m.Buffers = append(m.Buffers[:m.Active], m.Buffers[m.Active+1:]...)
	if m.Active >= len(m.Buffers) {
		m.Active = len(m.Buffers) - 1
	}
}

// SwitchTo switches to a buffer by index (0-based).
func (m *Model) SwitchTo(idx int) {
	if idx >= 0 && idx < len(m.Buffers) {
		m.Active = idx
	}
}

// Next switches to the next buffer.
func (m *Model) Next() {
	m.Active = (m.Active + 1) % len(m.Buffers)
}

// Prev switches to the previous buffer.
func (m *Model) Prev() {
	m.Active = (m.Active - 1 + len(m.Buffers)) % len(m.Buffers)
}

// ActiveBuffer returns the currently active buffer.
func (m *Model) ActiveBuffer() *Buffer {
	return &m.Buffers[m.Active]
}

// OpenFile opens a file in a new buffer (or reuses existing).
func (m *Model) OpenFile(filepath, filename, content, lang string) {
	for i, b := range m.Buffers {
		if b.Filepath == filepath {
			m.Active = i
			return
		}
	}
	m.Buffers = append(m.Buffers, Buffer{
		Filename: filename,
		Filepath: filepath,
		Content:  content,
		Language: lang,
	})
	m.Active = len(m.Buffers) - 1
}

// SetContent updates the content of the active buffer.
func (m *Model) SetContent(content string) {
	m.Buffers[m.Active].Content = content
	m.Buffers[m.Active].Modified = true
}

// View renders the tab bar.
func (m Model) View() string {
	var tabs []string
	for i, b := range m.Buffers {
		name := b.Filename
		if b.Modified {
			name += " ●"
		} else {
			name += " ×"
		}
		label := fmt.Sprintf(" %d:%s ", i+1, name)
		if i == m.Active {
			tabs = append(tabs, styles.ActiveTabStyle.Render(label))
		} else {
			tabs = append(tabs, styles.InactiveTabStyle.Render(label))
		}
	}

	sep := lipgloss.NewStyle().
		Foreground(styles.ColorMuted).
		Background(styles.ColorTabBar).
		Render("│")

	bar := strings.Join(tabs, sep)
	pad := m.MaxWidth - lipgloss.Width(bar)
	if pad < 0 {
		pad = 0
	}
	filler := lipgloss.NewStyle().
		Background(styles.ColorTabBar).
		Render(strings.Repeat(" ", pad))

	return styles.TabBarStyle.Render(bar + filler)
}

const welcomeContent = "\n" +
	"  ██████╗  ██████╗ ████████╗██╗██████╗ ███████╗\n" +
	" ██╔════╝ ██╔═══██╗╚══██╔══╝██║██╔══██╗██╔════╝\n" +
	" ██║  ███╗██║   ██║   ██║   ██║██║  ██║█████╗  \n" +
	" ██║   ██║██║   ██║   ██║   ██║██║  ██║██╔══╝  \n" +
	" ╚██████╔╝╚██████╔╝   ██║   ██║██████╔╝███████╗\n" +
	"  ╚═════╝  ╚═════╝    ╚═╝   ╚═╝╚═════╝ ╚══════╝\n\n" +
	"  Terminal IDE powered by Bubble Tea\n\n" +
	"  NAVIGATION\n" +
	"  " + "─────────────────────────────────────\n" +
	"  Ctrl+F        File Explorer\n" +
	"  Ctrl+E        Code Editor\n" +
	"  Ctrl+J        Toggle Terminal\n" +
	"  Ctrl+G        Git Panel\n" +
	"\n" +
	"  TABS\n" +
	"  " + "─────────────────────────────────────\n" +
	"  Ctrl+T        New Tab\n" +
	"  Ctrl+W        Close Tab\n" +
	"  Ctrl+N        Next Tab\n" +
	"  Ctrl+P        Prev Tab\n" +
	"  Option+1-9    Switch to Buffer N *\n" +
	"\n" +
	"  EDITOR\n" +
	"  " + "─────────────────────────────────────\n" +
	"  Ctrl+S        Save File\n" +
	"  Ctrl+Q        Quit\n" +
	"  Arrows        Move cursor\n" +
	"  Backspace     Delete char\n" +
	"\n" +
	"  EXPLORER\n" +
	"  " + "─────────────────────────────────────\n" +
	"  Backspace/-   Go up to parent dir\n" +
	"  →/Enter       Open file / expand dir\n" +
	"  Space         Select + move down\n" +
	"\n" +
	"  * In iTerm2: Preferences > Profiles >\n" +
	"    Keys > Option key: Esc+\n" +
	"  " + "─────────────────────────────────────\n"
