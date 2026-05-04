package main

import (
	"fmt"
	"os"

	appmodel "gotide/internal/model"
	"gotide/internal/terminal"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	workDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error getting working directory: %v\n", err)
		os.Exit(1)
	}
    fmt.Println("Initiating... [TEST]")
	// If an argument is passed, use it as the working directory
	if len(os.Args) > 1 {
		workDir = os.Args[1]
		if info, err := os.Stat(workDir); err != nil || !info.IsDir() {
			fmt.Fprintf(os.Stderr, "not a valid directory: %s\n", workDir)
			os.Exit(1)
		}
	}

	m := appmodel.New(workDir)

	// Start the embedded terminal
	m.Terminal = terminal.New(workDir, 80, 10)
	m.TerminalVisible = true

	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
