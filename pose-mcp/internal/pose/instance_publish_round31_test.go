package pose

import (
	"errors"
	"os"
	"runtime"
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
		return &os.LinkError{Op: "link", Err: linkUnsupportedForTest()}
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

// linkUnsupportedForTest is the error the platform gives for a file system
// without hard links, one linkUnsupported recognizes on it: Windows has no
// ENOTSUP in that sense (batch round 32, Windows13).
func linkUnsupportedForTest() error {
	if runtime.GOOS == "windows" {
		return syscall.Errno(50) // ERROR_NOT_SUPPORTED
	}
	return syscall.ENOTSUP
}

// Batch round 32, Publish13: a complete record whose sync fails stays
// published and reports a durability failure.
func TestAnExclusivePublicationKeepsItsDurabilityFailure(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	old, oldSync := linkInstanceFile, PublishSyncHook
	t.Cleanup(func() { linkInstanceFile, PublishSyncHook = old, oldSync })
	linkInstanceFile = func(*os.Root, string, string) error {
		return &os.LinkError{Op: "link", Err: linkUnsupportedForTest()}
	}
	PublishSyncHook = func(stage, path string) error {
		if stage == "exclusive" {
			return syscall.EIO
		}
		return nil
	}
	var durability *PublishDurabilityError
	if err := PublishInExpecting(dir, "settings.json", []byte("first\n"), 0o644, PublishExpectation{Mode: ExpectAbsent}); !errors.As(err, &durability) {
		t.Fatalf("Publish13: a failed sync after a complete write: %v", err)
	}
	if raw, _, _, err := ReadRegularIn(dir, "settings.json", 64); err != nil || string(raw) != "first\n" {
		t.Fatalf("Publish13: the complete record is not published: %q %v", raw, err)
	}
}
