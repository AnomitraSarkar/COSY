package styles

import "github.com/charmbracelet/lipgloss"

// Color palette — One Dark inspired, high contrast, less green, more yellow+blue
const (
	ColorBackground  = lipgloss.Color("#282C34")
	ColorTabBar      = lipgloss.Color("#21252B")
	ColorMagenta     = lipgloss.Color("#C678DD")
	ColorPurple      = lipgloss.Color("#9D4EDD") // vibrant purple for editor
	ColorBlue        = lipgloss.Color("#61AFEF")
	ColorGreen       = lipgloss.Color("#98C379")
	ColorYellow      = lipgloss.Color("#E5C07B")
	ColorCyan        = lipgloss.Color("#56B6C2")
	ColorOrange      = lipgloss.Color("#D19A66")
	ColorRed         = lipgloss.Color("#E06C75")
	ColorForeground  = lipgloss.Color("#ABB2BF")
	ColorMuted       = lipgloss.Color("#5C6370")
	ColorDark        = lipgloss.Color("#21252B")
	ColorActiveTab   = lipgloss.Color("#E5C07B") // Yellow — bright, stands out
	ColorInactiveTab = lipgloss.Color("#7F848E")
)

// Border styles
var (
	FocusedBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBlue) // Blue focus border

	EditorFocusedBorder = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorPurple) // Purple for editor

	UnfocusedBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorMuted)

	// Tab bar
	TabBarStyle = lipgloss.NewStyle().
			Background(ColorTabBar).
			Foreground(ColorForeground)

	ActiveTabStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#2C313A")).
			Foreground(ColorActiveTab). // Yellow active tab
			Bold(true).
			Padding(0, 1)

	InactiveTabStyle = lipgloss.NewStyle().
				Background(ColorTabBar).
				Foreground(ColorInactiveTab).
				Padding(0, 1)

	// Status bar sections
	StatusBranchStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true).
				Padding(0, 1)

	StatusLangStyle = lipgloss.NewStyle().
			Foreground(ColorYellow). // Yellow instead of green
			Bold(true).
			Padding(0, 1)

	StatusTimeStyle = lipgloss.NewStyle().
			Foreground(ColorBlue). // Blue for time
			Padding(0, 1)

	StatusBarStyle = lipgloss.NewStyle().
			Background(ColorDark).
			Foreground(ColorForeground)

	// Explorer — blue for dirs, yellow for cursor
	ExplorerDirStyle = lipgloss.NewStyle().
				Foreground(ColorBlue).
				Bold(true)

	ExplorerFileStyle = lipgloss.NewStyle().
				Foreground(ColorForeground)

	ExplorerSelectedStyle = lipgloss.NewStyle().
				Background(ColorBlue).
				Foreground(ColorDark).
				Bold(true)

	ExplorerCursorStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#2C313A")).
				Foreground(ColorYellow) // Yellow cursor text

	// Git panel
	GitStyle = lipgloss.NewStyle().
			Foreground(ColorOrange)

	// Title / label styles — blue title
	PanelTitleStyle = lipgloss.NewStyle().
			Foreground(ColorBlue).
			Bold(true).
			Padding(0, 1)
)

// PanelBox returns a bordered box style sized to w x h (including border).
func PanelBox(focused bool, w, h int) lipgloss.Style {
	base := UnfocusedBorder
	if focused {
		base = FocusedBorder
	}
	return base.Width(w - 2).Height(h - 2)
}

// EditorPanelBox returns a purple-bordered box for the editor.
func EditorPanelBox(focused bool, w, h int) lipgloss.Style {
	if focused {
		return EditorFocusedBorder.Width(w - 2).Height(h - 2)
	}
	return UnfocusedBorder.Width(w - 2).Height(h - 2)
}

