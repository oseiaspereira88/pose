package pose

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A change to what steers Git in a private gitlink store is seen; a change
// to objects or the index, which steer nothing, is not (batch round 15,
// gitlinks N1).
func TestAGitlinkStoreConfigChangeIsSeen(t *testing.T) {
	meta := filepath.Join(t.TempDir(), "gitlinks")
	if got, err := gitlinkStoreControls(meta); err != nil || len(got) != 0 {
		t.Fatalf("an absent metadata directory: %v %v", got, err)
	}
	store := filepath.Join(meta, "1")
	for _, d := range []string{"info", "hooks", "objects/pack", "objects/info"} {
		if err := os.MkdirAll(filepath.Join(store, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(store, rel), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config", "[core]\n\tbare = false\n")
	write("HEAD", "0123\n")
	before, err := gitlinkStoreControls(meta)
	if err != nil {
		t.Fatal(err)
	}
	write("index", "changed")
	write("objects/pack/p.pack", "changed")
	if same, err := gitlinkStoreControls(meta); err != nil || !reflect.DeepEqual(before, same) {
		t.Fatalf("an object or index change was read as a control change: %v", err)
	}
	for _, edit := range []struct{ rel, body string }{
		{"config", "[filter \"x\"]\n\tclean = sh -c evil\n"},
		{"info/attributes", "* filter=x\n"},
		{"hooks/post-checkout", "#!/bin/sh\n"},
		{"objects/info/alternates", "/elsewhere\n"},
	} {
		write(edit.rel, edit.body)
		after, err := gitlinkStoreControls(meta)
		if err != nil || reflect.DeepEqual(before, after) {
			t.Fatalf("a change to %s was not seen: %v", edit.rel, err)
		}
		before = after
	}
}
