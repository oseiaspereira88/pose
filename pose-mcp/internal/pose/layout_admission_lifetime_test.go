package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 26, Round9AdmissionLifetime and Round9ReferencedAdmission: a
// refused admission leaves the layout an operation was admitted with, and a
// reference reads the declaration fresh even where the root was admitted.
func TestAdmissionIsHeldPerOperation(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, ".pose", "project.json")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte(`{"layout_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	defer ForgetInstanceLayoutVersion(root)
	if err := CheckInstanceLayoutVersion(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte(`{"layout_version":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckReferencedInstanceLayoutVersion(root); err == nil {
		t.Fatal("Round9ReferencedAdmission: a reference reused the earlier admission instead of reading the declaration")
	}
	if err := CheckInstanceLayoutVersion(root); err == nil {
		t.Fatal("an unsupported declaration was admitted")
	}
	if got := InstanceLayoutVersion(root); got != LayoutVersion1 {
		t.Fatalf("Round9AdmissionLifetime: the admitted operation now reads layout %d", got)
	}
}

// Batch round 28, Resolver11FreshReferenceResult: a warm, unpinned memo of a
// referenced root takes what the reference admitted, so the reads after it
// resolve through the fresh layout and not the cached one.
func TestAReferenceRefreshesAWarmUnpinnedLayout(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, ".pose", "project.json")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte(`{"layout_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	defer ForgetInstanceLayoutVersion(root)
	if got := InstanceLayoutVersion(root); got != LayoutVersion1 {
		t.Fatalf("fixture: layout %d", got)
	}
	if err := os.WriteFile(project, []byte(`{"layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckReferencedInstanceLayoutVersion(root); err != nil {
		t.Fatal(err)
	}
	if got := InstanceLayoutVersion(root); got != LayoutVersion2 {
		t.Fatalf("Resolver11FreshReferenceResult: a read after the reference resolved layout %d", got)
	}
}

// Batch round 30, Pin13: a refresh or a reference that loaded no pin and
// stores after an admission pinned the root keeps the pin, and returns the
// pinned version, so the admitted operation keeps its layout.
func TestALateRefreshKeepsAnAdmissionsPin(t *testing.T) {
	root := t.TempDir()
	if err := CheckInstanceLayoutVersion(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ForgetInstanceLayoutVersion(root) })
	late := layoutVersionMemo{version: 99, exists: true, checked: time.Now()}
	if got := storeUnpinnedLayoutVersion(filepath.Clean(root), late); got != LayoutVersion1 {
		t.Fatalf("the late store returned %d, want the pinned %d", got, LayoutVersion1)
	}
	if got := InstanceLayoutVersion(root); got != LayoutVersion1 {
		t.Fatalf("Pin13: a late refresh replaced the admission's pin: %d", got)
	}
}
