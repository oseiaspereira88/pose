//go:build linux || darwin

package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 30, N1101: an in-place rewrite of equal length whose
// modification time is set back changes the transcript's object key, so a
// recorded verdict is not reused for bytes it did not read.
func TestARewrittenTranscriptWithItsOldTimeIsAnotherObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rrn-0123456789abcdef.transcript")
	if err := os.WriteFile(path, []byte("verified"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Lstat(path)
	key, ok := transcriptObjectKey(path, before)
	if !ok {
		t.Skip("no file identity here")
	}
	time.Sleep(20 * time.Millisecond)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteAt([]byte("tampered"), 0)
	f.Close()
	os.Chtimes(path, before.ModTime(), before.ModTime())
	after, _ := os.Lstat(path)
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("fixture: the rewrite did not keep size and time")
	}
	if again, _ := transcriptObjectKey(path, after); again == key {
		t.Fatal("N1101: a rewritten transcript kept the key its verdict is reused under")
	}
}
