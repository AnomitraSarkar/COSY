package terminal

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"gotide/internal/styles"

	"github.com/creack/pty"
	tea "github.com/charmbracelet/bubbletea"
)

const maxLines = 2000

// OutputMsg carries terminal output bytes.
type OutputMsg []byte

// Model is the embedded terminal model.
type Model struct {
	Lines   []string
	current strings.Builder
	pty     *os.File
	cmd     *exec.Cmd
	mu      sync.Mutex
	Width   int
	Height  int
	Focused bool
	Visible bool
	WorkDir string
	offset  int // scroll offset from bottom (0 = bottom)
}

// New creates and starts the terminal.
func New(workDir string, w, h int) *Model {
	m := &Model{
		Width:   w,
		Height:  h,
		WorkDir: workDir,
		Visible: true,
	}
	m.start()
	return m
}

func (m *Model) start() {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}
	m.cmd = exec.Command(shell)
	m.cmd.Dir = m.WorkDir
	m.cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	var err error
	m.pty, err = pty.Start(m.cmd)
	if err != nil {
		m.appendLine(fmt.Sprintf("terminal error: %v", err))
		return
	}
	// Resize pty
	_ = pty.Setsize(m.pty, &pty.Winsize{
		Rows: uint16(m.Height - 4),
		Cols: uint16(m.Width - 4),
	})

	go m.readLoop()
}

func (m *Model) readLoop() {
	buf := make([]byte, 4096)
	for {
		n, err := m.pty.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			// We can't send a tea.Msg from here directly, so we append to buffer
			m.processBytes(chunk)
		}
		if err != nil {
			if err != io.EOF {
				m.appendLine(fmt.Sprintf("[terminal closed: %v]", err))
			}
			return
		}
	}
}

func (m *Model) processBytes(data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Simple ANSI-aware line splitting: split on \n and \r\n
	// We preserve ANSI escape sequences for color
	for _, b := range data {
		if b == '\r' {
			continue
		}
		if b == '\n' {
			m.Lines = append(m.Lines, m.current.String())
			m.current.Reset()
			if len(m.Lines) > maxLines {
				m.Lines = m.Lines[len(m.Lines)-maxLines:]
			}
		} else {
			m.current.WriteByte(b)
		}
	}
}

func (m *Model) appendLine(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Lines = append(m.Lines, s)
}

// WriteString sends input to the terminal.
func (m *Model) WriteString(s string) {
	if m.pty == nil {
		return
	}
	_, _ = io.WriteString(m.pty, s)
}

// WriteBytes sends raw bytes to the terminal.
func (m *Model) WriteBytes(b []byte) {
	if m.pty == nil {
		return
	}
	_, _ = bytes.NewReader(b).WriteTo(m.pty)
}

// Resize updates terminal dimensions.
func (m *Model) Resize(w, h int) {
	m.Width = w
	m.Height = h
	if m.pty != nil {
		_ = pty.Setsize(m.pty, &pty.Winsize{
			Rows: uint16(h - 4),
			Cols: uint16(w - 4),
		})
	}
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update handles messages for the terminal.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if !m.Focused {
		return nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyRunes:
			m.WriteString(string(msg.Runes))
		case tea.KeyEnter:
			m.WriteString("\r")
		case tea.KeyBackspace:
			m.WriteBytes([]byte{127})
		case tea.KeyTab:
			m.WriteString("\t")
		case tea.KeyUp:
			if m.offset > 0 {
				m.offset--
			} else {
				m.WriteBytes([]byte("\033[A"))
			}
		case tea.KeyDown:
			if m.offset > 0 {
				m.offset++
			} else {
				m.WriteBytes([]byte("\033[B"))
			}
		case tea.KeyLeft:
			m.WriteBytes([]byte("\033[D"))
		case tea.KeyRight:
			m.WriteBytes([]byte("\033[C"))
		case tea.KeyCtrlC:
			m.WriteBytes([]byte{3})
		case tea.KeyCtrlD:
			m.WriteBytes([]byte{4})
		case tea.KeyCtrlL:
			m.mu.Lock()
			m.Lines = nil
			m.current.Reset()
			m.mu.Unlock()
			m.WriteBytes([]byte{12})
		case tea.KeyCtrlA:
			m.WriteBytes([]byte{1})
		case tea.KeyCtrlE:
			m.WriteBytes([]byte{5})
		case tea.KeyCtrlK:
			m.WriteBytes([]byte{11})
		case tea.KeyCtrlU:
			m.WriteBytes([]byte{21})
		case tea.KeyCtrlW:
			m.WriteBytes([]byte{23})
		case tea.KeySpace:
			m.WriteString(" ")
		}
	}
	return nil
}

// View renders the terminal panel.
func (m *Model) View() string {
	if !m.Visible {
		return ""
	}
	m.mu.Lock()
	lines := make([]string, len(m.Lines))
	copy(lines, m.Lines)
	current := m.current.String()
	m.mu.Unlock()

	// Add current incomplete line
	if current != "" {
		lines = append(lines, current)
	}

	visibleH := m.Height - 4
	if visibleH < 1 {
		visibleH = 1
	}

	// Scroll: offset from bottom
	total := len(lines)
	start := total - visibleH - m.offset
	if start < 0 {
		start = 0
	}
	end := start + visibleH
	if end > total {
		end = total
	}

	visible := lines[start:end]

	// Pad to fill height
	for len(visible) < visibleH {
		visible = append(visible, "")
	}

	// Render each line, truncating to width
	w := m.Width - 4
	var rendered []string
	for _, l := range visible {
		plain := stripANSI(l)
		if len(plain) > w {
			plain = plain[:w]
		}
		// Pad to width
		if len(plain) < w {
			plain = plain + strings.Repeat(" ", w-len(plain))
		}
		rendered = append(rendered, plain)
	}

	content := strings.Join(rendered, "\n")

	focusedStyle := styles.PanelBox(m.Focused, m.Width, m.Height)
	return focusedStyle.Render(content)
}

// Close terminates the shell.
func (m *Model) Close() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
	}
	if m.pty != nil {
		_ = m.pty.Close()
	}
}

// stripANSI removes ANSI escape sequences from a string.
func stripANSI(s string) string {
	var result strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\033' && i+1 < len(s) && s[i+1] == '[' {
			// Skip until 'm' or other terminator
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7E) {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
		} else if s[i] == '\033' && i+1 < len(s) {
			// Other escape sequences (e.g. \033c, \033=)
			i += 2
		} else {
			result.WriteByte(s[i])
			i++
		}
	}
	return result.String()
}
