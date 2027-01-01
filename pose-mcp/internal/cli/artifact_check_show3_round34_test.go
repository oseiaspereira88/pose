package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 34, index-streamed Silent18 and Proof18: where an attribute
// outside the commit makes the guard refuse reuse and neither rendering
// derives the published show/3 digest any more, artifact-check fails and
// says why, rather than keeping the digest unverified behind a warning no
// one reports.
func TestArtifactCheckFailsAShow3SetNoRenderingVerifies(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	matches, _ := filepath.Glob(filepath.Join(posemodel.InstancePath(root, "specs"), "*alpha*"))
	if len(matches) != 1 {
		t.Fatalf("spec not found: %v", matches)
	}
	specPath := matches[0]
	if info, _ := os.Stat(specPath); info != nil && info.IsDir() {
		specPath = filepath.Join(specPath, "spec.md")
	}
	raw, _ := os.ReadFile(specPath)
	body := strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/alpha.txt\n", 1)
	if err := os.WriteFile(specPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("one\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	show3 := false
	for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
		show3 = show3 || set.Spec == "alpha" && set.DiffRendering == patchRenderingVersion
	}
	if !show3 {
		t.Skip("the index published no show/3 trailer set for alpha")
	}
	// The fixture's spec declares placeholder artifacts, so the command's
	// exit is not the control: the verification message is.
	if _, out := runPose(t, root, "artifact-check", "--spec", "alpha"); strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("control: the published set failed before the attribute: %.1500s", out)
	}
	// An attribute outside the commit renders the file as binary now.
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "attributes"), []byte("src/alpha.txt -diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "artifact-check", "--spec", "alpha")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("Silent18: an unverified show/3 digest passed artifact-check: %d %.2000s", code, out)
	}
	// The index, which collects every spec, fails on it too, and the
	// published identity is left as it was (Proof18).
	before := publishedChangeSetsUnconditionalIn(nil, root)
	code, out = runPose(t, root, "index")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("Proof18: the index published past an unverified show/3 digest: %d %.2000s", code, out)
	}
	after := publishedChangeSetsUnconditionalIn(nil, root)
	if len(before) != len(after) {
		t.Fatalf("Proof18: the published sets changed: %v -> %v", before, after)
	}
	for i := range before {
		if before[i].ID != after[i].ID || before[i].DiffDigest != after[i].DiffDigest {
			t.Fatalf("Proof18: the published identity changed: %+v -> %+v", before[i], after[i])
		}
	}
}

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
	order := []posemodel.SpecTrailerLogEntry{{SHA: shas[0], Specs: []string{"s", "u"}}, {SHA: shas[1], Specs: []string{"s", "u"}}}
	streamed := map[string]int{}
	sharedRenderingStreamed = func(sha string) { streamed[sha]++ }
	defer func() { sharedRenderingStreamed = nil }()
	stale := make([]byte, 32)
	record := recordedPatch{digest: stale, rendering: patchRenderingCompressed}
	pending := map[string]recordedPatch{"s": record, "u": record}
	fresh := map[string][]byte{"s": stale[:31], "u": stale[:31]}
	kept, unverified, mismatched := settlePendingSets(nil, root, order, pending, fresh)
	if len(kept) != 0 || len(unverified) != 0 || len(mismatched) != 2 {
		t.Fatalf("both sets should miss: %v %v", kept, mismatched)
	}
	for _, sha := range shas {
		// Once per rendering tried: pinned show/3, and show/3 before the pin.
		if streamed[sha] != 2 {
			t.Fatalf("Repeat18: commit %s was streamed %d times for two renderings", sha, streamed[sha])
		}
	}
	want, err := trailerPatchDigestWith(nil, root, order, "s", patchShowArgsBeforeThePin)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := trailerPatchDigestsSharedWith(nil, root, order, map[string]bool{"s": true, "u": true}, patchShowArgsBeforeThePin)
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
	order := []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s", "s", "u"}}}
	want, err := trailerPatchDigestWith(nil, root, order, "s", patchShowArgsBeforeThePin)
	if err != nil {
		t.Fatal(err)
	}
	got, failed := trailerPatchDigestsSharedWith(nil, root, order, map[string]bool{"s": true, "u": true}, patchShowArgsBeforeThePin)
	if len(failed) != 0 || string(got["s"]) != string(want) {
		t.Fatalf("Order19: the repeated set's digest differs from its own rendering: %v", failed)
	}
	wantU, _ := trailerPatchDigestWith(nil, root, order, "u", patchShowArgsBeforeThePin)
	if string(got["u"]) != string(wantU) {
		t.Fatal("Order19: the single set's digest changed")
	}
}

// Batch round 35, index-streamed Identity19: a commit that repeats a set's
// trailer leaves the set to the per-spec path, and its show/3 origin is
// still settled there: an attribute outside the commit fails the index
// instead of deriving a new identity.
func TestARepeatedTrailerSetIsStillVerified(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	matches, _ := filepath.Glob(filepath.Join(posemodel.InstancePath(root, "specs"), "*alpha*"))
	if len(matches) != 1 {
		t.Fatalf("spec not found: %v", matches)
	}
	specPath := matches[0]
	if info, _ := os.Stat(specPath); info != nil && info.IsDir() {
		specPath = filepath.Join(specPath, "spec.md")
	}
	raw, _ := os.ReadFile(specPath)
	os.WriteFile(specPath, []byte(strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/alpha.txt\n", 1)), 0o644)
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("one\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha\nPOSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	show3 := false
	for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
		show3 = show3 || set.Spec == "alpha" && set.DiffRendering == patchRenderingVersion
	}
	if !show3 {
		t.Skip("the index published no show/3 trailer set for alpha")
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "attributes"), []byte("src/alpha.txt -diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := publishedChangeSetsUnconditionalIn(nil, root)
	code, out := runPose(t, root, "index")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("Identity19: the index published past a repeated-trailer set it could not verify: %d %.2000s", code, out)
	}
	after := publishedChangeSetsUnconditionalIn(nil, root)
	for i := range before {
		if i >= len(after) || before[i].ID != after[i].ID {
			t.Fatalf("Identity19: the published identity changed: %+v -> %+v", before, after)
		}
	}
}
