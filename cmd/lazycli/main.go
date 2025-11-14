package main

import (
	"os"

	"github.com/Spacelocust/lazycli/internal/tools"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// cfg := config.Load()

	c := tools.NewCmd(os.Args[1:]...)

	// Initialize the main model
	m := models.NewMain(c)

	// // // Create and run the program
	p := tea.NewProgram(
		&m,
		// tea.WithAltScreen(),       // Use alternate screen buffer
		tea.WithMouseCellMotion(), // Enable mouse support
	)

	if _, err := p.Run(); err != nil {
		panic(err)
	}
}
