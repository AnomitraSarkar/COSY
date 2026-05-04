package model

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"gotide/internal/editor"
	"gotide/internal/explorer"
	"gotide/internal/git"
	"gotide/internal/statusbar"
	"gotide/internal/tabs"
	"gotide/internal/terminal"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// termRefreshMsg drives periodic terminal re-render.
type termRefreshMsg struct{}

// gitRefreshMsg drives periodic git refresh.
type gitRefreshMsg struct{}

// Panel identifies which panel currently has focus.
type Panel int

const (
	PanelEditor Panel = iota
	PanelExplorer
	PanelTerminal
	PanelGit
)

// Model is the root Bubble Tea model.
type Model struct {
	// Sub-models
	Tabs      tabs.Model
	Explorer  explorer.Model
	Editor    editor.Model
	Git       git.Model
	Terminal  *terminal.Model
	StatusBar statusbar.Model

	// Layout state
	Width           int
	Height          int
	ActivePanel     Panel
	TerminalVisible bool
	ZenMode         bool

	// Dimensions (computed)
	explorerW  int
	editorW    int
	gitW       int
	termW      int
	topH       int // height for explorer+editor area
	bottomH    int // height for git+terminal area
	tabBarH    int
	statusBarH int

	WorkDir string
}

// New creates the root model.
func New(workDir string) Model {
	m := Model{
		WorkDir:         workDir,
		ActivePanel:     PanelEditor,
		TerminalVisible: true,
		tabBarH:         1,
		statusBarH:      1,
	}

	m.Tabs = tabs.New()
	m.Explorer = explorer.New(workDir)
	m.Editor = editor.New()
	m.Git = git.New(workDir)
	m.StatusBar = statusbar.New(workDir, 80)

	// Set initial editor content (welcome screen)
	buf := m.Tabs.ActiveBuffer()
	m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
	m.Editor.Focused = true
	m.Explorer.Focused = false

	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.StatusBar.Init(),
		termRefreshTick(),
		gitRefreshTick(),
	)
}

func termRefreshTick() tea.Cmd {
	return tea.Tick(50*time.Millisecond, func(t time.Time) tea.Msg {
		return termRefreshMsg{}
	})
}

func gitRefreshTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return gitRefreshMsg{}
	})
}

// Update is the main message handler.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		m.recalcLayout()
		return m, nil

	case statusbar.TickMsg:
		var cmd tea.Cmd
		m.StatusBar, cmd = m.StatusBar.Update(msg)
		return m, cmd

	case termRefreshMsg:
		return m, termRefreshTick()

	case gitRefreshMsg:
		m.Git.Refresh()
		m.StatusBar.SetBranch(m.Git.Branch)
		return m, gitRefreshTick()

	case git.OpResultMsg:
		var cmd tea.Cmd
		m.Git, cmd = m.Git.Update(msg)
		cmds = append(cmds, cmd)
		// After successful op, sync branch to status bar
		m.StatusBar.SetBranch(m.Git.Branch)
		return m, tea.Batch(cmds...)

	case explorer.FileOpenMsg:
		lang := statusbar.LangFromExt(filepath.Ext(msg.Name))
		m.Tabs.OpenFile(msg.Path, msg.Name, msg.Content, lang)
		buf := m.Tabs.ActiveBuffer()
		m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
		m.StatusBar.SetLanguage(lang)
		m.StatusBar.SetCursor(1, 1)
		// Switch focus to editor
		m.setFocus(PanelEditor)
		return m, nil

	case tea.KeyMsg:
		// ── Zen mode toggle ──────────────────────────────────────
		if msg.String() == "ctrl+m" {
			m.ZenMode = !m.ZenMode
			m.recalcLayout()
			if m.ZenMode {
				m.setFocus(PanelEditor)
			}
			return m, nil
		}

		// ── In zen mode, only pass editor keys (+ quit/save) ─────
		if m.ZenMode {
			switch msg.String() {
			case "ctrl+q":
				if m.Terminal != nil {
					m.Terminal.Close()
				}
				return m, tea.Quit
			case "ctrl+s":
				m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
				buf := m.Tabs.ActiveBuffer()
				if buf.Filepath != "" {
					if err := os.WriteFile(buf.Filepath, []byte(buf.Content), 0644); err == nil {
						m.Tabs.Buffers[m.Tabs.Active].Modified = false
					}
				}
			default:
				prevContent := m.Editor.Content
				var cmd tea.Cmd
				m.Editor, cmd = m.Editor.Update(msg)
				m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
				if m.Editor.Content != prevContent {
					m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
					m.Tabs.Buffers[m.Tabs.Active].Modified = true
				}
				cmds = append(cmds, cmd)
			}
			return m, tea.Batch(cmds...)
		}

		// ── Git panel: handle ctrl+f/ctrl+c/ctrl+p FIRST ─────────
		if m.ActivePanel == PanelGit {
			switch msg.String() {
			case "ctrl+f", "ctrl+c", "ctrl+p", "ctrl+a",
				"up", "down", "enter", "k", "j":
				var cmd tea.Cmd
				m.Git, cmd = m.Git.Update(msg)
				return m, cmd
			}
		}

		// ── Global shortcuts ──────────────────────────────────────
		switch msg.String() {
		case "ctrl+q":
			if m.Terminal != nil {
				m.Terminal.Close()
			}
			return m, tea.Quit

		case "ctrl+f":
			m.setFocus(PanelExplorer)
			return m, nil

		case "ctrl+e":
			m.setFocus(PanelEditor)
			return m, nil

		case "ctrl+`", "ctrl+\\", "ctrl+j":
			m.TerminalVisible = !m.TerminalVisible
			m.recalcLayout()
			if m.TerminalVisible {
				m.setFocus(PanelTerminal)
			} else {
				m.setFocus(PanelEditor)
			}
			return m, nil

		case "ctrl+g":
			m.setFocus(PanelGit)
			var cmd tea.Cmd
			m.Git, cmd = m.Git.Update(git.RefreshMsg{})
			return m, cmd

		case "ctrl+t":
			m.Tabs.NewTab()
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(1, 1)
			m.setFocus(PanelEditor)
			return m, nil

		case "ctrl+w":
			m.Tabs.CloseTab()
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			return m, nil

		case "ctrl+n", "ctrl+tab":
			m.Tabs.Next()
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			return m, nil

		case "ctrl+shift+tab":
			m.Tabs.Prev()
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			return m, nil

		// ctrl+shift+1..9 for switching tabs by index
		case "ctrl+shift+1", "ctrl+shift+2", "ctrl+shift+3",
			"ctrl+shift+4", "ctrl+shift+5", "ctrl+shift+6",
			"ctrl+shift+7", "ctrl+shift+8", "ctrl+shift+9":
			s := msg.String()
			idx := int(s[len(s)-1] - '1')
			m.Tabs.SwitchTo(idx)
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			m.setFocus(PanelEditor)
			return m, nil

		// alt+1-9 kept for iTerm2 users
		case "alt+1", "alt+2", "alt+3", "alt+4", "alt+5",
			"alt+6", "alt+7", "alt+8", "alt+9":
			idx := int(msg.String()[len(msg.String())-1] - '1')
			m.Tabs.SwitchTo(idx)
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			m.setFocus(PanelEditor)
			return m, nil

		case "ctrl+s":
			if m.ActivePanel == PanelEditor {
				m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
				buf := m.Tabs.ActiveBuffer()
				if buf.Filepath != "" {
					if err := os.WriteFile(buf.Filepath, []byte(buf.Content), 0644); err == nil {
						m.Tabs.Buffers[m.Tabs.Active].Modified = false
					}
				}
			}
			return m, nil
		}

		// ── Route to focused panel ────────────────────────────────
		switch m.ActivePanel {
		case PanelExplorer:
			var cmd tea.Cmd
			m.Explorer, cmd = m.Explorer.Update(msg)
			cmds = append(cmds, cmd)
		case PanelEditor:
			prevContent := m.Editor.Content
			var cmd tea.Cmd
			m.Editor, cmd = m.Editor.Update(msg)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
			if m.Editor.Content != prevContent {
				m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
				m.Tabs.Buffers[m.Tabs.Active].Modified = true
			}
			cmds = append(cmds, cmd)
		case PanelTerminal:
			if m.Terminal != nil {
				cmd := m.Terminal.Update(msg)
				cmds = append(cmds, cmd)
			}
		case PanelGit:
			var cmd tea.Cmd
			m.Git, cmd = m.Git.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

// View renders the full layout.
func (m Model) View() string {
	if m.Width == 0 {
		return "Loading…"
	}

	// ── Zen mode: only tabbar + editor + statusbar ─────────────
	if m.ZenMode {
		m.Tabs.MaxWidth = m.Width
		tabBar := m.Tabs.View()

		m.Editor.Resize(m.editorW, m.topH)
		editorView := m.Editor.View()

		m.StatusBar.Width = m.Width
		statusView := m.StatusBar.View()

		zenBadge := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#9D4EDD")).Bold(true).
			Render("  ZEN ")
		return strings.Join([]string{tabBar + zenBadge, editorView, statusView}, "\n")
	}

	// Tab bar (full width)
	m.Tabs.MaxWidth = m.Width
	tabBar := m.Tabs.View()

	// Top section: explorer (left) + editor (right)
	m.Explorer.Width = m.explorerW
	m.Explorer.Height = m.topH
	explorerView := m.Explorer.View()

	m.Editor.Resize(m.editorW, m.topH)
	editorView := m.Editor.View()

	topRow := lipgloss.JoinHorizontal(lipgloss.Top, explorerView, editorView)

	// Bottom section (if terminal visible)
	var bottomRow string
	if m.TerminalVisible {
		m.Git.Width = m.gitW
		m.Git.Height = m.bottomH
		gitView := m.Git.View()

		if m.Terminal != nil {
			m.Terminal.Resize(m.termW, m.bottomH)
			termView := m.Terminal.View()
			bottomRow = lipgloss.JoinHorizontal(lipgloss.Top, gitView, termView)
		} else {
			bottomRow = gitView
		}
	}

	// Status bar (full width)
	m.StatusBar.Width = m.Width
	statusView := m.StatusBar.View()

	// Stack everything vertically
	var rows []string
	rows = append(rows, tabBar)
	rows = append(rows, topRow)
	if m.TerminalVisible {
		rows = append(rows, bottomRow)
	}
	rows = append(rows, statusView)

	return strings.Join(rows, "\n")
}

// setFocus updates which panel is focused.
func (m *Model) setFocus(p Panel) {
	m.ActivePanel = p
	m.Explorer.Focused = p == PanelExplorer
	m.Editor.Focused = p == PanelEditor
	if m.Terminal != nil {
		m.Terminal.Focused = p == PanelTerminal
	}
	m.Git.Focused = p == PanelGit
}

// recalcLayout recalculates panel dimensions based on window size.
func (m *Model) recalcLayout() {
	if m.Width < 10 || m.Height < 10 {
		return
	}

	reserved := m.tabBarH + m.statusBarH + 1
	totalInner := m.Height - reserved

	if m.ZenMode {
		m.explorerW = 0
		m.editorW = m.Width
		m.topH = totalInner
		m.bottomH = 0
		m.termW = 0
		m.gitW = 0
		m.Editor.Resize(m.editorW, m.topH)
		m.StatusBar.Width = m.Width
		return
	}

	m.explorerW = 28
	m.editorW = m.Width - m.explorerW
	m.gitW = 30

	if m.TerminalVisible {
		m.bottomH = totalInner / 3
		if m.bottomH < 8 {
			m.bottomH = 8
		}
		m.topH = totalInner - m.bottomH
		m.termW = m.Width - m.gitW
	} else {
		m.topH = totalInner
		m.bottomH = 0
		m.termW = 0
	}

	if m.Terminal != nil && m.TerminalVisible {
		m.Terminal.Resize(m.termW, m.bottomH)
	}

	m.Editor.Resize(m.editorW, m.topH)
	m.Git.Width = m.gitW
	m.Git.Height = m.bottomH
	m.Explorer.Width = m.explorerW
	m.Explorer.Height = m.topH
	m.StatusBar.Width = m.Width
}

