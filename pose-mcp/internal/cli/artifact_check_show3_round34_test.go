package cli

import (
	"os"
	"path/filepath"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"testing"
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
	for _, set := range publishedChangeSets(t, root) {
		show3 = show3 || set.Spec == "alpha" && set.DiffRendering == currentRendering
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
	before := publishedChangeSets(t, root)
	code, out = runPose(t, root, "index")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("Proof18: the index published past an unverified show/3 digest: %d %.2000s", code, out)
	}
	after := publishedChangeSets(t, root)
	if len(before) != len(after) {
		t.Fatalf("Proof18: the published sets changed: %v -> %v", before, after)
	}
	for i := range before {
		if before[i].ID != after[i].ID || before[i].DiffDigest != after[i].DiffDigest {
			t.Fatalf("Proof18: the published identity changed: %+v -> %+v", before[i], after[i])
		}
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
	for _, set := range publishedChangeSets(t, root) {
		show3 = show3 || set.Spec == "alpha" && set.DiffRendering == currentRendering
	}
	if !show3 {
		t.Skip("the index published no show/3 trailer set for alpha")
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "attributes"), []byte("src/alpha.txt -diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := publishedChangeSets(t, root)
	code, out := runPose(t, root, "index")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be verified") {
		t.Fatalf("Identity19: the index published past a repeated-trailer set it could not verify: %d %.2000s", code, out)
	}
	after := publishedChangeSets(t, root)
	for i := range before {
		if i >= len(after) || before[i].ID != after[i].ID {
			t.Fatalf("Identity19: the published identity changed: %+v -> %+v", before, after)
		}
	}
}
