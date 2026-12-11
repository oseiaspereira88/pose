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
	if admitted != int64(len("recorded")) {
		t.Fatalf("admitted %d bytes, want the stat size", admitted)
	}
}
