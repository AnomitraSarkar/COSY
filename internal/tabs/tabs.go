package tabs

import (
	"fmt"
	"strings"

	"cosy/internal/styles"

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
	" ██████╗ ██████╗ ███████╗██╗   ██╗\n" +
	" ██╔════╝██╔═══██╗██╔════╝╚██╗ ██╔╝\n" +
	" ██║     ██║   ██║███████╗ ╚████╔╝\n" +
	" ██║     ██║   ██║╚════██║  ╚██╔╝\n" +
	" ╚██████╗╚██████╔╝███████║   ██║\n" +
	"  ╚═════╝ ╚═════╝ ╚══════╝   ╚═╝\n\n" +
	"  A  Terminal  IDE  built  with  Go  +  Bubble Tea\n" +
	"  ─────────────────────────────────────────────────\n\n" +
	"  NAVIGATION                 TABS\n" +
	"  ─────────────────────────  ─────────────────────────\n" +
	"  ctrl+f   File Explorer     ctrl+t   New Tab\n" +
	"  ctrl+e   Code Editor       ctrl+w   Close Tab\n" +
	"  ctrl+g   Git Panel         ctrl+n   Next Tab\n" +
	"  ctrl+j   Toggle Terminal   ctrl+p   Prev Tab\n" +
	"  ctrl+r   Zen Mode          ctrl+b   Buffer Picker\n\n" +
	"  EDITOR\n" +
	"  ─────────────────────────────────────────────────\n" +
	"  ctrl+s   Save (dialog if new file)\n" +
	"  ctrl+v   Toggle Vim Motion Mode\n" +
	"  ctrl+q   Quit\n\n" +
	"  VIM MODE  (ctrl+v to toggle)\n" +
	"  ─────────────────────────────────────────────────\n" +
	"  h j k l  Move         w b e    Word motions\n" +
	"  0 $ ^    Line start/end/non-ws\n" +
	"  G  gg    Last line / first line\n" +
	"  dd dw    Delete line / word\n" +
	"  x  u     Delete char / Undo\n" +
	"  yy p P   Yank / Paste below / above\n\n" +
	"  GIT PANEL  (ctrl+g to focus)\n" +
	"  ─────────────────────────────────────────────────\n" +
	"  ctrl+a   git add -A\n" +
	"  ctrl+c   Commit  (opens dialog)\n" +
	"  ctrl+p   git push  (no-remote dialog if missing)\n" +
	"  ctrl+f   git pull\n" +
	"  ↑↓+Enter Navigate & checkout branch\n\n" +
	"  EXPLORER  (ctrl+f to focus)\n" +
	"  ─────────────────────────────────────────────────\n" +
	"  ↑↓ / j k        Navigate items\n" +
	"  Enter / →       Open file / expand dir\n" +
	"  ← / backspace   Collapse / go to parent dir\n" +
	"  O               Set folder as root\n" +
	"  .               Toggle hidden files\n" +
	"  Space           Select (multi-select)\n" +
	"  Enter           Open all selected files\n" +
	"  a               New file in current dir\n" +
	"  d               Delete file/dir\n\n" +
	"  ctrl+?  or  ctrl+/   Open this manual at any time\n" +
	"  ─────────────────────────────────────────────────\n"

