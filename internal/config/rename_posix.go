//go:build !windows

package config

import (
	"os"
	"path/filepath"
)

// replaceFile atomically replaces target with the staged temp file via
// rename(2), then fsyncs the containing directory so the rename survives a
// crash. The directory fsync is best-effort: the rename has already
// succeeded, and the mutation error contract requires every reported failure
// to leave the original byte-identical.
func replaceFile(staged, target string) error {
	if err := os.Rename(staged, target); err != nil {
		return err
	}
	syncDir(filepath.Dir(target))
	return nil
}

// syncDir fsyncs dir, ignoring errors: durability is best-effort once the
// atomic rename has succeeded.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer func() { _ = d.Close() }()
	_ = d.Sync()
}
