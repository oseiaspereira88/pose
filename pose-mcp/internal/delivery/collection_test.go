package delivery_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func TestGovernanceOperationPerformanceCapturesTrailersOnce(t *testing.T) {
	// The engine's one Git version probe per process happens before the
	// launches are counted (spec pose-review-dispatch-materializes-sealed-gitlinks).
	posemodel.GitHonorsNoLazyFetch()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{1, 3, 6} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			root := t.TempDir()
			artifactGit(t, root, "init", "-q")
			artifactGit(t, root, "config", "user.name", "Fixture")
			artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
			artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
			message := "one commit, several owners\n"
			for i := 0; i < count; i++ {
				slug := fmt.Sprintf("sample-%d", i)
				writeArtifactTestFile(t, root, ".pose/specs/"+slug+".md", fmt.Sprintf("---\nslug: %s\nstatus: draft\n---\n\n# Spec\n\n## 3. Technical Plan\n\n### Artifacts\n- none: analysis\n", slug))
				message += "\nPOSE-Spec: " + slug
			}
			artifactGit(t, root, "add", ".pose")
			artifactGit(t, root, "commit", "-q", "-m", message)
			bin, events := t.TempDir(), filepath.Join(t.TempDir(), "git-events")
			// A tiny real-Git wrapper records only trailer-log launches. These
			// synthetic paths/arguments contain no newlines; no timing is inferred.
			wrapper := "#!/bin/sh\nprintf 'call\\n' >> " + shellQuote(events) + "\nfor arg do\n  if [ \"$arg\" = '--grep=POSE-Spec:' ]; then printf 'log\\n' >> " + shellQuote(events) + "; fi\ndone\noutput=$(mktemp " + shellQuote(filepath.Join(bin, "git-output-XXXXXX")) + ") || exit 99\n" + shellQuote(realGit) + " \"$@\" > \"$output\"\nstatus=$?\nprintf 'bytes %s\\n' \"$(wc -c < \"$output\")\" >> " + shellQuote(events) + "\ncat \"$output\"\nrm -f \"$output\"\nexit \"$status\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			got, err := collectIn(posemodel.NativeFiles(), root)
			specs, sets, gaps := got.Specs, got.ChangeSets, got.Gaps
			if err != nil || len(gaps) != 0 || len(specs) != count || len(sets) != count {
				t.Fatalf("lost collector inputs: specs=%d sets=%d gaps=%v err=%v", len(specs), len(sets), gaps, err)
			}
			raw, err := os.ReadFile(events)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Count(raw, []byte("log\n")); got != 1 {
				t.Fatalf("full trailer log read %d times for %d specs, want one bounded capture", got, count)
			}
			calls := bytes.Count(raw, []byte("call\n"))
			// Each change set reads its head tree once for the material digest and the root
			// checks once whether the checkout is shallow (one more
			// launch per spec); the full trailer log is still captured exactly once.
			// The one commit every spec shares is read for its patch once, not
			// once per spec (spec pose-index-streams-each-commit-once): N-1
			// fewer launches than before.
			// The trailer commits' patches and name-status lists are read in
			// batches (spec pose-index-batches-trailer-commit-reads).
			// A trailer change set no longer lists its range with rev-list, whose
			// output it discarded: one launch fewer per spec (spec
			// pose-delivery-contracts-wait-localized).
			// With no published index, one launch per operation asks whether
			// HEAD tracks a descriptor the worktree lost (batch round 15 of
			// pose-patch-rendering-full-index, N2); it does not grow per spec.
			// The patch-reuse guard is read once per operation wherever a
			// trailer set is published, so a fresh digest read under an
			// unsafe rendering is published without one (batch round 30,
			// Origin14): ten launches, not growing per spec.
			wantCalls := map[int]int{1: 23, 3: 31, 6: 43}[count]
			if calls != wantCalls {
				t.Fatalf("Git subprocesses=%d want%d", calls, wantCalls)
			}
			generatedBytes := 0
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "bytes ") {
					var size int
					if _, err := fmt.Sscanf(line, "bytes %d", &size); err != nil {
						t.Fatal(err)
					}
					generatedBytes += size
				}
			}
			t.Logf("producer=artifact-collector specs=%d full_trailer_logs=1 git_subprocesses=%d git_generated_stdout_bytes=%d", count, calls, generatedBytes)
		})
	}
}

func TestGovernanceOperationPerformanceCapturedChangeSetParity(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.name", "Fixture")
	artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
	artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
	writeArtifactTestFile(t, root, "original.txt", "first\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "initial\n\nPOSE-Spec: sample")
	artifactGit(t, root, "mv", "original.txt", "renamed.txt")
	artifactGit(t, root, "commit", "-q", "-m", "rename\n\nPOSE-Spec: sample")
	captured := trailerCommitsOf(t, root, "sample")
	before, err := resolveGitChangeSet(root, "sample", "", "")
	if err != nil {
		t.Fatal(err)
	}
	after, err := delivery.ResolveChangeSetFrom(repository(nil, root), "sample", "", "", captured, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("changed attribution:\n%+v\n%+v", before, after)
	}
	after.Commits[0] = "mutated"
	if captured[0] == "mutated" {
		t.Fatal("mutable capture aliases returned change set")
	}
	// A later operation observes a new trailer rather than retaining old refs.
	writeArtifactTestFile(t, root, "later.txt", "later\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "later\n\nPOSE-Spec: sample")
	later, err := resolveGitChangeSet(root, "sample", "", "")
	if err != nil || len(later.Commits) != 3 || later.ID == before.ID {
		t.Fatalf("later operation retained stale attribution: %+v %v", later, err)
	}
}

func TestGovernanceOperationPerformanceChangeSetIndependentGolden(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.name", "Fixture")
	artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
	artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
	writeArtifactTestFile(t, root, "base.txt", "before\n")
	writeArtifactTestFile(t, root, "remove.txt", "remove\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")
	base := artifactGit(t, root, "rev-parse", "HEAD")
	writeArtifactTestFile(t, root, "base.txt", "after\n")
	writeArtifactTestFile(t, root, "old.txt", "renamed later\n")
	artifactGit(t, root, "rm", "-q", "remove.txt")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "owned\n\nPOSE-Spec: sample")
	first := artifactGit(t, root, "rev-parse", "HEAD")
	writeArtifactTestFile(t, root, "noise.txt", "unrelated\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "unrelated\n\nPOSE-Spec: other")
	artifactGit(t, root, "mv", "old.txt", "new.txt")
	artifactGit(t, root, "commit", "-q", "-m", "rename\n\nPOSE-Spec: sample")
	last := artifactGit(t, root, "rev-parse", "HEAD")
	// Use independent raw Git bytes, not either change-set resolver. Preserve
	// newlines: the fixture helper normally trims command output.
	hash := sha256.New()
	for _, commit := range []string{first, last} {
		// show/4: full object names in index lines, no compressed content
		// (ADRs patch-rendering-full-index, binary-patches-named-by-blob).
		raw, err := exec.Command("git", "-C", root, "show", "--no-ext-diff", "--full-index", "--format=", commit, "--").Output()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = hash.Write(raw)
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	id := sha256.Sum256([]byte("sample\x00" + base + "\x00" + last + "\x00" + digest))
	want := posemodel.ChangeSet{ID: "cs-" + hex.EncodeToString(id[:6]), Spec: "sample", Selector: "trailers:sample", Base: first + "^", Head: last, ResolvedBase: base, ResolvedHead: last,
		Commits: []string{first, last}, Paths: []posemodel.ObservedPath{{Action: "created", Path: "new.txt"}, {Action: "modified", Path: "base.txt"}, {Action: "removed", Path: "remove.txt"}}, DiffDigest: "sha256:" + digest,
		// The rendering the digest names (batch review round 3, ISB-2); the
		// digest and the id are those of the plain git show above.
		DiffRendering: delivery.PatchRenderingVersionNow}
	got, err := resolveGitChangeSet(root, "sample", "", "")
	// The material digest is an additive field of a later contract; the
	// attribution under test is everything else.
	if err == nil && got.MaterialDigest == "" {
		t.Fatal("trailer change set carries no material digest")
	}
	got.MaterialDigest = ""
	got.MaterialInputs = nil
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("historical attribution changed:\n got=%+v\nwant=%+v\nerr=%v", got, want, err)
	}
}

func TestGovernanceOperationPerformanceGitPathBytes(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.name", "Fixture")
	artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
	artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
	names := []string{"tab\tname.txt", "line\nname.txt", "café space.txt", "back\\slash.txt"}
	want := []posemodel.ObservedPath{}
	for _, name := range names {
		writeArtifactTestFile(t, root, name, "literal path\n")
		want = append(want, posemodel.ObservedPath{Action: "created", Path: name})
	}
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "paths\n\nPOSE-Spec: sample")
	got, err := resolveGitChangeSet(root, "sample", "", "")
	sort.Slice(want, func(i, j int) bool { return delivery.ObservedSortKey(want[i]) < delivery.ObservedSortKey(want[j]) })
	if err != nil || !reflect.DeepEqual(got.Paths, want) {
		t.Fatalf("Git path bytes changed: got=%+v want=%+v err=%v", got.Paths, want, err)
	}
	base := artifactGit(t, root, "rev-parse", "HEAD")
	artifactGit(t, root, "mv", names[0], "renamed\nnew.txt")
	artifactGit(t, root, "commit", "-q", "-m", "rename")
	head := artifactGit(t, root, "rev-parse", "HEAD")
	renamed, err := resolveGitChangeSet(root, "sample", base, head)
	wantRename := []posemodel.ObservedPath{{Action: "renamed", OldPath: names[0], NewPath: "renamed\nnew.txt"}}
	if err != nil || !reflect.DeepEqual(renamed.Paths, wantRename) {
		t.Fatalf("range rename lost literal paths: %+v %v", renamed, err)
	}
}

func TestGovernanceOperationPerformanceGitFailuresAndRefChanges(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range []string{"head", "other-ref", "partial-log"} {
		t.Run(outcome, func(t *testing.T) {
			root := t.TempDir()
			artifactGit(t, root, "init", "-q")
			artifactGit(t, root, "config", "user.name", "Fixture")
			artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
			artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
			writeArtifactTestFile(t, root, ".pose/specs/sample.md", "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n\n## 3. Technical Plan\n\n### Artifacts\n- none: analysis\n")
			artifactGit(t, root, "add", ".")
			artifactGit(t, root, "commit", "-q", "-m", "initial\n\nPOSE-Spec: sample")
			post := "exit 7\n"
			if outcome == "head" {
				post = shellQuote(realGit) + " -C " + shellQuote(root) + " -c core.hooksPath=/dev/null commit --allow-empty -q -m 'later\n\nPOSE-Spec: sample'\nexit 0\n"
			}
			if outcome == "other-ref" {
				post = shellQuote(realGit) + " -C " + shellQuote(root) + " update-ref refs/heads/later HEAD\nexit 0\n"
			}
			wrapper := "#!/bin/sh\nfor arg do\n if [ \"$arg\" = '--grep=POSE-Spec:' ]; then\n" + shellQuote(realGit) + " \"$@\"\n" + post + " fi\ndone\nexec " + shellQuote(realGit) + " \"$@\"\n"
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			got, err := collectIn(posemodel.NativeFiles(), root)
			sets, gaps := got.ChangeSets, got.Gaps
			if outcome == "partial-log" {
				if err != nil || gaps[""] == "" || len(sets) != 0 {
					t.Fatalf("partial Git output accepted: sets=%v gaps=%v err=%v", sets, gaps, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "Git inputs changed") {
				t.Fatalf("changed refs accepted: %v %v", gaps, err)
			}
		})
	}
}

type governanceDisappearingCatalogueFiles struct {
	posemodel.Files
	root  string
	reads int
}

func (f *governanceDisappearingCatalogueFiles) ReadFile(path string) ([]byte, error) {
	raw, err := f.Files.ReadFile(path)
	if filepath.ToSlash(path) == filepath.ToSlash(filepath.Join(f.root, ".pose/specs/sample.md")) {
		f.reads++
		if f.reads == 2 {
			if removeErr := os.RemoveAll(filepath.Join(f.root, ".pose/specs")); removeErr != nil {
				return nil, removeErr
			}
		}
	}
	return raw, err
}

func TestGovernanceOperationPerformanceDisappearingCatalogue(t *testing.T) {
	root := t.TempDir()
	writeArtifactTestFile(t, root, ".pose/specs/sample.md", "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n\n## 3. Technical Plan\n\n### Artifacts\n- created: sample.txt\n")
	files := &governanceDisappearingCatalogueFiles{Files: posemodel.NativeFiles(), root: root}
	got, err := collectIn(files, root)
	specs, claims, sets := got.Specs, got.Claims, got.ChangeSets
	if err == nil || len(specs) != 0 || len(claims) != 0 || len(sets) != 0 {
		t.Fatalf("partial catalogue accepted: specs=%v claims=%v sets=%v err=%v", specs, claims, sets, err)
	}
}

func TestGovernanceOperationPerformanceInitiallyAbsentCatalogue(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.name", "Fixture")
	artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
	artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
	writeArtifactTestFile(t, root, "readme.txt", "no spec catalogue\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-q", "-m", "fixture")
	got, err := collectIn(posemodel.NativeFiles(), root)
	specs, claims, sets, gaps := got.Specs, got.Claims, got.ChangeSets, got.Gaps
	if err != nil || len(specs) != 0 || len(claims) != 0 || len(sets) != 0 || len(gaps) != 0 {
		t.Fatalf("initial absence became conflict: %v %v %v %v %v", specs, claims, sets, gaps, err)
	}
}
