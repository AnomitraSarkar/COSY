package explorer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cosy/internal/styles"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// FileOpenMsg is sent when the user opens a file.
type FileOpenMsg struct {
	Path    string
	Name    string
	Content string
}

// RenameMsg requests renaming the file/directory at Path.
type RenameMsg struct {
	Path string
	Name string
}

// NewFileMsg requests creating a new file in Dir.
type NewFileMsg struct{ Dir string }
type DeletePathMsg struct {
	Path  string
	IsDir bool
}

// Node represents a file/directory in the tree.
type Node struct {
	Name     string
	Path     string
	IsDir    bool
	Expanded bool
	Depth    int
	Children []*Node
	Loaded   bool
}

// Model is the file explorer model.
type Model struct {
	Root       *Node
	Flat       []*Node // flattened visible nodes
	Cursor     int
	Selected   map[string]bool
	Focused    bool
	Width      int
	Height     int
	Offset     int    // scroll offset
	ShowHidden bool   // toggle with "."
	Pending    string // partial multi-key sequence (e.g. "g" waiting for "gg")
}

// New creates an explorer rooted at dir.
func New(dir string) Model {
	root := &Node{
		Name:     filepath.Base(dir),
		Path:     dir,
		IsDir:    true,
		Depth:    0,
		Expanded: true,
	}
	m := Model{
		Root:     root,
		Selected: make(map[string]bool),
		Width:    30,
		Height:   20,
	}
	loadChildren(root, false)
	m.flatten()
	return m
}

func loadChildren(n *Node, showHidden bool) {
	entries, err := os.ReadDir(n.Path)
	if err != nil {
		n.Loaded = true
		return
	}
	n.Children = nil
	for _, e := range entries {
		if !showHidden && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		child := &Node{
			Name:  e.Name(),
			Path:  filepath.Join(n.Path, e.Name()),
			IsDir: e.IsDir(),
			Depth: n.Depth + 1,
		}
		n.Children = append(n.Children, child)
	}
	n.Loaded = true
}

func (m *Model) flatten() {
	m.Flat = nil
	var walk func(n *Node)
	walk = func(n *Node) {
		if n != m.Root {
			m.Flat = append(m.Flat, n)
		}
		if n.IsDir && n.Expanded {
			if !n.Loaded {
				loadChildren(n, m.ShowHidden)
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
	}
	walk(m.Root)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update handles key events for the explorer.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.Focused {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Resolve pending multi-key sequences first.
		prevPending := m.Pending
		m.Pending = ""

		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
				m.clampScroll()
			}
		case "down", "j":
			if m.Cursor < len(m.Flat)-1 {
				m.Cursor++
				m.clampScroll()
			}
		case "right", "l":
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				if n.IsDir {
					n.Expanded = true
					m.flatten()
				} else {
					return m, m.openFile()
				}
			}
		case "left", "h":
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				if n.IsDir && n.Expanded {
					n.Expanded = false
					m.flatten()
				} else {
					m.goToParent(n)
				}
			}
		case "enter":
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				// If there are selected items, open all selected files
				if len(m.Selected) > 0 {
					var cmds []tea.Cmd
					for path, sel := range m.Selected {
						if !sel {
							continue
						}
						for _, node := range m.Flat {
							if node.Path == path && !node.IsDir {
								captured := node
								cmds = append(cmds, func() tea.Msg {
									content, err := os.ReadFile(captured.Path)
									if err != nil {
										content = []byte{}
									}
									return FileOpenMsg{Path: captured.Path, Name: captured.Name, Content: string(content)}
								})
							}
						}
					}
					if len(cmds) > 0 {
						m.Selected = make(map[string]bool)
						return m, tea.Batch(cmds...)
					}
				}
				// Single item
				if n.IsDir {
					n.Expanded = !n.Expanded
					m.flatten()
				} else {
					return m, m.openFile()
				}
			}
		case "a":
			// New file in current dir
			dir := m.Root.Path
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				if n.IsDir {
					dir = n.Path
				} else {
					dir = filepath.Dir(n.Path)
				}
			}
			return m, func() tea.Msg { return NewFileMsg{Dir: dir} }
		case "d":
			// Delete file/dir under cursor
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				captured := n
				return m, func() tea.Msg {
					return DeletePathMsg{Path: captured.Path, IsDir: captured.IsDir}
				}
			}
		case " ":
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				m.Selected[n.Path] = !m.Selected[n.Path]
				if m.Cursor < len(m.Flat)-1 {
					m.Cursor++
					m.clampScroll()
				}
			}
		case "backspace", "-":
			// Navigate up to parent directory
			m.goUpDir()
		case "g":
			if prevPending == "g" {
				// gg → jump to top
				m.Cursor = 0
				m.clampScroll()
			} else {
				m.Pending = "g"
			}
		case "G":
			if len(m.Flat) > 0 {
				m.Cursor = len(m.Flat) - 1
			}
			m.clampScroll()
		case "r":
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				captured := n
				return m, func() tea.Msg {
					return RenameMsg{Path: captured.Path, Name: captured.Name}
				}
			}
		case ".":
			// Toggle hidden files
			m.ShowHidden = !m.ShowHidden
			m.resetLoaded(m.Root)
			m.flatten()
		case "o":
			// Re-root explorer at the selected directory
			if m.Cursor < len(m.Flat) {
				n := m.Flat[m.Cursor]
				if n.IsDir {
					newRoot := &Node{
						Name:     n.Name,
						Path:     n.Path,
						IsDir:    true,
						Depth:    0,
						Expanded: true,
					}
					loadChildren(newRoot, m.ShowHidden)
					m.Root = newRoot
					m.Cursor = 0
					m.Offset = 0
					m.flatten()
				}
			}
		}
	}
	return m, nil
}

// goUpDir re-roots the explorer at the parent directory.
func (m *Model) goUpDir() {
	parent := filepath.Dir(m.Root.Path)
	if parent == m.Root.Path {
		return // already at filesystem root
	}
	newRoot := &Node{
		Name:     filepath.Base(parent),
		Path:     parent,
		IsDir:    true,
		Depth:    0,
		Expanded: true,
	}
	loadChildren(newRoot, m.ShowHidden)
	// Re-expand the child that was the old root
	for _, child := range newRoot.Children {
		if child.Path == m.Root.Path {
			child.Expanded = true
			break
		}
	}
	m.Root = newRoot
	m.Cursor = 0
	m.Offset = 0
	m.flatten()
}

func (m *Model) goToParent(n *Node) {
	parentPath := filepath.Dir(n.Path)
	for i, node := range m.Flat {
		if node.Path == parentPath {
			m.Cursor = i
			m.clampScroll()
			return
		}
	}
}

// resetLoaded recursively marks all nodes as not loaded so the next flatten reloads from disk.
func (m *Model) resetLoaded(n *Node) {
	n.Loaded = false
	n.Children = nil
}

func (m *Model) clampScroll() {
	visible := m.Height - 4 // border + title
	if visible < 1 {
		visible = 1
	}
	if m.Cursor < m.Offset {
		m.Offset = m.Cursor
	}
	if m.Cursor >= m.Offset+visible {
		m.Offset = m.Cursor - visible + 1
	}
}

func (m *Model) openFile() tea.Cmd {
	if m.Cursor >= len(m.Flat) {
		return nil
	}
	n := m.Flat[m.Cursor]
	if n.IsDir {
		return nil
	}
	content, err := os.ReadFile(n.Path)
	if err != nil {
		content = []byte(fmt.Sprintf("error reading file: %v", err))
	}
	return func() tea.Msg {
		return FileOpenMsg{
			Path:    n.Path,
			Name:    n.Name,
			Content: string(content),
		}
	}
}

// Refresh reloads the tree from disk while preserving the expanded state of
// all directories and keeping the cursor position valid.
func (m *Model) Refresh() {
	// Snapshot which directory paths were expanded before we wipe the tree.
	expanded := make(map[string]bool)
	var collectExpanded func(n *Node)
	collectExpanded = func(n *Node) {
		if n.IsDir && n.Expanded {
			expanded[n.Path] = true
		}
		for _, c := range n.Children {
			collectExpanded(c)
		}
	}
	collectExpanded(m.Root)

	// Wipe all child slices so flatten re-reads from disk.
	var resetAll func(n *Node)
	resetAll = func(n *Node) {
		n.Loaded = false
		for _, c := range n.Children {
			resetAll(c)
		}
		n.Children = nil
	}
	resetAll(m.Root)

	// Iteratively flatten and restore expanded state. Each pass reveals the
	// next depth of children (since flatten only walks expanded nodes), so we
	// keep going until no new nodes need to be re-expanded.
	for {
		m.flatten()
		changed := false
		for _, n := range m.Flat {
			if n.IsDir && !n.Expanded && expanded[n.Path] {
				n.Expanded = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Clamp cursor in case items were removed.
	if len(m.Flat) == 0 {
		m.Cursor = 0
	} else if m.Cursor >= len(m.Flat) {
		m.Cursor = len(m.Flat) - 1
	}
	m.clampScroll()
}

// HandleMouseClick handles a mouse click at localY (relative to panel top-left border).
func (m Model) HandleMouseClick(localY int) (Model, tea.Cmd) {
	headerH := 4 // border + title + hint + sep (always shown now)
	itemIdx := localY - headerH + m.Offset
	if itemIdx < 0 || itemIdx >= len(m.Flat) {
		return m, nil
	}
	m.Cursor = itemIdx
	m.clampScroll()
	n := m.Flat[itemIdx]
	if n.IsDir {
		n.Expanded = !n.Expanded
		m.flatten()
		return m, nil
	}
	return m, m.openFile()
}

// View renders the file explorer.
func (m Model) View() string {
	visible := m.Height - 6 // title + hint + sep + border (always show hint now)
	if visible < 1 {
		visible = 1
	}

	var lines []string

	// Title row with root folder name
	title := styles.PanelTitleStyle.Render("󰙅  " + m.Root.Name)
	lines = append(lines, title)

	// Show parent hint if not at filesystem root
	parent := filepath.Dir(m.Root.Path)
	if parent != m.Root.Path {
		upHint := lipgloss.NewStyle().
			Foreground(styles.ColorMuted).
			Render("  ↑ .. (backspace)  .=hidden  O=root")
		lines = append(lines, upHint)
	} else {
		upHint := lipgloss.NewStyle().
			Foreground(styles.ColorMuted).
			Render("  .=hidden  O=set root")
		lines = append(lines, upHint)
	}

	lines = append(lines, lipgloss.NewStyle().Foreground(styles.ColorMuted).Render(strings.Repeat("─", m.Width-4)))

	end := m.Offset + visible
	if end > len(m.Flat) {
		end = len(m.Flat)
	}

	for i := m.Offset; i < end; i++ {
		n := m.Flat[i]
		indent := strings.Repeat("  ", n.Depth)
		var icon string

		if n.IsDir {
			if n.Expanded {
				icon = "▾ "
			} else {
				icon = "▸ "
			}
		} else {
			icon = "  "
		}

		label := indent + icon + n.Name
		// Truncate to fit width
		maxLen := m.Width - 4
		if len(label) > maxLen {
			label = label[:maxLen-1] + "…"
		}

		if i == m.Cursor && m.Focused {
			lineStyle := styles.ExplorerCursorStyle.Width(m.Width - 4)
			lines = append(lines, lineStyle.Render(label))
		} else if m.Selected[n.Path] {
			lineStyle := lipgloss.NewStyle().
				Background(lipgloss.Color("#2C313A")).
				Foreground(styles.ColorCyan).
				Width(m.Width - 4)
			lines = append(lines, lineStyle.Render(label))
		} else if n.IsDir {
			lines = append(lines, styles.ExplorerDirStyle.Render(label))
		} else {
			lines = append(lines, styles.ExplorerFileStyle.Render(label))
		}
	}

	// Pad remaining lines
	for len(lines) < m.Height-2 {
		lines = append(lines, "")
	}

	content := strings.Join(lines, "\n")
	box := styles.PanelBox(m.Focused, m.Width, m.Height)
	return box.Render(content)
}
