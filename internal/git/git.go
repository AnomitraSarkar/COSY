package git

import (
	"fmt"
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
	m.HasGit = m.Branch != ""
	m.Viewport.SetContent(m.buildTree())
}

func (m *Model) currentBranch() string {
	out, err := exec.Command("git", "-C", m.RepoDir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// buildTree builds a styled commit tree string.
func (m *Model) buildTree() string {
	if !m.HasGit && m.Branch == "" {
		return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  no git repo")
	}

	// Get all local branches with HEAD marker
	branches := m.localBranches()

	// Get recent log with graph
	logLines := m.gitLogLines()

	var sb strings.Builder

	// ── Branch list at top ──────────────────────────────────────
	sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorMuted).
		Render("BRANCHES") + "\n")
	for _, b := range branches {
		var line string
		if b == m.Branch {
			line = lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).
				Render("  ● " + b + " ◀")
		} else {
			line = lipgloss.NewStyle().Foreground(styles.ColorBlue).
				Render("  ○ " + b)
		}
		sb.WriteString(line + "\n")
	}

	if len(logLines) > 0 {
		sb.WriteString("\n")
		sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorMuted).
			Render("COMMITS") + "\n")
	}

	// ── Commit log ──────────────────────────────────────────────
	for _, entry := range logLines {
		sb.WriteString(entry + "\n")
	}

	return sb.String()
}

func (m *Model) localBranches() []string {
	out, err := exec.Command("git", "-C", m.RepoDir, "branch").Output()
	if err != nil {
		return nil
	}
	var branches []string
	for _, line := range strings.Split(string(out), "\n") {
		b := strings.TrimSpace(strings.TrimPrefix(line, "*"))
		if b != "" {
			branches = append(branches, b)
		}
	}
	return branches
}

func (m *Model) gitLogLines() []string {
	// format: graph_chars HASH REFS SUBJECT
	out, err := exec.Command("git", "-C", m.RepoDir,
		"log", "--graph",
		"--pretty=format:%x00%h%x00%D%x00%s",
		"--all", "-20").Output()
	if err != nil {
		return nil
	}

	var result []string
	for _, raw := range strings.Split(string(out), "\n") {
		result = append(result, formatLogLine(raw))
	}
	return result
}

// formatLogLine parses and styles a single git log line.
// Lines may be graph-only (no NUL delimiter) or commit lines.
func formatLogLine(raw string) string {
	parts := strings.SplitN(raw, "\x00", 4)
	if len(parts) < 4 {
		// Graph-only line (just connectors like │ ├─ └─)
		graph := colorizeGraph(raw)
		return graph
	}

	graphPart := parts[0]
	hash := parts[1]
	refs := parts[2]
	subject := parts[3]

	// Truncate subject
	if len(subject) > 28 {
		subject = subject[:25] + "…"
	}

	// Style each piece
	graphS := colorizeGraph(graphPart)
	hashS := lipgloss.NewStyle().Foreground(styles.ColorYellow).Render(hash)

	var refS string
	if refs != "" {
		refParts := strings.Split(refs, ", ")
		var styled []string
		for _, r := range refParts {
			r = strings.TrimSpace(r)
			if strings.HasPrefix(r, "HEAD") {
				styled = append(styled, lipgloss.NewStyle().
					Foreground(styles.ColorRed).Bold(true).Render(r))
			} else if strings.HasPrefix(r, "tag:") {
				styled = append(styled, lipgloss.NewStyle().
					Foreground(styles.ColorOrange).Render(r))
			} else {
				styled = append(styled, lipgloss.NewStyle().
					Foreground(styles.ColorCyan).Render(r))
			}
		}
		refS = " (" + strings.Join(styled, lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(", ")) + ")"
	}

	subjectS := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(subject)

	return fmt.Sprintf("%s%s%s %s", graphS, hashS, refS, subjectS)
}

// colorizeGraph applies muted color to git graph connector characters.
func colorizeGraph(s string) string {
	if strings.TrimSpace(s) == "" {
		return s
	}
	return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(s)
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
	title := styles.PanelTitleStyle.Render(" Git")
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(strings.Repeat("─", m.Width-4))

	m.Viewport.Width = m.Width - 4
	m.Viewport.Height = m.Height - 6
	inner := m.Viewport.View()

	full := title + "\n" + sep + "\n" + inner
	box := styles.PanelBox(m.Focused, m.Width, m.Height)
	return box.Render(full)
}
