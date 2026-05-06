package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cosy/internal/editor"
	"cosy/internal/explorer"
	"cosy/internal/git"
	"cosy/internal/statusbar"
	"cosy/internal/styles"
	"cosy/internal/tabs"
	"cosy/internal/terminal"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// termRefreshMsg drives periodic terminal re-render.
type termRefreshMsg struct{}

// gitRefreshMsg drives periodic git refresh.
type gitRefreshMsg struct{}

// explorerRefreshMsg drives periodic file-tree sync.
type explorerRefreshMsg struct{}

// dialogKind identifies which dialog is open.
type dialogKind int

const (
	dialogNone    dialogKind = iota
	dialogSave               // save-as: enter filename
	dialogBufPick            // buffer picker
	dialogNewFile            // create new file (has Dir)
	dialogConfirm            // yes/no confirmation (for delete)
	dialogRename             // rename file or directory
)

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
	ZenPanel        Panel // which panel is fullscreened when zen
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

	// Dialog state
	DialogKind   dialogKind
	DialogInput  string
	DialogCursor int
	BufPickerSel int    // currently highlighted buffer in picker
	NewFileDir   string // target dir for new-file dialog
	ConfirmMsg   string // message shown in confirm dialog
	ConfirmPath  string // path to act on after confirm
	HelpOpen     bool   // ctrl+? help overlay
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
		explorerRefreshTick(),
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

func explorerRefreshTick() tea.Cmd {
	return tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
		return explorerRefreshMsg{}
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

	case explorerRefreshMsg:
		m.Explorer.Refresh()
		return m, explorerRefreshTick()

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
		m.setFocus(PanelEditor)
		return m, nil

	case explorer.NewFileMsg:
		m.DialogKind = dialogNewFile
		m.DialogInput = ""
		m.DialogCursor = 0
		m.ConfirmPath = msg.Dir // reuse ConfirmPath as target dir
		return m, nil

	case explorer.DeletePathMsg:
		m.DialogKind = dialogConfirm
		m.ConfirmPath = msg.Path
		m.DialogInput = msg.Path // show path in dialog
		return m, nil

	case explorer.RenameMsg:
		m.DialogKind = dialogRename
		m.ConfirmPath = msg.Path         // original full path
		m.DialogInput = msg.Name         // pre-fill with current name
		m.DialogCursor = len(msg.Name)
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		// ── Help overlay — any key dismisses ─────────────────────
		if m.HelpOpen {
			m.HelpOpen = false
			return m, nil
		}

		// ── Handle active dialog first ────────────────────────────
		if m.DialogKind != dialogNone {
			return m.updateDialog(msg)
		}

		// ── Zen mode toggle ──────────────────────────────────────
		if msg.String() == "ctrl+r" {
			m.ZenMode = !m.ZenMode
			if m.ZenMode {
				m.ZenPanel = m.ActivePanel
			}
			m.recalcLayout()
			return m, nil
		}

		// ── In zen mode: route keys to the zen panel ─────────────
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
				} else {
					m.DialogKind = dialogSave
					m.DialogInput = buf.Filename
					m.DialogCursor = len(buf.Filename)
					return m, nil
				}
				return m, nil
			}
			switch m.ZenPanel {
			case PanelEditor:
				prevContent := m.Editor.Content
				var cmd tea.Cmd
				m.Editor, cmd = m.Editor.Update(msg)
				m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
				if m.Editor.Content != prevContent {
					m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
					m.Tabs.Buffers[m.Tabs.Active].Modified = true
				}
				return m, cmd
			case PanelExplorer:
				var cmd tea.Cmd
				m.Explorer, cmd = m.Explorer.Update(msg)
				return m, cmd
			case PanelTerminal:
				if m.Terminal != nil {
					return m, m.Terminal.Update(msg)
				}
			case PanelGit:
				var cmd tea.Cmd
				m.Git, cmd = m.Git.Update(msg)
				return m, cmd
			}
			return m, nil
		}

		// ── Git panel: handle ctrl+f/ctrl+c/ctrl+p/ctrl+b FIRST ─────────
		if m.ActivePanel == PanelGit {
			switch msg.String() {
			case "ctrl+f", "ctrl+c", "ctrl+p", "ctrl+a", "ctrl+b",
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

		case "ctrl+p", "ctrl+shift+tab":
			m.Tabs.Prev()
			buf := m.Tabs.ActiveBuffer()
			m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
			m.StatusBar.SetLanguage(buf.Language)
			m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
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

		case "ctrl+v":
			if m.ActivePanel == PanelEditor {
				m.Editor.VimMode = !m.Editor.VimMode
				m.Editor.VimPending = ""
			}
			return m, nil

		case "ctrl+b":
			m.DialogKind = dialogBufPick
			m.DialogInput = ""
			m.BufPickerSel = m.Tabs.Active
			return m, nil

		case "ctrl+/", "ctrl+?":
			m.HelpOpen = !m.HelpOpen
			return m, nil

		case "ctrl+s":
			if m.ActivePanel == PanelEditor {
				m.Tabs.Buffers[m.Tabs.Active].Content = m.Editor.Content
				buf := m.Tabs.ActiveBuffer()
				if buf.Filepath != "" {
					if err := os.WriteFile(buf.Filepath, []byte(buf.Content), 0644); err == nil {
						m.Tabs.Buffers[m.Tabs.Active].Modified = false
					}
				} else {
					m.DialogKind = dialogSave
					m.DialogInput = buf.Filename
					m.DialogCursor = len(buf.Filename)
					return m, nil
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
				// Allow vim mode toggle in zen mode
				if msg.String() == "ctrl+v" {
					m.Editor.VimMode = !m.Editor.VimMode
					m.Editor.VimPending = ""
					return m, nil
				}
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

	if m.HelpOpen {
		return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, m.renderHelp())
	}

	if m.DialogKind != dialogNone {
		dialogBox := m.renderDialog()
		return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, dialogBox)
	}

	// ── Zen mode: full-screen whichever panel is active ────────
	if m.ZenMode {
		m.Tabs.MaxWidth = m.Width
		tabBar := m.Tabs.View()
		m.StatusBar.Width = m.Width
		statusView := m.StatusBar.View()
		zenBadge := lipgloss.NewStyle().Foreground(styles.ColorPurple).Bold(true).
			Render("  ZEN  ctrl+r to exit ")

		switch m.ZenPanel {
		case PanelExplorer:
			m.Explorer.Width = m.explorerW
			m.Explorer.Height = m.topH
			return strings.Join([]string{tabBar + zenBadge, m.Explorer.View(), statusView}, "\n")
		case PanelGit:
			m.Git.Width = m.gitW
			m.Git.Height = m.bottomH
			return strings.Join([]string{statusView + zenBadge, m.Git.View()}, "\n")
		case PanelTerminal:
			if m.Terminal != nil {
				m.Terminal.Resize(m.termW, m.bottomH)
				return strings.Join([]string{statusView + zenBadge, m.Terminal.View()}, "\n")
			}
			return statusView
		default: // PanelEditor
			m.Editor.Resize(m.editorW, m.topH)
			return strings.Join([]string{tabBar + zenBadge, m.Editor.View(), statusView}, "\n")
		}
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
		switch m.ZenPanel {
		case PanelEditor:
			m.explorerW = 0
			m.editorW = m.Width
			m.topH = totalInner
			m.bottomH = 0
			m.termW = 0
			m.gitW = 0
			m.Editor.Resize(m.editorW, m.topH)
		case PanelExplorer:
			m.explorerW = m.Width
			m.editorW = 0
			m.topH = totalInner
			m.bottomH = 0
			m.termW = 0
			m.gitW = 0
			m.Explorer.Width = m.explorerW
			m.Explorer.Height = m.topH
		case PanelTerminal:
			m.explorerW = 0
			m.editorW = 0
			m.topH = 0
			m.bottomH = totalInner
			m.termW = m.Width
			m.gitW = 0
			if m.Terminal != nil {
				m.Terminal.Resize(m.termW, m.bottomH)
			}
		case PanelGit:
			m.explorerW = 0
			m.editorW = 0
			m.topH = 0
			m.bottomH = totalInner
			m.termW = 0
			m.gitW = m.Width
			m.Git.Width = m.gitW
			m.Git.Height = m.bottomH
		}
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

// ── Dialog handling ───────────────────────────────────────────────────────────

// updateDialog handles key events when a dialog is active.
func (m Model) updateDialog(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch m.DialogKind {
	case dialogSave:
		switch msg.Type {
		case tea.KeyEsc:
			m.DialogKind = dialogNone
		case tea.KeyEnter:
			if m.DialogInput != "" {
				newPath := filepath.Join(m.WorkDir, m.DialogInput)
				buf := m.Tabs.ActiveBuffer()
				if err := os.WriteFile(newPath, []byte(buf.Content), 0644); err == nil {
					m.Tabs.Buffers[m.Tabs.Active].Filepath = newPath
					m.Tabs.Buffers[m.Tabs.Active].Filename = m.DialogInput
					m.Tabs.Buffers[m.Tabs.Active].Modified = false
					m.Editor.Filename = m.DialogInput
				}
			}
			m.DialogKind = dialogNone
		case tea.KeyLeft:
			if m.DialogCursor > 0 {
				m.DialogCursor--
			}
		case tea.KeyRight:
			if m.DialogCursor < len(m.DialogInput) {
				m.DialogCursor++
			}
		case tea.KeyBackspace:
			if m.DialogCursor > 0 {
				m.DialogInput = m.DialogInput[:m.DialogCursor-1] + m.DialogInput[m.DialogCursor:]
				m.DialogCursor--
			}
		case tea.KeyRunes:
			s := string(msg.Runes)
			m.DialogInput = m.DialogInput[:m.DialogCursor] + s + m.DialogInput[m.DialogCursor:]
			m.DialogCursor += len(s)
		case tea.KeySpace:
			m.DialogInput = m.DialogInput[:m.DialogCursor] + " " + m.DialogInput[m.DialogCursor:]
			m.DialogCursor++
		}

	case dialogBufPick:
		switch msg.Type {
		case tea.KeyEsc:
			m.DialogKind = dialogNone
		case tea.KeyEnter:
			m.switchToBuffer(m.BufPickerSel)
			m.DialogKind = dialogNone
		case tea.KeyUp:
			if m.BufPickerSel > 0 {
				m.BufPickerSel--
			}
		case tea.KeyDown:
			if m.BufPickerSel < len(m.Tabs.Buffers)-1 {
				m.BufPickerSel++
			}
		case tea.KeyBackspace:
			if len(m.DialogInput) > 0 {
				m.DialogInput = m.DialogInput[:len(m.DialogInput)-1]
				m.updateBufPickerSel()
			}
		case tea.KeyRunes:
			if len(msg.Runes) == 1 {
				r := msg.Runes[0]
				if r >= '1' && r <= '9' {
					idx := int(r - '1')
					if idx < len(m.Tabs.Buffers) {
						m.switchToBuffer(idx)
						m.DialogKind = dialogNone
						return m, nil
					}
				}
			}
			m.DialogInput += string(msg.Runes)
			m.updateBufPickerSel()
		}
	case dialogNewFile:
		switch msg.Type {
		case tea.KeyEsc:
			m.DialogKind = dialogNone
		case tea.KeyEnter:
			if name := strings.TrimSpace(m.DialogInput); name != "" {
				newPath := filepath.Join(m.ConfirmPath, name)
				if err := os.WriteFile(newPath, []byte(""), 0644); err == nil {
					// re-root explorer if needed and open file
					m.Explorer.Refresh()
					lang := statusbar.LangFromExt(filepath.Ext(name))
					m.Tabs.OpenFile(newPath, name, "", lang)
					buf := m.Tabs.ActiveBuffer()
					m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
					m.StatusBar.SetLanguage(lang)
					m.setFocus(PanelEditor)
				}
			}
			m.DialogKind = dialogNone
		case tea.KeyBackspace:
			if m.DialogCursor > 0 {
				m.DialogInput = m.DialogInput[:m.DialogCursor-1] + m.DialogInput[m.DialogCursor:]
				m.DialogCursor--
			}
		case tea.KeyLeft:
			if m.DialogCursor > 0 {
				m.DialogCursor--
			}
		case tea.KeyRight:
			if m.DialogCursor < len(m.DialogInput) {
				m.DialogCursor++
			}
		case tea.KeyRunes:
			m.DialogInput = m.DialogInput[:m.DialogCursor] + string(msg.Runes) + m.DialogInput[m.DialogCursor:]
			m.DialogCursor += len(msg.Runes)
		case tea.KeySpace:
			m.DialogInput = m.DialogInput[:m.DialogCursor] + " " + m.DialogInput[m.DialogCursor:]
			m.DialogCursor++
		}
	case dialogConfirm:
		switch msg.String() {
		case "enter", "y", "Y":
			// Delete the path
			os.RemoveAll(m.ConfirmPath)
			// Close buffer if open
			for i, b := range m.Tabs.Buffers {
				if b.Filepath == m.ConfirmPath {
					m.Tabs.Active = i
					m.Tabs.CloseTab()
					break
				}
			}
			m.Explorer.Refresh()
			m.DialogKind = dialogNone
		case "esc", "n", "N":
			m.DialogKind = dialogNone
		}

	case dialogRename:
		switch msg.Type {
		case tea.KeyEsc:
			m.DialogKind = dialogNone
		case tea.KeyEnter:
			if name := strings.TrimSpace(m.DialogInput); name != "" {
				newPath := filepath.Join(filepath.Dir(m.ConfirmPath), name)
				if err := os.Rename(m.ConfirmPath, newPath); err == nil {
					// Update open buffer if it refers to the renamed file
					for i, b := range m.Tabs.Buffers {
						if b.Filepath == m.ConfirmPath {
							m.Tabs.Buffers[i].Filepath = newPath
							m.Tabs.Buffers[i].Filename = name
							if m.Tabs.Active == i {
								m.Editor.Filename = name
							}
							break
						}
					}
					m.Explorer.Refresh()
				}
			}
			m.DialogKind = dialogNone
		case tea.KeyLeft:
			if m.DialogCursor > 0 {
				m.DialogCursor--
			}
		case tea.KeyRight:
			if m.DialogCursor < len(m.DialogInput) {
				m.DialogCursor++
			}
		case tea.KeyBackspace:
			if m.DialogCursor > 0 {
				m.DialogInput = m.DialogInput[:m.DialogCursor-1] + m.DialogInput[m.DialogCursor:]
				m.DialogCursor--
			}
		case tea.KeyRunes:
			m.DialogInput = m.DialogInput[:m.DialogCursor] + string(msg.Runes) + m.DialogInput[m.DialogCursor:]
			m.DialogCursor += len(msg.Runes)
		case tea.KeySpace:
			m.DialogInput = m.DialogInput[:m.DialogCursor] + " " + m.DialogInput[m.DialogCursor:]
			m.DialogCursor++
		}
	}
	return m, nil
}

// switchToBuffer switches to a buffer by index and loads it into the editor.
func (m *Model) switchToBuffer(idx int) {
	if idx < 0 || idx >= len(m.Tabs.Buffers) {
		return
	}
	m.Tabs.Active = idx
	buf := m.Tabs.ActiveBuffer()
	m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
	m.StatusBar.SetLanguage(buf.Language)
	m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
	m.setFocus(PanelEditor)
}

// updateBufPickerSel updates BufPickerSel to the first buffer matching DialogInput.
func (m *Model) updateBufPickerSel() {
	if m.DialogInput == "" {
		return
	}
	filter := strings.ToLower(m.DialogInput)
	for i, b := range m.Tabs.Buffers {
		if strings.Contains(strings.ToLower(b.Filename), filter) {
			m.BufPickerSel = i
			return
		}
	}
}

// renderDialog renders the active dialog box.
func (m Model) renderDialog() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorBlue).
		Padding(1, 2).
		Width(52)

	switch m.DialogKind {
	case dialogSave:
		title := lipgloss.NewStyle().Foreground(styles.ColorBlue).Bold(true).Render(" Save As")
		cursor := m.DialogCursor
		if cursor > len(m.DialogInput) {
			cursor = len(m.DialogInput)
		}
		before := m.DialogInput[:cursor]
		cursorCh := "█"
		after := m.DialogInput[cursor:]
		inputLine := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(before) +
			lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(cursorCh) +
			lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(after)
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("Enter ✓   Esc ✗")
		content := title + "\n\n Filename: " + inputLine + "\n\n " + hint
		return box.Render(content)

	case dialogBufPick:
		title := lipgloss.NewStyle().Foreground(styles.ColorBlue).Bold(true).Render(" Buffers")
		filterLine := " Filter: " + lipgloss.NewStyle().Foreground(styles.ColorYellow).Render(m.DialogInput+"█")
		filter := strings.ToLower(m.DialogInput)
		var sb strings.Builder
		for i, b := range m.Tabs.Buffers {
			name := b.Filename
			if filter != "" && !strings.Contains(strings.ToLower(name), filter) {
				continue
			}
			label := fmt.Sprintf(" %d: %s", i+1, name)
			if b.Modified {
				label += " ●"
			}
			if i == m.BufPickerSel {
				sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(label))
			} else {
				sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(label))
			}
			sb.WriteByte('\n')
		}
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(" ↑↓ navigate   Enter select   Esc close")
		return box.Render(title + "\n" + filterLine + "\n\n" + sb.String() + "\n" + hint)

	case dialogNewFile:
		title := lipgloss.NewStyle().Foreground(styles.ColorGreen).Bold(true).Render(" New File")
		dirLine := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(" in: " + m.ConfirmPath)
		cur := m.DialogCursor
		if cur > len(m.DialogInput) {
			cur = len(m.DialogInput)
		}
		before := m.DialogInput[:cur]
		cursorCh := "█"
		after := m.DialogInput[cur:]
		inputLine := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(before) +
			lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(cursorCh) +
			lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(after)
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("Enter ✓   Esc ✗")
		content := title + "\n" + dirLine + "\n\n Filename: " + inputLine + "\n\n " + hint
		return box.Render(content)

	case dialogConfirm:
		title := lipgloss.NewStyle().Foreground(styles.ColorRed).Bold(true).Render(" Delete")
		pathLine := " " + lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(m.ConfirmPath)
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("y / Enter = confirm   n / Esc = cancel")
		content := title + "\n\n" + pathLine + "\n\n " + hint
		return box.Render(content)

	case dialogRename:
		title := lipgloss.NewStyle().Foreground(styles.ColorBlue).Bold(true).Render(" Rename")
		pathLine := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(" " + m.ConfirmPath)
		cur := m.DialogCursor
		if cur > len(m.DialogInput) {
			cur = len(m.DialogInput)
		}
		before := m.DialogInput[:cur]
		cursorCh := "█"
		after := m.DialogInput[cur:]
		inputLine := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(before) +
			lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(cursorCh) +
			lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(after)
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("Enter ✓   Esc ✗")
		content := title + "\n" + pathLine + "\n\n New name: " + inputLine + "\n\n " + hint
		return box.Render(content)
	}
	return ""
}

// renderHelp renders the comprehensive help/manual overlay.
func (m Model) renderHelp() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorPurple).
		Padding(1, 3).
		Width(62)

	h := func(s string) string {
		return lipgloss.NewStyle().Foreground(styles.ColorPurple).Bold(true).Render(s)
	}
	key := func(k string) string {
		return lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(k)
	}
	dim := func(s string) string {
		return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(s)
	}
	col := func(k, desc string) string {
		return fmt.Sprintf("  %-22s %s", key(k), dim(desc))
	}

	title := lipgloss.NewStyle().Foreground(styles.ColorPurple).Bold(true).
		Render("  COSY  —  Key Bindings")
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).
		Render(strings.Repeat("─", 54))

	content := title + "\n" + sep + "\n\n" +
		h("  NAVIGATION") + "\n" +
		col("ctrl+f", "File Explorer") + "\n" +
		col("ctrl+e", "Code Editor") + "\n" +
		col("ctrl+g", "Git Panel") + "\n" +
		col("ctrl+j  /  ctrl+\\", "Toggle Terminal") + "\n" +
		col("ctrl+r", "Toggle Zen Mode") + "\n\n" +
		h("  TABS") + "\n" +
		col("ctrl+t", "New Tab") + "\n" +
		col("ctrl+w", "Close Tab") + "\n" +
		col("ctrl+n", "Next Tab") + "\n" +
		col("ctrl+p", "Prev Tab") + "\n" +
		col("ctrl+b", "Buffer Picker (search/jump)") + "\n\n" +
		h("  EDITOR") + "\n" +
		col("ctrl+s", "Save  (dialog if new file)") + "\n" +
		col("ctrl+v", "Toggle Vim Motion Mode") + "\n" +
		col("ctrl+q", "Quit") + "\n\n" +
		h("  VIM MODE  (ctrl+v to toggle)") + "\n" +
		col("h j k l", "Move left/down/up/right") + "\n" +
		col("w  b  e", "Next word / prev word / word end") + "\n" +
		col("0  $  ^", "Line start / end / first non-ws") + "\n" +
		col("G  gg", "Last line / first line") + "\n" +
		col("dd  dw  d$  d0", "Delete line/word/to-end/to-start") + "\n" +
		col("x  X", "Del char under / before cursor") + "\n" +
		col("yy  p  P", "Yank line / paste below / above") + "\n" +
		col("u", "Undo") + "\n\n" +
		h("  GIT PANEL  (ctrl+g to focus)") + "\n" +
		col("ctrl+a", "git add -A") + "\n" +
		col("ctrl+c", "Commit  (dialog)") + "\n" +
		col("ctrl+p", "git push") + "\n" +
		col("ctrl+f", "git pull") + "\n" +
		col("ctrl+b", "Merge branch  (picker)") + "\n" +
		col("↑ / ↓  +  Enter", "Navigate & checkout branch") + "\n\n" +
		h("  EXPLORER  (ctrl+f to focus)") + "\n" +
		col("↑↓ / j k", "Navigate") + "\n" +
		col("gg / G", "Jump to top / bottom") + "\n" +
		col("Enter / →", "Open file / expand dir") + "\n" +
		col("← / backspace", "Collapse / go to parent dir") + "\n" +
		col("r", "Rename file or directory") + "\n" +
		col("O", "Set folder as root") + "\n" +
		col(".", "Toggle hidden files") + "\n" +
		col("Space", "Select + move down") + "\n\n" +
		sep + "\n" +
		dim("  Press any key to dismiss  ·  ctrl+? to reopen")

	return box.Render(content)
}


func (m Model) handleMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	x, y := msg.X, msg.Y

	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
		// Tab bar (row 0)
		if y == 0 {
			numTabs := len(m.Tabs.Buffers)
			if numTabs > 0 {
				tabW := m.Width / numTabs
				if tabW < 1 {
					tabW = 1
				}
				idx := x / tabW
				if idx >= numTabs {
					idx = numTabs - 1
				}
				m.Tabs.SwitchTo(idx)
				buf := m.Tabs.ActiveBuffer()
				m.Editor.SetContent(buf.Content, buf.Filename, buf.Language)
				m.StatusBar.SetLanguage(buf.Language)
				m.StatusBar.SetCursor(m.Editor.CursorRow+1, m.Editor.CursorCol+1)
				m.setFocus(PanelEditor)
			}
			return m, nil
		}

		// Explorer panel
		if !m.ZenMode && x < m.explorerW && y >= 1 && y <= m.topH {
			localY := y - 1
			var cmd tea.Cmd
			m.Explorer, cmd = m.Explorer.HandleMouseClick(localY)
			m.setFocus(PanelExplorer)
			return m, cmd
		}

		// Editor panel
		if y >= 1 && y <= m.topH {
			if m.ZenMode || x >= m.explorerW {
				localX := x - m.explorerW
				localY := y - 1
				m.Editor.HandleMouseClick(localX, localY)
				m.setFocus(PanelEditor)
			}
			return m, nil
		}
	}

	// Mouse wheel in editor area
	if (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown) &&
		y >= 1 && y <= m.topH {
		if m.ZenMode || x >= m.explorerW {
			var cmd tea.Cmd
			m.Editor.Viewport, cmd = m.Editor.Viewport.Update(msg)
			return m, cmd
		}
	}

	return m, nil
}


