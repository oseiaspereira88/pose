package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 14 of pose-patch-rendering-full-index, N2 and N3: artifact-check
// reports the published trailer set's identity, and the material digest it
// reports is the one read now from HEAD, not the one published before a later
// untagged edit to an attributed path.
func TestArtifactCheckKeepsThePublishedIdentityAndTheCurrentMaterial(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	spec := filepath.Join(posemodel.InstancePath(root, "specs"), "")
	matches, _ := filepath.Glob(filepath.Join(spec, "*alpha*"))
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
	// The index is committed without a trailer, so the published set lists
	// the same commits as the one read now.
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	published := map[string]posemodel.ChangeSet{}
	for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
		if set.Spec == "alpha" {
			published[set.ID] = set
		}
	}
	// An untagged edit to the attributed path changes the material, not the
	// trailer list.
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("two\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "untagged edit")
	code, out := runPose(t, root, "artifact-check", "--spec", "alpha", "--json")
	var doc struct {
		ChangeSets []posemodel.ChangeSet `json:"change_sets"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.ChangeSets) == 0 {
		t.Fatalf("artifact-check --json: %d %v %.2000s", code, err, out)
	}
	reported := doc.ChangeSets[0]
	if len(published) == 0 {
		t.Skip("the index published no trailer set for alpha")
	}
	prior, ok := published[reported.ID]
	if !ok {
		t.Fatalf("N2: artifact-check reported %s, not the published identity: %v", reported.ID, published)
	}
	if prior.MaterialDigest != "" && reported.MaterialDigest == prior.MaterialDigest {
		t.Fatalf("N3: the material digest is the published one, not HEAD's: %s", reported.MaterialDigest)
	}
	// Batch round 15, N6: a publication that cannot be read stops
	// artifact-check, as it stops index.
	descriptor := posemodel.InstancePath(root, "indexes/generation.json")
	raw, err := os.ReadFile(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(descriptor, raw[:len(raw)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runPose(t, root, "artifact-check", "--spec", "alpha", "--json"); code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "cannot be read") {
		t.Fatalf("N6: artifact-check read past an unreadable publication: %d %.1500s", code, out)
	}
}

// Batch round 23, R7Parity and R7Tuple: artifact-check takes the published
// identity as the index does, with the digest it was made of.
func TestArtifactCheckAdoptsThePublishedIdentityAsTheIndexDoes(t *testing.T) {
	commits := []string{"a1", "b2"}
	legacy := posemodel.ChangeSet{ID: "cs-legacy", Spec: "alpha", Selector: "trailer", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: "sha256:" + strings.Repeat("1", 64)}
	current := legacy
	current.ID, current.DiffRendering, current.DiffDigest = "cs-current", patchRenderingVersion, "sha256:"+strings.Repeat("3", 64)
	pair := []posemodel.ChangeSet{legacy, current}
	deriveChangeSetIDs(pair)
	legacy, current = pair[0], pair[1]
	fresh := func() posemodel.ChangeSet {
		return posemodel.ChangeSet{ID: "cs-fresh", Spec: "alpha", Selector: "trailer", Commits: commits, DiffRendering: patchRenderingVersion, DiffDigest: "sha256:" + strings.Repeat("f", 64)}
	}
	// The guard refuses reuse: a show/2 set keeps its identity and digest.
	set := fresh()
	if !adoptPublishedIdentity(&set, []posemodel.ChangeSet{legacy}, "alpha", false) || set.ID != legacy.ID || set.DiffDigest != legacy.DiffDigest || set.DiffRendering != patchRenderingLegacy {
		t.Fatalf("R7Parity/R7Tuple: a show/2 set under a refusing guard: %+v", set)
	}
	// The guard refuses reuse: a show/3 set is read fresh, as the index reads it.
	set = fresh()
	if adoptPublishedIdentity(&set, []posemodel.ChangeSet{current}, "alpha", false) || set.ID != "cs-fresh" {
		t.Fatalf("R7Parity: a show/3 set was adopted under a refusing guard: %+v", set)
	}
	// Reuse is safe: the show/3 identity comes with its recorded digest.
	set = fresh()
	if !adoptPublishedIdentity(&set, []posemodel.ChangeSet{current}, "alpha", true) || set.ID != current.ID || set.DiffDigest != current.DiffDigest {
		t.Fatalf("R7Tuple: the identity came without its digest: %+v", set)
	}
}

// Batch round 24 of pose-patch-rendering-full-index, N2: an unchanged
// published set whose patch can no longer be read keeps its published
// identity in artifact-check, as it does in the index, instead of being
// skipped silently.
func TestArtifactCheckKeepsThePublishedDigestOfAnUnreadablePatch(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	spec := filepath.Join(posemodel.InstancePath(root, "specs"), "")
	matches, _ := filepath.Glob(filepath.Join(spec, "*alpha*"))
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
	// The index is committed without a trailer, so the published set lists
	// the same commits as the one read now.
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	published := map[string]posemodel.ChangeSet{}
	for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
		if set.Spec == "alpha" {
			published[set.ID] = set
		}
	}
	if len(published) == 0 {
		t.Skip("the index published no trailer set for alpha")
	}
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("two\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "untagged edit")
	// The first content's blob goes: the commit's patch cannot be rendered,
	// its trees and the path list still can.
	blob, err := gitOutputBounded(root, 4096, "rev-parse", "HEAD~2:src/alpha.txt")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(blob))
	if err := os.Remove(filepath.Join(root, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Skipf("the blob is not loose: %v", err)
	}
	code, out := runPose(t, root, "artifact-check", "--spec", "alpha", "--json")
	var doc struct {
		ChangeSets []posemodel.ChangeSet `json:"change_sets"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.ChangeSets) == 0 {
		t.Fatalf("N2: artifact-check skipped the published set of an unreadable patch: %d %v %.1500s", code, err, out)
	}
	prior, ok := published[doc.ChangeSets[0].ID]
	if !ok || doc.ChangeSets[0].DiffDigest != prior.DiffDigest {
		t.Fatalf("N2: artifact-check reported %+v, not the published set %v", doc.ChangeSets[0], published)
	}
}
