package testgit

import (
	"os"
	"path/filepath"
)

// SkipUnlessModesBind skips a test that makes a file or directory
// inaccessible by its mode where the process ignores modes, as root with
// CAP_DAC_OVERRIDE does in a container. It asks the filesystem and not the
// user id: root without that capability still runs the test.
func SkipUnlessModesBind(t interface {
	Helper()
	TempDir() string
	Fatal(...any)
	Skip(...any)
}) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "unreadable")
	if err := os.WriteFile(path, nil, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		_ = f.Close()
		t.Skip("this process ignores file modes (root in a container); run it as an unprivileged user")
	}
}
