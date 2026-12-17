package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-evidence-ledgers-keyed-by-scope R4: `pose migrate evidence`
// previews and applies by digest, refuses a malformed call, needs layout 2,
// and lists and leaves a record whose bundle is not known.
func TestMigrateEvidencePreviewsAppliesAndLeavesTheUnplaced(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"migrate", "evidence"},
		{"migrate", "evidence", "--apply"},
		{"migrate", "evidence", "--apply", "--plan-digest", ""},
		{"migrate", "evidence", "--apply", "--plan-digest", "--dry-run"},
		{"migrate", "evidence", "--dry-run", "--plan-digest", "sha256:x"},
		{"migrate", "evidence", "--apply", "--json", "--plan-digest", "sha256:x"},
		{"migrate", "evidence", "--dry-run", "--apply", "--plan-digest", "sha256:x"},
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
	stray := ".pose/review-attestations/rva-00000000000000ff.json"
	for rel, body := range map[string]string{
		".pose/project.json":          `{"project_id":"p"}`,
		".pose/schema-version":        "1\n",
		".pose/specs/2026-12-02-a.md": "---\nslug: a\n---\n",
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
	if code, out := runPose(t, root, "migrate", "evidence", "--apply", "--plan-digest", plan.Digest); code != 0 || !strings.Contains(out, "0 record(s) moved, 1 left where they are") {
		t.Fatalf("evidence apply: %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/evidence/review-attestations/rva-00000000000000ff.json")); err != nil {
		t.Fatalf("the unplaced record moved: %v", err)
	}
}
