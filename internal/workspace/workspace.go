// Package workspace owns the Workspace: the logical working directory used by
// the current Registered command and subsequent Actions, including changes
// made by Move. It never changes the process-global directory.
package workspace

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Directory is the one-method directory adapter the Workspace uses to check
// Move targets. The production adapter is StatDirectory over os.Stat; tests
// can fake it.
type Directory interface {
	Stat(name string) (fs.FileInfo, error)
}

// StatDirectory adapts os.Stat to the Directory adapter.
type StatDirectory struct{}

// Stat returns the os.Stat result for name.
func (StatDirectory) Stat(name string) (fs.FileInfo, error) { return os.Stat(name) }

// Workspace is the logical working directory used by the current Registered
// command and subsequent Actions, including changes made by Move.
type Workspace struct {
	dir       string
	directory Directory
}

// New returns a Workspace rooted at dir, cleaned to an absolute path. A
// relative dir resolves against the process working directory; when that
// cannot be determined the cleaned given path is used.
func New(dir string) *Workspace {
	return NewWithDirectory(dir, StatDirectory{})
}

// NewWithDirectory returns a Workspace rooted at dir, cleaned to an absolute
// path, using the given directory adapter for Move target checks.
func NewWithDirectory(dir string, directory Directory) *Workspace {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	return &Workspace{dir: abs, directory: directory}
}

// Dir returns the current logical directory.
func (w *Workspace) Dir() string { return w.dir }

// Move resolves target against the current logical directory, cleans it to an
// absolute path, checks that it identifies an existing directory, and only
// then updates the Workspace (check-then-set). A missing, invalid, or
// permission-denied target returns a visible error and leaves the previous
// directory unchanged. Move never uses a process-wide os.Chdir.
func (w *Workspace) Move(target string) error {
	resolved := target
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(w.dir, resolved)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return fmt.Errorf("move target %q: %w", target, err)
	}
	info, err := w.directory.Stat(abs)
	if err != nil {
		return fmt.Errorf("move target %q: %w", target, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("move target %q is not a directory", target)
	}
	w.dir = abs
	return nil
}
