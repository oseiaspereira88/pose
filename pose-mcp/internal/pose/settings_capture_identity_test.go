package pose

import (
	"os"
	"path/filepath"
	"testing"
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
	second, err := os.Lstat(other)
	if err != nil {
		t.Fatal(err)
	}
	store := ledgerOperation(t, Store{Root: root})
	view, _ := governanceReadViewFromFiles(store.fsys())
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
