package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Spec pose-closeout-verdict-reused-by-input-digest: a closure holds while
// every read returns what it returned, and stops holding when any does not.
func TestReadClosureHoldsUntilAReadChanges(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.json")
	dir := filepath.Join(root, "d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	capture := func() ReadClosure {
		items := []ReadClosureItem{
			{Kind: "file", Path: file},
			{Kind: "file", Path: filepath.Join(root, "absent.json")},
			{Kind: "stat", Path: file},
			{Kind: "directory", Path: dir},
			{Kind: "git", Root: root, Args: []string{"status", "--porcelain=v1", "-z", "--untracked-files=all"}, Limit: 1 << 20},
		}
		for i := range items {
			items[i].Digest = NewReadClosureReplayer(root).replay(items[i])
		}
		return ReadClosure{Items: items}
	}
	closure := capture()
	if !NewReadClosureReplayer(root).Holds(closure) {
		t.Fatal("an unchanged closure does not hold")
	}
	for name, change := range map[string]func(){
		"file bytes":  func() { os.WriteFile(file, []byte(`{"a":2}`), 0o644) },
		"absent file": func() { os.WriteFile(filepath.Join(root, "absent.json"), []byte("x"), 0o644) },
		"directory":   func() { os.WriteFile(filepath.Join(dir, "new"), []byte("x"), 0o644) },
		"git status":  func() { os.WriteFile(filepath.Join(root, "untracked"), []byte("x"), 0o644) },
	} {
		closure := capture()
		change()
		if NewReadClosureReplayer(root).Holds(closure) {
			t.Fatalf("%s: a changed read still holds", name)
		}
	}
	if NewReadClosureReplayer(root).Holds(ReadClosure{}) {
		t.Fatal("an empty closure holds")
	}
	if NewReadClosureReplayer(root).Holds(ReadClosure{Items: []ReadClosureItem{{Kind: "unknown-kind", Digest: "unreplayable"}}}) {
		t.Fatal("an item that cannot be repeated holds")
	}
	// Batch review replay-authority: a read outside the authorized roots,
	// or a Git command that is not a read, never holds, whatever it records.
	closure = capture()
	if NewReadClosureReplayer(t.TempDir()).Holds(closure) {
		t.Fatal("a closure outside the authorized roots held")
	}
	for _, args := range [][]string{{"config", "core.pager", "x"}, {"-c", "core.sshCommand=x", "status"}, {"log", "--output=/tmp/x"}} {
		item := ReadClosureItem{Kind: "git", Root: root, Args: args, Limit: 1 << 20, Digest: "x"}
		if NewReadClosureReplayer(root).authorized(item) {
			t.Fatalf("a non-read Git command was authorized: %v", args)
		}
	}
}

func TestReadClosureOutsideAnOperationIsRefused(t *testing.T) {
	if _, ok := ReadClosures(Store{Root: t.TempDir()}).ReadClosure(); ok {
		t.Fatal("a store in no operation gave a closure")
	}
}
