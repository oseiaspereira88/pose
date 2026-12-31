package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 26, Round7-settings-capture: a confined read whose bytes equal
// an earlier capture is accepted only when it is of the same object.
func TestAConfinedCaptureOfAnotherObjectIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := SettingsPath(root)
	raw := []byte(`{"schema_version":1}`)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other.json")
	if err := os.WriteFile(other, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	// Without a native file identity (non-Unix) the witness is the size,
	// time and mode (D1): the other object is made to differ in time, the
	// guarantee that platform gives (batch round 27 of
	// pose-instance-io-is-bound-to-the-checked-object, N3).
	if _, native := inventoryFileID(first); !native {
		later := first.ModTime().Add(2 * time.Second)
		if err := os.Chtimes(other, later, later); err != nil {
			t.Fatal(err)
		}
	}
	second, err := os.Lstat(other)
	if err != nil {
		t.Fatal(err)
	}
	store := ledgerOperation(t, ProjectRead{Root: root})
	view, _ := governanceReadViewFromFiles(FilesOrNative(store.FS))
	if err := view.captureConfined(path, "settings", raw, first); err != nil {
		t.Fatal(err)
	}
	if err := view.captureConfined(path, "settings", raw, first); err != nil {
		t.Fatalf("the same object was refused: %v", err)
	}
	if err := view.captureConfined(path, "settings", raw, second); err == nil {
		t.Fatal("Round7-settings-capture: equal bytes of another object were accepted")
	}
}
