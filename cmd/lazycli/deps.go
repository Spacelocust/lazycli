package main

import (
	"os"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
)

// Injectable doubles behind the run(args) seam. Tests replace them to
// control Global config discovery and command execution without touching
// real process state; production keeps the os defaults. The run(args)
// signature stays stable.
var (
	// userConfigDir resolves the per-OS user config directory used for the
	// default Global config path.
	userConfigDir = os.UserConfigDir
	// getenv looks up environment variables, notably LAZYCLI_CONFIG.
	getenv = os.Getenv

	// loadGlobalConfig loads the Global config for the Registered-command
	// path. Tests replace it with a spy to pin that management commands —
	// help above all — never load the Config: help only resolves the path
	// for its Location line, which performs no file read.
	loadGlobalConfig = config.LoadGlobal

	// tuiRunner builds the command Runner for the Registered-command TUI
	// path. Tests replace it with a spy to pin that management commands —
	// guided Key binding creation above all — never execute commands.
	tuiRunner = func() command.Runner { return command.OSRunner{} }
	// tuiHandoff builds the UI handoff for the Registered-command TUI path,
	// spied the same way as tuiRunner.
	tuiHandoff = func() ui.Handoff { return ui.ExecHandoff{} }
)
