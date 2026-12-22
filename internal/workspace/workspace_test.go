package workspace_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Spacelocust/lazycli/internal/workspace"
)

// fakeDirectory is a fake one-method directory adapter that records the paths
// it is asked to stat and returns a canned result.
type fakeDirectory struct {
	info  fs.FileInfo
	err   error
	names []string
}

func (f *fakeDirectory) Stat(name string) (fs.FileInfo, error) {
	f.names = append(f.names, name)
	return f.info, f.err
}

// fakeFileInfo is a minimal fs.FileInfo whose IsDir reports dir.
type fakeFileInfo struct{ dir bool }

func (f fakeFileInfo) Name() string       { return "fake" }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() fs.FileMode  { return 0o644 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.dir }
func (f fakeFileInfo) Sys() any           { return nil }

func TestNewCleansDirectoryToAbsolutePath(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if got := workspace.New(".").Dir(); got != wd {
		t.Errorf("New(.).Dir() = %q, want the absolute invocation directory %q", got, wd)
	}
	unclean := filepath.Join(wd, "sub", "..")
	if got := workspace.New(unclean).Dir(); got != wd {
		t.Errorf("New(%q).Dir() = %q, want the cleaned absolute path %q", unclean, got, wd)
	}
}

func TestWorkspaceMoveResolvesRelativeTargetAgainstCurrentDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	ws := workspace.New(root)
	if err := ws.Move("sub"); err != nil {
		t.Fatalf("Move() error = %v, want success", err)
	}
	if got := ws.Dir(); got != sub {
		t.Errorf("Dir() = %q, want the resolved target %q", got, sub)
	}
}

func TestWorkspaceMoveCleansTargetToAbsolutePath(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	t.Run("relative target with dot dots is cleaned", func(t *testing.T) {
		ws := workspace.New(root)
		if err := ws.Move(filepath.Join("sub", "..", "sub")); err != nil {
			t.Fatalf("Move() error = %v, want success", err)
		}
		if got := ws.Dir(); got != sub {
			t.Errorf("Dir() = %q, want the cleaned absolute path %q", got, sub)
		}
	})

	t.Run("absolute target is accepted and cleaned", func(t *testing.T) {
		ws := workspace.New(root)
		if err := ws.Move(filepath.Join(root, "sub", "..", "sub")); err != nil {
			t.Fatalf("Move() error = %v, want success", err)
		}
		if got := ws.Dir(); got != sub {
			t.Errorf("Dir() = %q, want the cleaned absolute path %q", got, sub)
		}
	})

	t.Run("the adapter receives the resolved cleaned absolute path", func(t *testing.T) {
		fake := &fakeDirectory{info: fakeFileInfo{dir: true}}
		ws := workspace.NewWithDirectory(filepath.Join(string(filepath.Separator), "logical", "root"), fake)
		if err := ws.Move(filepath.Join("a", "..", "b")); err != nil {
			t.Fatalf("Move() error = %v, want success", err)
		}
		want := filepath.Join(string(filepath.Separator), "logical", "root", "b")
		if len(fake.names) != 1 || fake.names[0] != want {
			t.Errorf("Stat() calls = %q, want exactly [%q]", fake.names, want)
		}
		if got := ws.Dir(); got != want {
			t.Errorf("Dir() = %q, want %q", got, want)
		}
	})
}

func TestWorkspaceMoveRequiresExistingDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	for _, test := range []struct {
		name    string
		target  string
		wantErr string
	}{
		{name: "missing directory", target: "missing", wantErr: "missing"},
		{name: "regular file is not a directory", target: "file.txt", wantErr: "not a directory"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ws := workspace.New(root)
			before := ws.Dir()
			err := ws.Move(test.target)
			if err == nil {
				t.Fatal("Move() error = nil, want a visible directory error")
			}
			if got := ws.Dir(); got != before {
				t.Errorf("Dir() = %q after failed Move, want the previous directory %q preserved", got, before)
			}
		})
	}
}

// TestWorkspaceMoveFailurePreservesPreviousDirectory proves check-then-set:
// a failed Move leaves the previous logical directory fully intact, so later
// relative Moves still resolve against it.
func TestWorkspaceMoveFailurePreservesPreviousDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	nested := filepath.Join(sub, "nested")
	for _, dir := range []string{sub, nested} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("Mkdir() error = %v", err)
		}
	}

	ws := workspace.New(root)
	if err := ws.Move("sub"); err != nil {
		t.Fatalf("Move(sub) error = %v, want success", err)
	}
	if err := ws.Move("missing"); err == nil {
		t.Fatal("Move(missing) error = nil, want a visible directory error")
	}
	if got := ws.Dir(); got != sub {
		t.Errorf("Dir() = %q after failed Move, want the previous directory %q preserved", got, sub)
	}
	if err := ws.Move("nested"); err != nil {
		t.Fatalf("Move(nested) after failure error = %v, want resolution against the preserved directory", err)
	}
	if got := ws.Dir(); got != nested {
		t.Errorf("Dir() = %q, want %q", got, nested)
	}
}

func TestWorkspaceMovePermissionDeniedLeavesDirectoryUnchanged(t *testing.T) {
	fake := &fakeDirectory{err: fs.ErrPermission}
	ws := workspace.NewWithDirectory(t.TempDir(), fake)
	before := ws.Dir()

	err := ws.Move("secret")
	if err == nil {
		t.Fatal("Move() error = nil, want a permission-denied error")
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Move() error = %v, want it to wrap fs.ErrPermission", err)
	}
	if got := ws.Dir(); got != before {
		t.Errorf("Dir() = %q after permission-denied Move, want the previous directory %q preserved", got, before)
	}
}

func TestWorkspaceMoveRejectsNonDirectoryFromAdapter(t *testing.T) {
	fake := &fakeDirectory{info: fakeFileInfo{dir: false}}
	ws := workspace.NewWithDirectory(t.TempDir(), fake)
	before := ws.Dir()

	if err := ws.Move("file"); err == nil {
		t.Fatal("Move() error = nil, want a not-a-directory error")
	}
	if got := ws.Dir(); got != before {
		t.Errorf("Dir() = %q after failed Move, want the previous directory %q preserved", got, before)
	}
}

// TestWorkspaceMoveNeverChangesProcessDirectory proves the logical Workspace
// is not the process-global directory.
func TestWorkspaceMoveNeverChangesProcessDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	before, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}

	ws := workspace.New(root)
	if err := ws.Move("sub"); err != nil {
		t.Fatalf("Move() error = %v, want success", err)
	}
	after, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if after != before {
		t.Errorf("process directory changed from %q to %q, want no process-wide chdir", before, after)
	}
}
