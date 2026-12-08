package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// countingFiles counts every read; any method it does not override panics,
// which a read under the override would also be.
type countingFiles struct {
	posemodel.Files
	reads int
}

func (c *countingFiles) ReadFile(string) ([]byte, error)  { c.reads++; return nil, fs.ErrNotExist }
func (c *countingFiles) Open(string) (fs.File, error)     { c.reads++; return nil, fs.ErrNotExist }
func (c *countingFiles) Stat(string) (fs.FileInfo, error) { c.reads++; return nil, fs.ErrNotExist }
func (c *countingFiles) Lstat(string) (fs.FileInfo, error) {
	c.reads++
	return nil, fs.ErrNotExist
}

// A valid POSE_CHECK_WORKERS sizes the check without reading the project
// setting (batch round 15, machine-use WorkerOverrideReadsSetting).
func TestAWorkerOverrideDoesNotReadTheSetting(t *testing.T) {
	root := t.TempDir()
	// A settings path that cannot be read as a file: reading it would fail.
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy", "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSE_CHECK_WORKERS", "3")
	files := &countingFiles{}
	if n, source := checkWorkerChoice(files, root); n != 3 || source != "POSE_CHECK_WORKERS" {
		t.Fatalf("override = %d %s", n, source)
	}
	if files.reads != 0 {
		t.Fatalf("the setting was read %d time(s) under a valid override", files.reads)
	}
}
