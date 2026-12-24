package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Spacelocust/lazycli/internal/config"
)

// runHelp dispatches the help management command. Help is top-level only —
// no topics; depth lives in the README — so the sole valid form is bare
// "help" and any argument is a syntax error before Config access.
func runHelp(args []string) error {
	if len(args) > 0 {
		return errors.New(`"help" accepts no arguments`)
	}
	printHelp()
	return nil
}

// runHelpFlag dispatches the --help global flag. Sole --help prints the same
// screen as help, byte-identical; extra arguments are a syntax error before
// Config access.
func runHelpFlag(args []string) error {
	if len(args) > 0 {
		return errors.New(`"--help" accepts no arguments`)
	}
	printHelp()
	return nil
}

// printHelp writes the byte-exact help screen to stdout. Plain text only: no
// color, no width detection, no wrapping (a long path may exceed 80 columns),
// no pager — the output is identical on TTY and non-TTY and in scripts. Help
// never reads the Config and never fails; the only live value on the screen
// is the Config section's Location line.
func printHelp() {
	fmt.Print(helpScreenTop)
	fmt.Printf("  Location: %s\n", helpLocation())
	fmt.Print(helpScreenBottom)
}

// helpScreenTop is the screen up to and including the Config section header;
// the live Location line is printed between helpScreenTop and
// helpScreenBottom. The text is the spec's byte-exact contract.
const helpScreenTop = `Usage:
  lazycli <command> [args...]       run a registered command
  lazycli create keybinding         create a key binding with guided prompts
  lazycli config edit               edit the config in $VISUAL or $EDITOR
  lazycli help                      show this help
  lazycli --help                    same as: lazycli help
  lazycli --version                 print version information
  lazycli -- <command> [args...]    run a command that collides with the forms above

Registered commands:
  Arguments select a profile by exact, whitespace-normalized match against
  its registered_commands. If the first argument is create, config, help,
  or --help, escape it with a leading -- (for example: lazycli -- help).

Config:
`

const helpScreenBottom = `  Override: set the LAZYCLI_CONFIG environment variable to a file path.
  Edit:    lazycli config edit
  Create:  lazycli create keybinding

Inside the TUI:
  Press ? for the help overlay (key bindings for the current profile).

Full documentation: README.md
`

// helpLocation renders the Location line's value: the effective Global
// config path — the LAZYCLI_CONFIG value when set (verbatim, relative values
// included) suffixed with its origin, otherwise the per-OS default. When the
// path cannot be resolved the value reads "unavailable (<reason>)" and help
// still succeeds: help never fails.
func helpLocation() string {
	path, err := config.ResolvePath(getenv, userConfigDir)
	if err != nil {
		// ResolvePath wraps the cause as "resolve config path: <reason>";
		// the screen keeps the spec's "unavailable (<reason>)" form with the
		// bare cause, unwrapped once, so the line never reads
		// "unavailable (resolve config path: ...)". If the error carries no
		// wrapped cause, its full text is the reason.
		reason := err
		if cause := errors.Unwrap(err); cause != nil {
			reason = cause
		}
		return "unavailable (" + reason.Error() + ")"
	}
	if value := getenv(config.EnvOverride); strings.TrimSpace(value) != "" {
		return value + " (from " + config.EnvOverride + ")"
	}
	return path
}
