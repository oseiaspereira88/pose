package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-evidence-ledgers-keyed-by-scope R4: `pose migrate evidence`
// previews and applies by digest, refuses a malformed call, needs layout 2,
// and lists and leaves a record whose bundle is not known.
func TestMigrateEvidencePreviewsAppliesAndLeavesTheUnplaced(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{
		{"migrate", "evidence"},
		{"migrate", "evidence", "--apply"},
		{"migrate", "evidence", "--apply", "--plan-digest", ""},
		{"migrate", "evidence", "--apply", "--plan-digest", "--dry-run"},
		{"migrate", "evidence", "--dry-run", "--plan-digest", "sha256:x"},
		{"migrate", "evidence", "--apply", "--json", "--plan-digest", "sha256:x"},
		{"migrate", "evidence", "--dry-run", "--apply", "--plan-digest", "sha256:x"},
		{"migrate", "evidence", "--apply", "--plan-digest", "sha256:x", "--commit"},
		{"migrate", "evidence", "--apply", "--plan-digest", "sha256:x", "--spec", "a"},
		{"migrate", "evidence", "--dry-run", "--commit", "--spec", "a"},
		{"migrate", "evidence", "--apply", "--plan-digest", "sha256:x", "--trailer", "K: v"},
	} {
		if code, _, _ := runPoseSplit(t, root, args...); code != 2 {
			t.Fatalf("%q was not refused as usage: %d", args, code)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	withCommitIdentity(t, root)
	stray := ".pose/review-attestations/rva-00000000000000ff.json"
	for rel, body := range map[string]string{
		".pose/project.json":          `{"project_id":"p"}`,
		".pose/schema-version":        "1\n",
		".pose/specs/2026-12-02-a.md": "---\nslug: a\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: a\n\n### Artifacts\n- created: x\n\n### Execution log\n- 2026-12-01: started\n",
		stray:                         `{"bundle_id":"rvb-00000000000000ee"}`,
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-q", "-m", "instance")
	if code, out := runPose(t, root, "migrate", "evidence", "--dry-run"); code != 1 || !strings.Contains(out, "migrate the layout first") {
		t.Fatalf("layout 1: %d\n%s", code, out)
	}
	code, out := runPose(t, root, "migrate", "layout", "--dry-run", "--json")
	var plan struct {
		Digest string `json:"digest"`
	}
	if code != 0 || json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &plan) != nil {
		t.Fatalf("layout preview: %d\n%s", code, out)
	}
	if code, out := runPose(t, root, "migrate", "layout", "--apply", "--plan-digest", plan.Digest); code != 0 {
		t.Fatalf("layout apply: %d\n%s", code, out)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "layout 2")
	code, out = runPose(t, root, "migrate", "evidence", "--dry-run")
	if code != 0 || !strings.Contains(out, "unplaced .pose/evidence/review-attestations/rva-00000000000000ff.json") || !strings.Contains(out, "0 move(s), 1 unplaced") {
		t.Fatalf("evidence preview: %d\n%s", code, out)
	}
	code, out = runPose(t, root, "migrate", "evidence", "--dry-run", "--json")
	if code != 0 || json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &plan) != nil || plan.Digest == "" {
		t.Fatalf("evidence preview json: %d\n%s", code, out)
	}
	if code, out := runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", "sha256:"+strings.Repeat("0", 64)); code != 1 || !strings.Contains(out, "preview again") {
		t.Fatalf("a stale digest: %d\n%s", code, out)
	}
	// The structural commit needs an open spec and nothing else staged.
	if code, out := runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", plan.Digest, "--commit", "--spec", "missing"); code != 1 || !strings.Contains(out, "nothing was moved") {
		t.Fatalf("a missing spec: %d\n%s", code, out)
	}
	closed := filepath.Join(root, ".pose/project/specs/2026-12-02-c.md")
	if err := os.WriteFile(closed, []byte("---\nslug: c\nstatus: done\ncreated_at: 2026-12-01\ncompleted_at: 2026-12-02\n---\n\n# Spec: c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", plan.Digest, "--commit", "--spec", "c"); code != 1 || !strings.Contains(out, "is closed") {
		t.Fatalf("a closed spec: %d\n%s", code, out)
	}
	if err := os.Remove(closed); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "other")
	if code, out := runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", plan.Digest, "--commit", "--spec", "a"); code != 1 || !strings.Contains(out, "already holds staged changes") {
		t.Fatalf("a staged change: %d\n%s", code, out)
	}
	git("rm", "-q", "--cached", "other")
	before := git("rev-parse", "HEAD")
	code, out = runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", plan.Digest, "--commit", "--spec", "a", "--trailer", "Co-Authored-By: X <x@example.invalid>")
	if code != 0 || !strings.Contains(out, "0 record(s) moved, 1 left where they are") || !strings.Contains(out, "structural-commit=") {
		t.Fatalf("evidence apply: %d\n%s", code, out)
	}
	// Two commits: the structural one, with the journal and no POSE-Spec
	// trailer, then the spec's log of it, under its trailer.
	if got := git("rev-list", "--count", before+"..HEAD"); got != "2" {
		t.Fatalf("%s commits, want 2", got)
	}
	structural := git("rev-parse", "HEAD~1")
	if msg := git("log", "-1", "--format=%B", structural); strings.Contains(msg, "POSE-Spec:") || !strings.Contains(msg, plan.Digest) || !strings.Contains(msg, "Co-Authored-By: X <x@example.invalid>") {
		t.Fatalf("the structural commit's message: %s", msg)
	}
	files := git("show", "--name-only", "--format=", structural)
	if !strings.HasPrefix(files, ".pose/project/relocations/") || strings.Contains(files, "other") || strings.Contains(files, "specs/") {
		t.Fatalf("the structural commit holds %q", files)
	}
	if msg := git("log", "-1", "--format=%B", "HEAD"); !strings.Contains(msg, "POSE-Spec: a") {
		t.Fatalf("the log commit's message: %s", msg)
	}
	spec, _ := os.ReadFile(filepath.Join(root, ".pose/project/specs/2026-12-02-a.md"))
	if !strings.Contains(string(spec), "pose migrate evidence committed "+structural[:12]) {
		t.Fatalf("the spec's log does not name the structural commit:\n%s", spec)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/evidence/review-attestations/rva-00000000000000ff.json")); err != nil {
		t.Fatalf("the unplaced record moved: %v", err)
	}
}

// R4: the evidence moves in a second step, with its own plan: once the
// layout is applied, the apply names that step when there are records to
// move.
func TestTheLayoutApplyNamesTheEvidenceStep(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	sealCLIBundle(t, root)
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "sealed"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	plan, err := posemodel.LayoutFor(posemodel.Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runPoseSplit(t, root, "migrate", "layout", "--apply", "--plan-digest", plan.Digest)
	if code != 0 || !strings.Contains(stdout, "next: 1 review record(s) move into the directory of their bundle: pose migrate evidence --dry-run") {
		t.Fatalf("the layout apply did not name the evidence step: %d %s %s", code, stdout, stderr)
	}
}
