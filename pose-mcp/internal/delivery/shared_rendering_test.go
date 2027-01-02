package delivery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 34, index-streamed Repeat18: two sets that share their
// commits and both miss under the pinned rendering are tried at the
// repository's own compression in one pass: each commit is streamed once,
// and each set's digest is the one its own rendering gives.
func TestTheUnpinnedRetryStreamsASharedCommitOnce(t *testing.T) {
	root := t.TempDir()
	groupGit(t, root, "init", "-q")
	withCommitIdentity(t, root)
	var shas []string
	for _, name := range []string{"a.txt", "b.txt"} {
		os.WriteFile(filepath.Join(root, name), []byte(name+"\n"), 0o644)
		groupGit(t, root, "add", name)
		groupGit(t, root, "commit", "-q", "-m", name, "-m", "POSE-Spec: s", "-m", "POSE-Spec: u")
		shas = append(shas, strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD")))
	}
	order := []SpecTrailerLogEntry{{SHA: shas[0], Specs: []string{"s", "u"}}, {SHA: shas[1], Specs: []string{"s", "u"}}}
	streamed := map[string]int{}
	sharedRenderingStreamed = func(sha string) { streamed[sha]++ }
	defer func() { sharedRenderingStreamed = nil }()
	stale := make([]byte, 32)
	record := recordedPatch{digest: stale, rendering: patchRenderingCompressed}
	pending := map[string]recordedPatch{"s": record, "u": record}
	fresh := map[string][]byte{"s": stale[:31], "u": stale[:31]}
	kept, unverified, mismatched := at(root).settlePendingSets(order, pending, fresh)
	if len(kept) != 0 || len(unverified) != 0 || len(mismatched) != 2 {
		t.Fatalf("both sets should miss: %v %v", kept, mismatched)
	}
	for _, sha := range shas {
		// Once per rendering tried: pinned show/3, and show/3 before the pin.
		if streamed[sha] != 2 {
			t.Fatalf("Repeat18: commit %s was streamed %d times for two renderings", sha, streamed[sha])
		}
	}
	want, err := at(root).trailerPatchDigestWith(order, "s", patchShowArgsBeforeThePin)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := at(root).trailerPatchDigestsSharedWith(order, map[string]bool{"s": true, "u": true}, patchShowArgsBeforeThePin)
	if string(got["s"]) != string(want) || string(got["u"]) != string(want) {
		t.Fatal("Repeat18: the shared pass renders a set otherwise than on its own")
	}
}

// Batch round 35, index-streamed Order19: a commit whose message repeats a
// set's trailer is hashed whole once per repetition, ABAB, as the set's own
// rendering does; a shared stream would interleave its chunks, AABB.
func TestTheSharedPassReplaysARepeatedTrailerWhole(t *testing.T) {
	root := t.TempDir()
	groupGit(t, root, "init", "-q")
	withCommitIdentity(t, root)
	big := strings.Repeat("a line long enough to span several stream chunks\n", 8000)
	os.WriteFile(filepath.Join(root, "big.txt"), []byte(big), 0o644)
	groupGit(t, root, "add", "big.txt")
	groupGit(t, root, "commit", "-q", "-m", "big", "-m", "POSE-Spec: s\nPOSE-Spec: s\nPOSE-Spec: u")
	sha := strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD"))
	order := []SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s", "s", "u"}}}
	want, err := at(root).trailerPatchDigestWith(order, "s", patchShowArgsBeforeThePin)
	if err != nil {
		t.Fatal(err)
	}
	got, failed := at(root).trailerPatchDigestsSharedWith(order, map[string]bool{"s": true, "u": true}, patchShowArgsBeforeThePin)
	if len(failed) != 0 || string(got["s"]) != string(want) {
		t.Fatalf("Order19: the repeated set's digest differs from its own rendering: %v", failed)
	}
	wantU, _ := at(root).trailerPatchDigestWith(order, "u", patchShowArgsBeforeThePin)
	if string(got["u"]) != string(wantU) {
		t.Fatal("Order19: the single set's digest changed")
	}
}
