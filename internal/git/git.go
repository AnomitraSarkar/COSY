package git

import (
	"fmt"
	"os/exec"
	"strings"

	"cosy/internal/styles"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// RefreshMsg triggers a git log refresh.
type RefreshMsg struct{}

// OpResultMsg carries the result of an async git operation.
type OpResultMsg struct {
	Op     string
	Output string
	IsErr  bool
}

type panelMode int

const (
	modeNormal panelMode = iota
	modeCommit           // text input for commit message
	modeDialog           // result / error info dialog
	modeMerge            // branch picker for merge
)

// Model is the git panel model.
type Model struct {
	Viewport       viewport.Model
	RepoDir        string
	Focused        bool
	Width          int
	Height         int
	HasGit         bool
	Branch         string
	Branches       []string
	BranchCursor   int // selected branch index in the branch list
	Mode           panelMode
	CommitInput    string
	CommitCursor   int
	MergeCursor    int      // selected index in merge branch picker
	MergeBranches  []string // other branches available to merge in
	DialogTitle    string
	DialogMsg      string
	DialogIsErr    bool
	LastStatus     string // brief status line below tree
	LastStatusOK   bool
}

// New creates a new git panel.
func New(repoDir string) Model {
	vp := viewport.New(20, 10)
	m := Model{
		Viewport: vp,
		RepoDir:  repoDir,
		Width:    30,
		Height:   10,
	}
	m.Refresh()
	return m
}

// Refresh re-runs git queries synchronously.
func (m *Model) Refresh() {
	m.Branch = m.currentBranch()
	m.HasGit = m.Branch != ""
	m.Branches = m.localBranches()
	m.Viewport.SetContent(m.buildTree())
}

func (m *Model) currentBranch() string {
	out, err := exec.Command("git", "-C", m.RepoDir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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

// buildTree builds the styled branch + commit tree string.
func (m *Model) buildTree() string {
	if !m.HasGit {
		return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  no git repo")
	}

	var sb strings.Builder
	w := m.Width - 4

	// ── Branch list ─────────────────────────────────────────────
	sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorMuted).Bold(true).Render("BRANCHES") + "\n")
	for i, b := range m.Branches {
		var line string
		isCurrent := b == m.Branch
		isSelected := i == m.BranchCursor && m.Focused

		bullet := "  ○ "
		if isCurrent {
			bullet = "  ● "
		}
		label := truncate(bullet+b, w)

		switch {
		case isSelected && isCurrent:
			line = lipgloss.NewStyle().
				Background(lipgloss.Color("#3A3F4B")).
				Foreground(styles.ColorYellow).Bold(true).
				Width(w).Render(label)
		case isSelected:
			line = lipgloss.NewStyle().
				Background(lipgloss.Color("#3A3F4B")).
				Foreground(styles.ColorBlue).
				Width(w).Render(label)
		case isCurrent:
			line = lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render(label + " ◀")
		default:
			line = lipgloss.NewStyle().Foreground(styles.ColorBlue).Render(label)
		}
		sb.WriteString(line + "\n")
	}

	// ── Commit log ──────────────────────────────────────────────
	sb.WriteString("\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorMuted).Bold(true).Render("COMMITS") + "\n")
	logLines := m.gitLogLines()
	for _, l := range logLines {
		sb.WriteString(l + "\n")
	}

	// ── Status ───────────────────────────────────────────────────
	if m.LastStatus != "" {
		sb.WriteString("\n")
		style := lipgloss.NewStyle().Foreground(styles.ColorGreen)
		if !m.LastStatusOK {
			style = lipgloss.NewStyle().Foreground(styles.ColorRed)
		}
		sb.WriteString(style.Render(truncate("  "+m.LastStatus, w)) + "\n")
	}

	// ── Hint bar (only when focused) ────────────────────────────
	if m.Focused {
		sb.WriteString("\n")
		hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).
			Render("^A add  ^C commit  ^P push  ^F pull  ^B merge")
		sb.WriteString(hint + "\n")
	}

	return sb.String()
}

func (m *Model) gitLogLines() []string {
	out, err := exec.Command("git", "-C", m.RepoDir,
		"log", "--graph",
		"--pretty=format:%x00%h%x00%D%x00%s",
		"--all", "-15").Output()
	if err != nil {
		return nil
	}
	var result []string
	for _, raw := range strings.Split(string(out), "\n") {
		result = append(result, formatLogLine(raw, m.Width-4))
	}
	return result
}

func formatLogLine(raw string, maxW int) string {
	parts := strings.SplitN(raw, "\x00", 4)
	if len(parts) < 4 {
		return lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(truncate(raw, maxW))
	}
	graphPart := parts[0]
	hash := parts[1]
	refs := parts[2]
	subject := parts[3]

	subjectMax := maxW - len(graphPart) - len(hash) - 2
	if subjectMax < 4 {
		subjectMax = 4
	}
	if len(subject) > subjectMax {
		subject = subject[:subjectMax-1] + "…"
	}

	graphS := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(graphPart)
	hashS := lipgloss.NewStyle().Foreground(styles.ColorYellow).Render(hash)

	var refS string
	if refs != "" {
		refParts := strings.Split(refs, ", ")
		var styled []string
		for _, r := range refParts {
			r = strings.TrimSpace(r)
			if strings.HasPrefix(r, "HEAD") {
				styled = append(styled, lipgloss.NewStyle().Foreground(styles.ColorRed).Bold(true).Render(r))
			} else if strings.HasPrefix(r, "tag:") {
				styled = append(styled, lipgloss.NewStyle().Foreground(styles.ColorOrange).Render(r))
			} else {
				styled = append(styled, lipgloss.NewStyle().Foreground(styles.ColorCyan).Render(r))
			}
		}
		refS = "(" + strings.Join(styled, ",") + ")"
	}

	subjectS := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(subject)
	if refS != "" {
		return fmt.Sprintf("%s%s %s %s", graphS, hashS, refS, subjectS)
	}
	return fmt.Sprintf("%s%s %s", graphS, hashS, subjectS)
}

// ── Async git operations ──────────────────────────────────────────────────────

func runGitCmd(repoDir, op string, args ...string) tea.Cmd {
	return func() tea.Msg {
		fullArgs := append([]string{"-C", repoDir}, args...)
		out, err := exec.Command("git", fullArgs...).CombinedOutput()
		output := strings.TrimSpace(string(out))
		return OpResultMsg{Op: op, Output: output, IsErr: err != nil}
	}
}

func (m *Model) cmdAdd() tea.Cmd    { return runGitCmd(m.RepoDir, "add", "add", "-A") }
func (m *Model) cmdPull() tea.Cmd   { return runGitCmd(m.RepoDir, "pull", "pull") }
func (m *Model) cmdPush() tea.Cmd   { return runGitCmd(m.RepoDir, "push", "push") }
func (m *Model) cmdMerge(branch string) tea.Cmd {
	return runGitCmd(m.RepoDir, "merge", "merge", branch)
}
func (m *Model) cmdCheckout(branch string) tea.Cmd {
	return runGitCmd(m.RepoDir, "checkout", "checkout", branch)
}
func (m *Model) cmdCommit(msg string) tea.Cmd {
	return runGitCmd(m.RepoDir, "commit", "commit", "-m", msg)
}

func (m *Model) hasRemote() bool {
	out, err := exec.Command("git", "-C", m.RepoDir, "remote").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

// ── Init / Update / View ──────────────────────────────────────────────────────

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {

	case RefreshMsg:
		m.Refresh()
		return m, nil

	case OpResultMsg:
		m.LastStatus = msg.Output
		m.LastStatusOK = !msg.IsErr
		if msg.IsErr {
			m.DialogTitle = "Error — " + msg.Op
			m.DialogMsg = msg.Output
			m.DialogIsErr = true
			m.Mode = modeDialog
		} else {
			m.Mode = modeNormal
			if msg.Op == "checkout" || msg.Op == "pull" || msg.Op == "commit" || msg.Op == "push" || msg.Op == "merge" {
				m.Refresh()
			}
		}
		return m, nil

	case tea.KeyMsg:
		// ── Dialog mode — any key dismisses ─────────────────────
		if m.Mode == modeDialog {
			m.Mode = modeNormal
			return m, nil
		}

		// ── Merge picker mode ────────────────────────────────────
		if m.Mode == modeMerge {
			return m.updateMergeMode(msg)
		}

		// ── Commit input mode ────────────────────────────────────
		if m.Mode == modeCommit {
			return m.updateCommitMode(msg)
		}

		// ── Normal mode ──────────────────────────────────────────
		if !m.Focused {
			return m, nil
		}
		switch msg.String() {
		case "up", "k":
			if m.BranchCursor > 0 {
				m.BranchCursor--
				m.Viewport.SetContent(m.buildTree())
			}
			return m, nil
		case "down", "j":
			if m.BranchCursor < len(m.Branches)-1 {
				m.BranchCursor++
				m.Viewport.SetContent(m.buildTree())
			}
			return m, nil
		case "enter":
			if m.BranchCursor < len(m.Branches) {
				target := m.Branches[m.BranchCursor]
				if target != m.Branch {
					return m, m.cmdCheckout(target)
				}
			}
			return m, nil
		case "ctrl+a":
			return m, m.cmdAdd()
		case "ctrl+b":
			// Open merge branch picker
			var others []string
			for _, b := range m.Branches {
				if b != m.Branch {
					others = append(others, b)
				}
			}
			if len(others) == 0 {
				m.DialogTitle = "Merge"
				m.DialogMsg = "No other branches to merge into " + m.Branch + "."
				m.DialogIsErr = false
				m.Mode = modeDialog
				return m, nil
			}
			m.MergeBranches = others
			m.MergeCursor = 0
			m.Mode = modeMerge
			return m, nil
		case "ctrl+c":
			m.Mode = modeCommit
			m.CommitInput = ""
			m.CommitCursor = 0
			return m, nil
		case "ctrl+p":
			if !m.hasRemote() {
				m.DialogTitle = "No Remote"
				m.DialogMsg = "No remote repository configured.\nUse: git remote add origin <url>"
				m.DialogIsErr = false
				m.Mode = modeDialog
				return m, nil
			}
			return m, m.cmdPush()
		case "ctrl+f":
			return m, m.cmdPull()
		}
	}

	if m.Focused {
		var cmd tea.Cmd
		m.Viewport, cmd = m.Viewport.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateCommitMode(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.Mode = modeNormal
		return m, nil
	case tea.KeyEnter:
		if strings.TrimSpace(m.CommitInput) == "" {
			return m, nil
		}
		msg := m.CommitInput
		m.Mode = modeNormal
		m.CommitInput = ""
		return m, m.cmdCommit(msg)
	case tea.KeyBackspace:
		if m.CommitCursor > 0 {
			m.CommitInput = m.CommitInput[:m.CommitCursor-1] + m.CommitInput[m.CommitCursor:]
			m.CommitCursor--
		}
	case tea.KeyLeft:
		if m.CommitCursor > 0 {
			m.CommitCursor--
		}
	case tea.KeyRight:
		if m.CommitCursor < len(m.CommitInput) {
			m.CommitCursor++
		}
	case tea.KeyRunes:
		m.CommitInput = m.CommitInput[:m.CommitCursor] + string(msg.Runes) + m.CommitInput[m.CommitCursor:]
		m.CommitCursor += len(msg.Runes)
	case tea.KeySpace:
		m.CommitInput = m.CommitInput[:m.CommitCursor] + " " + m.CommitInput[m.CommitCursor:]
		m.CommitCursor++
	}
	return m, nil
}

// View renders the git panel.
func (m Model) View() string {
	title := styles.PanelTitleStyle.Render(" Git")
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(strings.Repeat("─", m.Width-4))

	innerH := m.Height - 6
	if innerH < 1 {
		innerH = 1
	}
	m.Viewport.Width = m.Width - 4
	m.Viewport.Height = innerH

	var inner string
	switch m.Mode {
	case modeCommit:
		inner = m.renderCommitDialog()
	case modeDialog:
		inner = m.renderInfoDialog()
	case modeMerge:
		inner = m.renderMergeDialog()
	default:
		inner = m.Viewport.View()
	}

	full := title + "\n" + sep + "\n" + inner
	box := styles.PanelBox(m.Focused, m.Width, m.Height)
	return box.Render(full)
}

func (m Model) renderCommitDialog() string {
	w := m.Width - 6
	if w < 10 {
		w = 10
	}

	titleS := lipgloss.NewStyle().Foreground(styles.ColorYellow).Bold(true).Render("  Commit Message")
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  " + strings.Repeat("─", w))

	// Input line with block cursor
	input := m.CommitInput
	cur := m.CommitCursor
	if cur > len(input) {
		cur = len(input)
	}
	before := input[:cur]
	cursorChar := " "
	after := ""
	if cur < len(input) {
		cursorChar = string(input[cur])
		after = input[cur+1:]
	}
	beforeS := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(before)
	cursorS := lipgloss.NewStyle().Background(styles.ColorYellow).Foreground(styles.ColorDark).Bold(true).Render(cursorChar)
	afterS := lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(after)
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(styles.ColorPurple).
		Width(w).Render(beforeS + cursorS + afterS)

	hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  Enter ✓  Esc ✗")

	return strings.Join([]string{"", titleS, sep, "", "  " + inputBox, "", hint}, "\n")
}

func (m Model) renderInfoDialog() string {
	w := m.Width - 6
	if w < 10 {
		w = 10
	}
	titleColor := styles.ColorBlue
	if m.DialogIsErr {
		titleColor = styles.ColorRed
	}
	titleS := lipgloss.NewStyle().Foreground(titleColor).Bold(true).Render("  " + m.DialogTitle)
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  " + strings.Repeat("─", w))

	// Word-wrap message to fit width
	msgLines := wrapText(m.DialogMsg, w)
	var msgRendered []string
	for _, l := range msgLines {
		msgRendered = append(msgRendered, "  "+lipgloss.NewStyle().Foreground(styles.ColorForeground).Render(l))
	}

	hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).Render("  any key to dismiss")
	parts := []string{"", titleS, sep, ""}
	parts = append(parts, msgRendered...)
	parts = append(parts, "", hint)
	return strings.Join(parts, "\n")
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func (m Model) updateMergeMode(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.Mode = modeNormal
	case "up", "k":
		if m.MergeCursor > 0 {
			m.MergeCursor--
		}
	case "down", "j":
		if m.MergeCursor < len(m.MergeBranches)-1 {
			m.MergeCursor++
		}
	case "enter":
		if m.MergeCursor < len(m.MergeBranches) {
			branch := m.MergeBranches[m.MergeCursor]
			m.Mode = modeNormal
			return m, m.cmdMerge(branch)
		}
	}
	return m, nil
}

func (m Model) renderMergeDialog() string {
	w := m.Width - 6
	if w < 10 {
		w = 10
	}

	titleS := lipgloss.NewStyle().Foreground(styles.ColorPurple).Bold(true).
		Render("  Merge into: " + m.Branch)
	sep := lipgloss.NewStyle().Foreground(styles.ColorMuted).
		Render("  " + strings.Repeat("─", w))

	var sb strings.Builder
	for i, b := range m.MergeBranches {
		label := "  ○ " + b
		if i == m.MergeCursor {
			sb.WriteString(lipgloss.NewStyle().
				Background(lipgloss.Color("#3A3F4B")).
				Foreground(styles.ColorPurple).Bold(true).
				Width(w).Render(label) + "\n")
		} else {
			sb.WriteString(lipgloss.NewStyle().Foreground(styles.ColorBlue).Render(label) + "\n")
		}
	}

	hint := lipgloss.NewStyle().Foreground(styles.ColorMuted).
		Render("  ↑↓ / jk select   Enter merge   Esc cancel")
	return strings.Join([]string{"", titleS, sep, "", sb.String(), hint}, "\n")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

func wrapText(s string, width int) []string {
	if width < 4 {
		width = 4
	}
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		if len(paragraph) <= width {
			lines = append(lines, paragraph)
			continue
		}
		for len(paragraph) > width {
			lines = append(lines, paragraph[:width])
			paragraph = paragraph[width:]
		}
		if paragraph != "" {
			lines = append(lines, paragraph)
		}
	}
	return lines
}

