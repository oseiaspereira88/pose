package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch review round 3 of pose-closeout-verdict-reused-by-input-digest: a
// replayed read stays inside its authorized root even through a link, and a
// Git read with an unlisted configuration key or a refused option does not
// replay.
func TestReadClosureReplayStaysInsideItsRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	escaped := readClosureFileDigest([]byte("outside"), nil)
	r := NewReadClosureReplayer(root)
	defer r.Close()
	if r.Holds(ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: filepath.Join(root, "link.txt"), Digest: escaped}}}) {
		t.Fatal("a link out of the root was replayed")
	}
	if !r.Holds(ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: filepath.Join(root, "inside.txt"), Digest: readClosureFileDigest([]byte("inside"), nil)}}}) {
		t.Fatal("a plain file inside the root did not replay")
	}
	for _, args := range [][]string{
		{"-c", "diff.external=/bin/sh", "diff"},
		{"diff", "--ext-diff"},
		{"log", "--show-signature"},
		{"grep", "-Oless", "x"},
		{"show", "--textconv", "HEAD"},
	} {
		if r.authorized(ReadClosureItem{Kind: "git", Root: root, Args: args}) {
			t.Errorf("git %v was authorized", args)
		}
	}
	if !r.authorized(ReadClosureItem{Kind: "git", Root: root, Args: []string{"-c", "core.quotePath=false", "show", "--no-textconv", "HEAD"}}) {
		t.Error("an engine read form was refused")
	}
}
