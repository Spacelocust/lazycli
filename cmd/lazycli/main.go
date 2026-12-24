package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

// Build information for release binaries. GoReleaser's default linker flags
// (-X main.version=... -X main.commit=... -X main.date=...) stamp these plain
// string variables at release time; local builds keep the defaults, so an
// unstamped binary reports version dev with no commit or date.
var (
	version = "dev"
	commit  string
	date    string
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		// Cancellation is the one fatal error printed without the
		// "lazycli: " prefix: the guided flow already wrote the bare
		// "cancelled" line itself.
		if !errors.Is(err, errCancelled) {
			fmt.Fprintln(os.Stderr, "lazycli:", err)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "--version" {
		fmt.Printf("version: %s\ncommit: %s\ndate: %s\n", version, commit, date)
		return nil
	}

	// Raw leading tokens enter management dispatch before Registered-command
	// handling. This slice reserves the config and create namespaces and the
	// leading -- Registered-command escape; help and --help still follow the
	// Registered-command path until their own slice lands. The branches stay
	// one else-if chain so a leading -- escape bypasses all of them.
	if len(args) > 0 && args[0] == "--" {
		// The escape strips one leading --; every remaining token passes
		// verbatim to registered matching and execution.
		args = args[1:]
	} else if len(args) > 0 && args[0] == "config" {
		return runConfig(args[1:])
	} else if len(args) > 0 && args[0] == "create" {
		return runCreate(args[1:])
	}

	cmd, err := command.New(args...)
	if err != nil {
		return err
	}

	// The Config loads from the Global config path: the LAZYCLI_CONFIG
	// override when set, otherwise the per-OS user config directory.
	cfg, err := config.LoadGlobal(getenv, userConfigDir)
	if err != nil {
		return err
	}

	profile, err := cfg.ProfileFor(cmd.String())
	if err != nil {
		return err
	}

	// The logical Workspace starts at the invocation directory; Move changes
	// it without ever changing the process-global directory.
	invocationDir, err := os.Getwd()
	if err != nil {
		return err
	}

	model := models.NewList(models.Deps{
		Cmd:         cmd,
		Profile:     profile,
		Runner:      tuiRunner(),
		Handoff:     tuiHandoff(),
		LinesToSkip: profile.LinesToSkip,
		ShowHeader:  profile.ShowHeader,
		Workspace:   workspace.New(invocationDir),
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
