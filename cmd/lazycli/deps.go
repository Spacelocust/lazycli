package main

import "os"

// Injectable doubles behind the run(args) seam. Tests replace them to
// control Global config discovery without touching real process state;
// production keeps the os defaults. The run(args) signature stays stable.
var (
	// userConfigDir resolves the per-OS user config directory used for the
	// default Global config path.
	userConfigDir = os.UserConfigDir
	// getenv looks up environment variables, notably LAZYCLI_CONFIG.
	getenv = os.Getenv
)
