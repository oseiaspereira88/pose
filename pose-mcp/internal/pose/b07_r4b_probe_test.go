package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestB07R4PartialSupersedingRun(t *testing.T) {
	s, b, now := retentionFixture(t)
	base := ReviewRun{SchemaVersion: 1, Status: ReviewRunCompleted, Scope: "spec:backend", BundleID: b.BundleID, BundleDigest: b.BundleDigest, SealedCommit: b.Payload.Subject.Head, PolicyDigest: directoryDigest(filepath.Join(s.Root, ".pose/policy")), StartedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}
	run, e := recordB07FixtureRun(t, s, base, nil)
	if e != nil {
		t.Fatal(e)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why != "" {
		t.Fatalf("control %s", why)
	}
	late := base
	late.Status = ReviewRunStale
	late.Supersedes = run.RunID
	late.EndedAt = now.Add(time.Second).Format(time.RFC3339Nano)
	sup, e := recordB07FixtureRun(t, s, late, nil)
	if e != nil {
		t.Fatal(e)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why == "" {
		t.Fatal("supersession control accepted")
	}
	raw, _ := json.Marshal(map[string]string{"run_id": sup.RunID})
	os.WriteFile(filepath.Join(s.Root, sup.Path), raw, 0644)
	_, lost, _ := ReviewRuns(s).ReadReviewRuns("")
	why := Provenance(s).ReviewRunStillGoverns(run)
	t.Logf("partial record lost=%v governs=%q", lost, why)
	if why == "" {
		t.Error("partial superseding record silently restores completed run")
	}
}
func TestB07R4RunTranscript(t *testing.T) {
	s, b, now := retentionFixture(t)
	base := ReviewRun{SchemaVersion: 1, Status: ReviewRunCompleted, Scope: "spec:backend", BundleID: b.BundleID, BundleDigest: b.BundleDigest, SealedCommit: b.Payload.Subject.Head, PolicyDigest: directoryDigest(filepath.Join(s.Root, ".pose/policy")), StartedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}
	run, e := recordB07FixtureRun(t, s, base, []byte("rejected"))
	if e != nil {
		t.Fatal(e)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why != "" {
		t.Fatalf("control %s", why)
	}
	os.Remove(filepath.Join(s.Root, run.TranscriptPath))
	why := Provenance(s).ReviewRunStillGoverns(run)
	t.Logf("missing transcript governs=%q", why)
	if why == "" {
		t.Error("lost transcript still governs")
	}
}
func TestB07R4DerivedAncestor(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"a": "a"})
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0755)
	os.Symlink(outside, filepath.Join(root, ".pose/results"))
	os.WriteFile(filepath.Join(outside, "new.json"), []byte("{}"), 0644)
	d, e := WorktreeDivergence(root, head, IsDerivedRegeneration)
	t.Logf("untracked ancestor divergence=%v err=%v", d, e)
	if e == nil && len(d) == 0 {
		t.Error("derived ancestor escapes worktree")
	}
}
func TestB07R4DerivedGitlinkAncestor(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"a": "a"})
	sub := snapshotRepo(t, map[string]string{"b": "b"})
	pin := snapshotTestGit(t, sub, "rev-parse", "HEAD")
	os.MkdirAll(filepath.Join(root, "sub"), 0755)
	os.Rename(sub, filepath.Join(root, "sub/repo"))
	snapshotTestGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+pin+",sub/repo")
	snapshotTestGit(t, root, "commit", "-qm", "sub")
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	if d, e := WorktreeDivergence(root, head, nil); e != nil || len(d) > 0 {
		t.Fatalf("control %v %v", d, e)
	}
	outside := filepath.Join(t.TempDir(), "sub")
	os.Rename(filepath.Join(root, "sub"), outside)
	os.Symlink(outside, filepath.Join(root, "sub"))
	os.WriteFile(filepath.Join(root, ".git/info/exclude"), []byte("sub\n"), 0644)
	d, e := WorktreeDivergence(root, head, nil)
	t.Logf("gitlink ancestor divergence=%v err=%v", d, e)
	if e == nil && len(d) == 0 {
		t.Error("gitlink ancestor escapes worktree")
	}
}

// The records of the directories that hold records are named like the records of their producer.
// Binding an assessment or a component state to the tool and the inputs that produced it is the
// producer ledger of another batch (B20); until then those two directories are judged by name.
func TestB07R4ArbitraryRegeneration(t *testing.T) {
	for _, name := range []string{".pose/results/arbitrary.txt", ".pose/indexes/generations/not-a-generation/arbitrary.json", ".pose/review-bundles/arbitrary.txt", ".pose/review-runs/arbitrary.txt", ".pose/reports/history/arbitrary.txt"} {
		t.Run(name, func(t *testing.T) {
			root := snapshotRepo(t, map[string]string{"a": "a"})
			head := snapshotTestGit(t, root, "rev-parse", "HEAD")
			p := filepath.Join(root, name)
			os.MkdirAll(filepath.Dir(p), 0755)
			os.WriteFile(p, []byte("not produced by any registered tool"), 0644)
			d, e := WorktreeDivergence(root, head, IsDerivedRegeneration)
			dirty, de := CloseoutPlans(Store{Root: root}).ungeneratedChanges("alpha", snapshotTestGit(t, root, "rev-parse", "HEAD"))
			t.Logf("path=%s divergence=%v/%v closeout=%v/%v", name, d, e, dirty, de)
			if e == nil && len(d) == 0 {
				t.Error("arbitrary output accepted without producer or input authorization")
			}
		})
	}
}
func r4bRun(t *testing.T) (ProjectRead, ReviewRun) {
	t.Helper()
	s, b, now := retentionFixture(t)
	base := ReviewRun{SchemaVersion: 1, Status: ReviewRunCompleted, Scope: "spec:backend", BundleID: b.BundleID, BundleDigest: b.BundleDigest, SealedCommit: b.Payload.Subject.Head, PolicyDigest: directoryDigest(filepath.Join(s.Root, ".pose/policy")), StartedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}
	r, e := recordB07FixtureRun(t, s, base, []byte("original transcript"))
	if e != nil {
		t.Fatal(e)
	}
	if why := Provenance(s).ReviewRunStillGoverns(r); why != "" {
		t.Fatal("control: " + why)
	}
	return s, r
}

func TestB07PersistedConsumedInputLink(t *testing.T) {
	s, run := r4bRun(t)
	p := filepath.Join(s.Root, ".pose/review-profiles/spec-closeout.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(outside, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, p); err != nil {
		t.Skip(err)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why == "" {
		t.Fatal("same-byte consumed profile link remained eligible")
	}
}

func TestB07PersistedRelevantSubmoduleHiddenEdit(t *testing.T) {
	s, _, now := retentionFixture(t)
	root := s.Root
	snapshotTestGit(t, root, "init", "-q")
	snapshotTestGit(t, root, "add", "-A")
	snapshotTestGit(t, root, "commit", "-qm", "baseline")
	child := snapshotRepo(t, map[string]string{"child.go": "package child\n"})
	sub := filepath.Join(root, "api/module")
	if err := os.Rename(child, sub); err != nil {
		t.Fatal(err)
	}
	pin := snapshotTestGit(t, sub, "rev-parse", "HEAD")
	snapshotTestGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+pin+",api/module")
	snapshotTestGit(t, root, "commit", "-qm", "relevant module")
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	p := filepath.Join(root, ".pose/indexes/delivery-integrity.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var graph DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Head, graph.ChangeSets[0].ResolvedHead = head, head
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "created", Path: "api/module"})
	raw, err = json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0644); err != nil {
		t.Fatal(err)
	}
	b, err := Sealer(s).SealReviewBundle("spec:backend", now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	run, err := RunWrites(s).recordReviewRun(ReviewRun{SchemaVersion: 1, Status: ReviewRunCompleted, Scope: "spec:backend", BundleID: b.BundleID, BundleDigest: b.BundleDigest, SealedCommit: b.Payload.Subject.Head, PolicyDigest: directoryDigest(filepath.Join(root, ".pose/policy")), StartedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}, []byte("reviewed module"))
	if err != nil {
		t.Fatal(err)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why != "" {
		t.Fatal("intact control: " + why)
	}
	snapshotTestGit(t, sub, "update-index", "--assume-unchanged", "child.go")
	if err := os.WriteFile(filepath.Join(sub, "child.go"), []byte("package changed\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if entries, err := ReadGitStatus(sub); err != nil || len(entries) != 0 {
		t.Fatalf("hidden control: %v %v", entries, err)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why == "" {
		t.Fatal("hidden relevant submodule edit remained eligible")
	}
}
func TestB07R4BRunFields(t *testing.T) {
	for _, field := range []string{"schema_version", "output", "status", "supersedes", "run_id", "transcript_digest", "transcript_path", "ended_at", "exit_code"} {
		t.Run(field, func(t *testing.T) {
			s, r := r4bRun(t)
			raw, _ := os.ReadFile(filepath.Join(s.Root, r.Path))
			var obj map[string]any
			json.Unmarshal(raw, &obj)
			switch field {
			case "schema_version":
				obj[field] = 99
			case "exit_code":
				obj[field] = 97
			case "output":
				obj[field] = "forged approval"
			case "ended_at":
				obj[field] = "not an instant"
			case "status":
				obj[field] = "failed"
			case "run_id":
				obj[field] = "other"
			case "transcript_path":
				obj[field] = "../outside"
			default:
				obj[field] = "different"
			}
			raw, _ = json.Marshal(obj)
			os.WriteFile(filepath.Join(s.Root, r.Path), raw, 0644)
			runs, lost, e := ReviewRuns(s).ReadReviewRuns("")
			if e != nil {
				t.Fatal(e)
			}
			candidate := r
			if field != "status" && len(runs) > 0 {
				candidate = runs[0]
			}
			why := Provenance(s).ReviewRunStillGoverns(candidate)
			t.Logf("field=%s lost=%v reason=%q", field, lost, why)
			if why == "" {
				t.Error("invalid persisted run still governs")
			}
		})
	}
}
func TestB07R4BRunRootLink(t *testing.T) {
	s, r := r4bRun(t)
	outside := filepath.Join(t.TempDir(), "runs")
	os.Rename(filepath.Join(s.Root, reviewRunsDir), outside)
	os.Symlink(outside, filepath.Join(s.Root, reviewRunsDir))
	why := Provenance(s).ReviewRunStillGoverns(r)
	t.Logf("linked runs root reason=%q", why)
	if why == "" {
		t.Error("linked run storage accepted")
	}
}
func TestB07R4BRunOrdering(t *testing.T) {
	s, r := r4bRun(t)
	a := r
	a.RunID = ""
	a.StartedAt = "2026-10-18T00:00:00Z"
	a.EndedAt = a.StartedAt
	first, e := recordB07FixtureRun(t, s, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	a.RunID = ""
	a.StartedAt = "2026-10-18T00:00:00.1Z"
	a.EndedAt = a.StartedAt
	second, e := recordB07FixtureRun(t, s, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	runs, lost, readErr := ReviewRuns(s).ReadReviewRuns("")
	if readErr != nil || len(lost) != 0 {
		t.Fatalf("history not read whole: %v %v", lost, readErr)
	}
	i, j := -1, -1
	for k, r := range runs {
		if r.RunID == first.RunID {
			i = k
		}
		if r.RunID == second.RunID {
			j = k
		}
	}
	t.Logf("earlier index=%d later index=%d", i, j)
	if i < 0 || j < 0 || i >= j {
		t.Error("runs ordered by timestamp text rather than instant")
	}
}
func TestB07R4BUnknownTopLevel(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"a": "sealed"})
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	sub := filepath.Join(root, "copy")
	os.Mkdir(sub, 0755)
	os.WriteFile(filepath.Join(sub, "a"), []byte("sealed"), 0644)
	os.WriteFile(filepath.Join(root, ".git/info/exclude"), []byte("copy/\n"), 0644)
	snapshotTestGit(t, root, "update-index", "--assume-unchanged", "a")
	os.WriteFile(filepath.Join(root, "a"), []byte("changed"), 0644)
	if d, e := WorktreeDivergence(sub, head, nil); e != nil || len(d) == 0 {
		t.Fatalf("known-root control %v/%v", d, e)
	}
	real, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	bin := t.TempDir()
	body := "#!/bin/sh\ncase \"$*\" in *\"rev-parse --show-toplevel\"*) exit 97;; esac\nexec '" + real + "' \"$@\"\n"
	os.WriteFile(filepath.Join(bin, "git"), []byte(body), 0755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	d, e := WorktreeDivergence(sub, head, nil)
	t.Logf("unknown root divergence=%v err=%v", d, e)
	if e == nil || !strings.Contains(e.Error(), "exit status 97") {
		t.Errorf("the injected failure did not reach the reader: divergence=%v err=%v", d, e)
	}
}
func TestB07R4BMissingRun(t *testing.T) {
	s, r := r4bRun(t)
	os.Remove(filepath.Join(s.Root, r.Path))
	why := Provenance(s).ReviewRunStillGoverns(r)
	t.Logf("missing current record reason=%q", why)
	if why == "" {
		t.Error("run without persisted record still governs")
	}
}
func TestB07R4BOtherWorktreeConfig(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"a": "sealed"})
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	clean := filepath.Join(t.TempDir(), "clean")
	snapshotTestGit(t, root, "clone", "-q", root, clean)
	os.WriteFile(filepath.Join(root, "a"), []byte("changed"), 0644)
	snapshotTestGit(t, root, "config", "core.worktree", clean)
	d, e := WorktreeDivergence(root, head, nil)
	t.Logf("redirected configured worktree divergence=%v err=%v", d, e)
	if e == nil && len(d) == 0 {
		t.Error("dirty root certified with another configured worktree")
	}
}

func recordB07FixtureRun(t *testing.T, s ProjectRead, run ReviewRun, transcript []byte) (ReviewRun, error) {
	t.Helper()
	if !hasGitMetadata(s.Root) {
		snapshotTestGit(t, s.Root, "init", "-q")
		snapshotTestGit(t, s.Root, "add", "-A")
		snapshotTestGit(t, s.Root, "commit", "-qm", "fixture baseline")
		if run.SealedCommit != "" {
			snapshotTestGit(t, s.Root, "tag", run.SealedCommit)
		}
	}
	return RunWrites(s).recordReviewRun(run, transcript)
}
