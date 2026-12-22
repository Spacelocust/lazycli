package main

import (
	"fmt"
	"os"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "lazycli:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd, err := command.New(args...)
	if err != nil {
		return err
	}

	cfg, err := config.Load("config.yml")
	if err != nil {
		return err
	}

	profile, err := cfg.ProfileFor(cmd.String())
	if err != nil {
		return err
	}

	model := models.NewList(models.Deps{
		Cmd:         cmd,
		Profile:     profile,
		Runner:      command.OSRunner{},
		LinesToSkip: profile.LinesToSkip,
	})
	defer model.Close()
	program := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err = program.Run()
	return err
}
