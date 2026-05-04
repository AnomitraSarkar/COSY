package statusbar

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"gotide/internal/styles"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TickMsg is sent every second to update the clock.
type TickMsg time.Time

// Model is the status bar model.
type Model struct {
	Branch    string
	Language  string
	Width     int
	WorkDir   string
	CursorRow int // 1-based for display
	CursorCol int // 1-based for display
}

// New creates a status bar.
func New(workDir string, w int) Model {
	m := Model{
		WorkDir:  workDir,
		Width:    w,
		Language: "text",
	}
	m.Branch = m.currentBranch()
	return m
}

func (m *Model) currentBranch() string {
	out, err := exec.Command("git", "-C", m.WorkDir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Tick returns a command that ticks every second.
func Tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return Tick()
}

// Update handles tick and updates.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg.(type) {
	case TickMsg:
		m.Branch = m.currentBranch()
		return m, Tick()
	}
	return m, nil
}

// SetBranch updates the displayed branch.
func (m *Model) SetBranch(branch string) {
	m.Branch = branch
}

// SetCursor updates the cursor position for display.
func (m *Model) SetCursor(row, col int) {
	m.CursorRow = row
	m.CursorCol = col
}

// SetLanguage updates the displayed language.
func (m *Model) SetLanguage(lang string) {
	m.Language = lang
}

// View renders the status bar.
func (m Model) View() string {
	now := time.Now().Format("Mon Jan 02  15:04:05")

	// Left section: ⎇ branch  then  row:col
	var branchStr string
	if m.Branch != "" {
		branchStr = styles.StatusBranchStyle.Render("⎇  " + m.Branch)
	} else {
		branchStr = styles.StatusBranchStyle.Render("⎇  no git")
	}

	cursorStr := lipgloss.NewStyle().
		Foreground(styles.ColorRed).
		Background(styles.ColorDark).
		Bold(true).
		Padding(0, 1).
		Render(fmt.Sprintf("%d:%d", m.CursorRow, m.CursorCol))

	leftStr := branchStr + cursorStr

	// Center: language
	langIcon := langIcon(m.Language)
	centerStr := styles.StatusLangStyle.Render(langIcon + "  " + m.Language)

	// Right: time
	rightStr := styles.StatusTimeStyle.Render(" " + now + " ")

	// Calculate spacing
	leftW := lipgloss.Width(leftStr)
	centerW := lipgloss.Width(centerStr)
	rightW := lipgloss.Width(rightStr)
	total := m.Width

	leftPad := (total/2 - centerW/2) - leftW
	if leftPad < 1 {
		leftPad = 1
	}
	rightPad := total - leftW - leftPad - centerW - rightW
	if rightPad < 1 {
		rightPad = 1
	}

	filler := func(n int) string {
		if n < 0 {
			n = 0
		}
		return lipgloss.NewStyle().Background(styles.ColorDark).Render(strings.Repeat(" ", n))
	}

	bar := leftStr +
		filler(leftPad) +
		centerStr +
		filler(rightPad) +
		rightStr

	return styles.StatusBarStyle.Width(total).Render(bar)
}

func langIcon(lang string) string {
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
		"YAML":       "󰈙",
		"JSON":       "",
		"TOML":       "",
		"Markdown":   "",
		"HTML":       "",
		"CSS":        "",
		"SQL":        "",
		"text":       "",
	}
	if icon, ok := icons[lang]; ok {
		return icon
	}
	return ""
}

// LangFromExt maps a file extension to a language name.
func LangFromExt(ext string) string {
	m := map[string]string{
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
		".scss":  "CSS",
		".sql":   "SQL",
		".proto": "Protobuf",
		".lua":   "Lua",
		".kt":    "Kotlin",
		".swift": "Swift",
		".php":   "PHP",
	}
	if lang, ok := m[strings.ToLower(ext)]; ok {
		return lang
	}
	return fmt.Sprintf("%s file", strings.TrimPrefix(ext, "."))
}
