package git

import (
	"os/exec"
	"strings"

	"gotide/internal/styles"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// RefreshMsg triggers a git log refresh.
type RefreshMsg struct{}

// Model is the git log panel model.
type Model struct {
	Viewport viewport.Model
	RepoDir  string
	Focused  bool
	Width    int
	Height   int
	HasGit   bool
	Branch   string
}

// New creates a new git panel.
func New(repoDir string) Model {
	vp := viewport.New(20, 10)
	m := Model{
		Viewport: vp,
		RepoDir:  repoDir,
		Width:    22,
		Height:   10,
	}
	m.Refresh()
	return m
}

// Refresh re-runs git commands.
func (m *Model) Refresh() {
	m.Branch = m.currentBranch()
	log := m.gitLog()
	m.Viewport.SetContent(log)
	m.HasGit = m.Branch != ""
}

func (m *Model) currentBranch() string {
	out, err := exec.Command("git", "-C", m.RepoDir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (m *Model) gitLog() string {
	out, err := exec.Command("git", "-C", m.RepoDir,
		"log", "--graph", "--oneline", "--decorate", "--color=always", "-30").Output()
	if err != nil {
		return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  (no git repo)")
	}
	return string(out)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update handles messages.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg.(type) {
	case RefreshMsg:
		m.Refresh()
	}
	if m.Focused {
		var cmd tea.Cmd
		m.Viewport, cmd = m.Viewport.Update(msg)
		return m, cmd
	}
	return m, nil
}

// View renders the git panel.
func (m Model) View() string {
	branchLabel := ""
	if m.HasGit {
		branchLabel = lipgloss.NewStyle().Foreground(styles.ColorCyan).Bold(true).Render("⎇ " + m.Branch)
	} else {
		branchLabel = lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  no git")
	}

	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(strings.Repeat("─", m.Width-4))
	m.Viewport.Width = m.Width - 4
	m.Viewport.Height = m.Height - 6
	inner := m.Viewport.View()
	full := branchLabel + "\n" + sep + "\n" + inner
	box := styles.PanelBox(m.Focused, m.Width, m.Height)
	return box.Render(full)
}
