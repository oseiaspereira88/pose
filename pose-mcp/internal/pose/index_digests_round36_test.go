package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 36, operator Digest9: a descriptor that cannot be read is an
// error, not an index with no generation.
func TestAnUnreadableDescriptorIsNotAbsence(t *testing.T) {
	root := t.TempDir()
	if _, err := PublishedIndexDigestsVerified(root); !errors.Is(err, ErrNoIndexGeneration) {
		t.Fatalf("Digest9: no descriptor is not absence: %v", err)
	}
	if err := os.MkdirAll(indexDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexDir(root), indexDescriptorName), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishedIndexDigestsVerified(root); err == nil || errors.Is(err, ErrNoIndexGeneration) {
		t.Fatalf("Digest9: an unreadable descriptor read as absence: %v", err)
	}
}
