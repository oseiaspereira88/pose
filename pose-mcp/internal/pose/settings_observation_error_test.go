package pose

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// failingCapture is a confined governance view whose observation of the
// settings file fails for a reason other than absence.
type failingCapture struct {
	Files
	settings string
}

func (f failingCapture) UnderlyingFiles() Files { return NativeFiles() }

func (f failingCapture) CaptureConfined(string, []byte, fs.FileInfo) error { return nil }

func (f failingCapture) Lstat(name string) (fs.FileInfo, error) {
	if name == f.settings {
		return nil, fs.ErrPermission
	}
	return f.Files.Lstat(name)
}

// Batch round 26, Round7-settings-error: an observation that fails for a
// reason other than absence is an error, never default settings.
func TestASettingsObservationErrorIsNotAbsence(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := failingCapture{Files: NativeFiles(), settings: SettingsPath(root)}
	_, err := SettingsReader(Store{Root: root, FS: files}).Load()
	if err == nil || !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), settingapi.SettingsPolicyFile) {
		t.Fatalf("Round7-settings-error: a failed observation read as absence: %v", err)
	}
}
