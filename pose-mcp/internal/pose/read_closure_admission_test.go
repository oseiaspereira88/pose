package pose

import (
	"errors"
	"fmt"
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
	// Only the stat size is admitted: a grown file is told by the
	// descriptor's size after the read, not by a byte read past it (batch
	// round 27 N801, round 28 N903).
	if admitted != int64(len("recorded")) {
		t.Fatalf("admitted %d bytes, want the stat size", admitted)
	}
}

// Batch round 27 N801 and round 28 N903: an unchanged file replays at the
// exact allowance, charged only the bytes it returned, and one byte less
// admits nothing; the answer says the allowance stopped it, not a change
// (N904).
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
	closure := ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: path, Digest: readClosureFileDigest([]byte("recorded"), nil)}}}
	if err := r.Verify(closure); err != nil || remaining != 0 {
		t.Fatalf("N903: an unchanged file at the exact allowance: %v, %d left", err, remaining)
	}
	short := NewReadClosureReplayer(root)
	defer short.Close()
	left := int64(len("recorded")) - 1
	short.take = func(n int64) bool {
		if n > left {
			return false
		}
		left -= n
		return true
	}
	if err := short.Verify(closure); !errors.Is(err, ErrReadClosureAllowanceSpent) {
		t.Fatalf("N904: an allowance one byte short: %v", err)
	}
	// A grown file is still told.
	if err := os.WriteFile(path, []byte("recorded and grown"), 0o644); err != nil {
		t.Fatal(err)
	}
	grown := NewReadClosureReplayer(root)
	defer grown.Close()
	if err := grown.Verify(closure); !errors.Is(err, ErrReadClosureChanged) {
		t.Fatalf("a grown file: %v", err)
	}
}

// Batch round 28, N910: a directory replay with nothing left stops at its
// first batch of entries instead of enumerating the directory.
func TestADirectoryReplayStopsWhenTheAllowanceIsSpent(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < readClosureReplayDirBatch*3; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f%05d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := NewReadClosureReplayer(root)
	defer r.Close()
	asked := 0
	r.take = func(n int64) bool { asked++; return false }
	if got := r.replay(ReadClosureItem{Kind: "directory", Path: root}); got != readClosureBudgetSpent || asked != 1 {
		t.Fatalf("N910: the replay went on after a refused charge: %q after %d charges", got, asked)
	}
}

// Batch round 28, N908: the confirmation repeats every read, and a stable
// object the first replay charged is not charged twice; a changed one is.
func TestAConfirmationDoesNotChargeAStableObjectTwice(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record.json")
	if err := os.WriteFile(path, []byte("recorded"), 0o644); err != nil {
		t.Fatal(err)
	}
	spent := int64(0)
	take := func(n int64) bool { spent += n; return true }
	closure := ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: path, Digest: readClosureFileDigest([]byte("recorded"), nil)}, {Kind: "directory", Path: root}}}
	first := NewReadClosureReplayer(root)
	defer first.Close()
	first.take = take
	closure.Items[1].Digest = first.replay(closure.Items[1])
	spent = 0
	first2 := NewReadClosureReplayer(root)
	defer first2.Close()
	first2.take = take
	if err := first2.Verify(closure); err != nil {
		t.Fatalf("control: %v", err)
	}
	once := spent
	confirm := NewReadClosureReplayer(root).ConfirmationOf(first2)
	defer confirm.Close()
	confirm.take = take
	if err := confirm.Verify(closure); err != nil || spent != once {
		t.Fatalf("N908: the confirmation charged %d bytes again (%v)", spent-once, err)
	}
	if err := os.WriteFile(path, []byte("changed!"), 0o644); err != nil {
		t.Fatal(err)
	}
	again := NewReadClosureReplayer(root).ConfirmationOf(first2)
	defer again.Close()
	again.take = take
	if err := again.Verify(closure); !errors.Is(err, ErrReadClosureChanged) || spent == once {
		t.Fatalf("a changed object was not read and charged: %v, %d", err, spent-once)
	}
}
