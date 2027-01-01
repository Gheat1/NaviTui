package main

// NaviTui — a fast, animated TUI player for Navidrome.
// Built on Bubble Tea and lipgloss; playback via mpv; cover art via
// pixelated block art that works in every terminal.

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Gheat1/NaviTui/internal/app"
)

var Version = "dev" // set via ldflags at build time

func main() {
	model := app.NewModel()
	// Mouse is enabled for phone/touch use (Termux maps taps to clicks) and
	// for wheel scrolling on desktop.
	p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "navitui: %v\n", err)
		os.Exit(1)
	}
}
