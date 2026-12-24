//go:build windows

package config

import "golang.org/x/sys/windows"

// replaceFile atomically replaces target with the staged temp file using
// MoveFileEx with replace-existing and write-through flags; the
// write-through flag covers the durability the POSIX path gets from the
// directory fsync.
func replaceFile(staged, target string) error {
	from, err := windows.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
