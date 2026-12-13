package pose

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// Batch round 31, Bound12Links: where the file system has no hard links, a
// first publication still creates the file, exclusively, and a second one
// is a conflict, never a replacement.
func TestAFirstPublicationWorksWithoutHardLinks(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	old := linkInstanceFile
	t.Cleanup(func() { linkInstanceFile = old })
	linkInstanceFile = func(*os.Root, string, string) error {
		return &os.LinkError{Op: "link", Err: syscall.ENOTSUP}
	}
	if err := PublishInExpecting(dir, "settings.json", []byte("first\n"), 0o644, PublishExpectation{Mode: ExpectAbsent}); err != nil {
		t.Fatalf("Bound12Links: the first publication failed without links: %v", err)
	}
	if raw, _, _, err := ReadRegularIn(dir, "settings.json", 64); err != nil || string(raw) != "first\n" {
		t.Fatalf("Bound12Links: the published bytes are %q %v", raw, err)
	}
	var conflict *PublishConflictError
	if err := PublishInExpecting(dir, "settings.json", []byte("second\n"), 0o644, PublishExpectation{Mode: ExpectAbsent}); !errors.As(err, &conflict) {
		t.Fatalf("Bound12Links: a second first publication was not a conflict: %v", err)
	}
	if raw, _, _, _ := ReadRegularIn(dir, "settings.json", 64); string(raw) != "first\n" {
		t.Fatalf("Bound12Links: the file was replaced: %q", raw)
	}
}

// Batch round 31, Bound12Read: a destination the device fails to read is
// that failure, not a digest conflict a writer retries.
func TestAnUnreadableDestinationIsNotAConflict(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := PublishIn(dir, "settings.json", []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := readPublishedForCompare
	t.Cleanup(func() { readPublishedForCompare = old })
	readPublishedForCompare = func(*os.Root, string, int64) ([]byte, os.FileInfo, bool, error) {
		return nil, nil, true, &os.PathError{Op: "read", Path: "settings.json", Err: syscall.EIO}
	}
	err = PublishInExpecting(dir, "settings.json", []byte("second\n"), 0o644, PublishExpectation{Mode: ExpectDigest, Digest: digestHex([]byte("first\n"))})
	var conflict *PublishConflictError
	if errors.As(err, &conflict) || !errors.Is(err, syscall.EIO) {
		t.Fatalf("Bound12Read: an I/O failure was reported as %v", err)
	}
}
