package pose

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// Batch round 33, Publish14: a publication that cannot read the identity of
// the file it created writes nothing and says the empty file may remain.
func TestAPublicationWithoutItsIdentityWritesNothing(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	prior := statCreatedFile
	t.Cleanup(func() { statCreatedFile = prior })
	statCreatedFile = func(*os.File) (fs.FileInfo, error) { return nil, errors.New("stat refused") }
	err = publishExclusiveIn(root, "record.json", []byte("{\"complete\":true}\n"), 0o600)
	if err == nil {
		t.Fatal("Publish14: a publication without its identity succeeded")
	}
	var durability *PublishDurabilityError
	if errors.As(err, &durability) {
		t.Fatal("Publish14: the failure was reported as a published record")
	}
	if info, serr := os.Stat(dir + "/record.json"); serr == nil && info.Size() != 0 {
		t.Fatalf("Publish14: %d bytes were written without the file's identity", info.Size())
	}
}
