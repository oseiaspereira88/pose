package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 15 of pose-instance-layout-docs-and-scaffold, N10: the file an
// exclusive publication stages is one IsPublisherStaging recognizes, so an
// interrupted publication is not taken for a user change.
func TestAnExclusiveStagingFileIsRecognized(t *testing.T) {
	saved := linkFile
	defer func() { linkFile = saved }()
	staged := ""
	linkFile = func(from, to string) error {
		staged = from
		return os.Link(from, to)
	}
	dir := t.TempDir()
	if err := NativeFiles().CreateExclusive(filepath.Join(dir, "project.json"), []byte("{}"), 0o644, false); err != nil {
		t.Fatal(err)
	}
	if staged == "" || !IsPublisherStaging(staged) {
		t.Fatalf("the staged name %q is not recognized as publisher staging", staged)
	}
}
