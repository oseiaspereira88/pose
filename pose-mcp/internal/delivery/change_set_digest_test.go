package delivery_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-index-streams-each-commit-once: one pass over the trailer log
// gives every spec the digest its own resolution computes, and reads each
// commit's patch once.
func TestAStreamedSinglePassKeepsEverySpecsDigest(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.txt", "one\n")
	repo.commit("first\n\nPOSE-Spec: alpha")
	repo.write("a.txt", "two\n")
	repo.write("b.bin", "\x00\x01binary\n")
	repo.commit("shared\n\nPOSE-Spec: alpha\nPOSE-Spec: beta")
	repo.write("c.txt", "three\n")
	repo.commit("beta only\n\nPOSE-Spec: beta")
	repo.write("d.txt", "four\n")
	repo.commit("repeated\n\nPOSE-Spec: gamma\nPOSE-Spec: gamma")
	repo.write("a.txt", "five\n")
	repo.commit("alpha again\n\nPOSE-Spec: alpha")

	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shim, count := t.TempDir(), filepath.Join(t.TempDir(), "shows")
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = show ] && printf x >> '" + count + "'; done\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	_, order, err := repository(posemodel.NativeFiles(), repo.root).TrailerCommits()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	digests, failed := delivery.TrailerPatchDigests(repository(posemodel.NativeFiles(), repo.root), order, map[string]bool{"alpha": true, "beta": true, "gamma": true})
	shows, _ := os.ReadFile(count)
	// One batched read gives the four distinct attributed commits outside the
	// repeated spec (spec pose-index-batches-trailer-commit-reads).
	if len(failed) != 0 || len(shows) != 1 {
		t.Fatalf("failed=%v; %d patch reads for 4 distinct attributed commits outside the repeated spec", failed, len(shows))
	}
	if _, ok := digests["gamma"]; ok {
		t.Fatal("a spec naming one commit twice was streamed in the single pass")
	}
	for _, spec := range []string{"alpha", "beta"} {
		set, err := resolveGitChangeSet(repo.root, spec, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := "sha256:" + hex.EncodeToString(digests[spec]); got != set.DiffDigest {
			t.Fatalf("%s: single pass %s, its own resolution %s", spec, got, set.DiffDigest)
		}
	}
	if !strings.HasPrefix(string(shows), "x") {
		t.Fatal("no patch was read")
	}
}

// Spec pose-read-view-streamed-object-digests R3: streaming each commit's
// patch into the digest keeps the digest the retained capture computed, the
// SHA-256 of the concatenated `git show` of the commits in order.
func TestAStreamedChangeSetKeepsItsDiffDigest(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.txt", "one\n")
	first := repo.commit("first\n\nPOSE-Spec: alpha")
	repo.write("a.txt", "two\n")
	repo.write("b.bin", "\x00\x01\x02binary\xff\n")
	second := repo.commit("second\n\nPOSE-Spec: alpha")
	set, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.New()
	for _, sha := range []string{first, second} {
		out, err := exec.Command("git", "--no-replace-objects", "-C", repo.root, "show", "--no-ext-diff", "--full-index", "--format=", sha, "--").Output()
		if err != nil {
			t.Fatal(err)
		}
		digest.Write(out)
	}
	if want := "sha256:" + hex.EncodeToString(digest.Sum(nil)); set.DiffDigest != want {
		t.Fatalf("streamed diff digest %s, the retained capture's %s", set.DiffDigest, want)
	}
}

// Review round 2 (N1): a failed streamed patch read keeps the typed unknown
// and its forensic cause in the collection gap.
func TestAFailedStreamedPatchReadKeepsItsCause(t *testing.T) {
	root := laterRemovalFixture(t)
	gamma := artifactGit(t, root, "log", "--format=%H", "-n", "1", "--grep", "^POSE-Spec: gamma$")
	failingGit(t, "show", gamma)
	got, err := collectIn(posemodel.NativeFiles(), root)
	sets, collected := got.ChangeSets, got.Gaps
	if err != nil || !strings.Contains(collected["gamma"], "synthetic-history-failure") {
		t.Fatalf("the failed streamed show lost its cause: %v %v", collected, err)
	}
	for _, set := range sets {
		if set.Spec == "gamma" {
			t.Fatalf("a failed streamed show produced a change set: %+v", set)
		}
	}
	if err := posemodel.StreamGovernanceRawHistoryGitIn(posemodel.NativeFiles(), context.Background(), root, "index.delivery-integrity", 1<<20, io.Discard, "show", "--binary", "--no-ext-diff", "--format=", gamma, "--"); !errors.Is(err, posemodel.ErrGitUnknown) {
		t.Fatalf("a failed streamed read is not typed unknown: %v", err)
	}
}

func TestSpecTrailerAttributionSurvivesUnrelatedCommits(t *testing.T) {
	root, _, tagged := artifactGitFixture(t)
	for i := 0; i < 500; i++ {
		artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "unrelated evidence")
	}
	commits := trailerCommitsOf(t, root, "alpha")
	if len(commits) != 1 || commits[0] != tagged {
		t.Fatalf("unrelated commits changed tagged attribution: %v, want %s", commits, tagged)
	}
}

func TestCollectArtifactGraphInputsGitParity(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	got, err := collectIn(posemodel.NativeFiles(), root)
	specs, claims, changeSets, tracked, policy := got.Specs, got.Claims, got.ChangeSets, got.Tracked, got.Policy
	if err != nil {
		t.Fatalf("collectArtifactGraphInputs err=%v", err)
	}
	if len(changeSets) != 1 || changeSets[0].Spec != "alpha" {
		t.Fatalf("expected live git changeset for alpha, got: %+v", changeSets)
	}
	graph := delivery.BuildIntegrity(posemodel.DeliveryGraphInput(specs, claims, changeSets, tracked, policy, nil, nil, nil))
	for _, finding := range graph.Findings {
		if finding.Spec == "alpha" && finding.Code == "action-mismatch" {
			t.Fatalf("unexpected action-mismatch on live git commit: %+v", finding)
		}
	}
}

func TestNonContiguousCommitDiffResolution(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- created: internal/alpha1.go\n- created: internal/alpha2.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "README.md", "base\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Commit 1 for alpha
	writeArtifactTestFile(t, root, "internal/alpha1.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/alpha1.go")
	artifactGit(t, root, "commit", "-q", "-m", "alpha part 1", "-m", "POSE-Spec: alpha")

	// Interleaved commit for unrelated beta
	writeArtifactTestFile(t, root, "internal/beta.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/beta.go")
	artifactGit(t, root, "commit", "-q", "-m", "unrelated beta work", "-m", "POSE-Spec: beta")

	// Commit 2 for alpha
	writeArtifactTestFile(t, root, "internal/alpha2.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/alpha2.go")
	artifactGit(t, root, "commit", "-q", "-m", "alpha part 2", "-m", "POSE-Spec: alpha")

	set, err := resolveGitChangeSet(root, "alpha", "", "")
	if err != nil {
		t.Fatalf("resolveGitChangeSet err=%v", err)
	}
	if len(set.Commits) != 2 {
		t.Fatalf("expected 2 commits attributed to alpha, got %d", len(set.Commits))
	}
	for _, p := range set.Paths {
		if strings.Contains(p.Path, "beta") {
			t.Fatalf("unrelated commit file leaked into non-contiguous changeset: %+v", set.Paths)
		}
	}
	if len(set.Paths) != 2 {
		t.Fatalf("expected exactly 2 observed paths for alpha, got: %+v", set.Paths)
	}
}
