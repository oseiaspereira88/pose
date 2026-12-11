package pose

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 27, io N1: the read view's native opener maps a logical
// layout-1 name to its layout-2 location, as nativeFiles.Open does.
func TestTheNonBlockingOpenerFollowsTheLayout(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "governance", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "governance", "policy", "review.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ForgetInstanceLayoutVersion(root)
	defer ForgetInstanceLayoutVersion(root)
	f, err := openGovernanceInput(nativeFiles{}, filepath.Join(root, ".pose", "policy", "review.json"))
	if err != nil {
		t.Fatalf("io N1: a logical layout-1 name was not opened at its layout-2 location: %v", err)
	}
	defer f.Close()
	if raw, err := io.ReadAll(f); err != nil || string(raw) != "{}" {
		t.Fatalf("io N1: %q %v", raw, err)
	}
}
