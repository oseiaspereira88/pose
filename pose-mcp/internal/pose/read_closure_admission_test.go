package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 26, inventory N701: a replayed file's bytes are admitted before
// they are read. The allowance here empties the file when it is consulted:
// a read made before the admission still sees the bytes and replays them.
func TestAReplayedFileIsAdmittedBeforeItIsRead(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record.json")
	if err := os.WriteFile(path, []byte("recorded"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewReadClosureReplayer(root)
	defer r.Close()
	admitted := int64(0)
	r.take = func(n int64) bool {
		admitted += n
		if err := os.Truncate(path, 0); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if r.Holds(ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: path, Digest: readClosureFileDigest([]byte("recorded"), nil)}}}) {
		t.Fatal("N701: the file was read before its bytes were admitted")
	}
	// The byte read past the size, which tells a grown file, is admitted
	// with them (batch round 27, N801).
	if admitted != int64(len("recorded"))+1 {
		t.Fatalf("admitted %d bytes, want the stat size and the byte past it", admitted)
	}
}

// Batch round 27, N801: an allowance that covers the file but not the byte
// read past it admits nothing and reads nothing.
func TestAReplayAtTheExactAllowanceReadsNoUnchargedByte(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record.json")
	if err := os.WriteFile(path, []byte("recorded"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewReadClosureReplayer(root)
	defer r.Close()
	remaining := int64(len("recorded"))
	r.take = func(n int64) bool {
		if n > remaining {
			return false
		}
		remaining -= n
		return true
	}
	if r.Holds(ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: path, Digest: readClosureFileDigest([]byte("recorded"), nil)}}}) {
		t.Fatal("N801: a file was replayed with a byte the allowance did not cover")
	}
}
