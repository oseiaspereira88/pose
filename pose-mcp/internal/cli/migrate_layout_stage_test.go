package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// R6 follow-up of pose-instance-layout-switch: `pose migrate layout --apply`
// stages the renames with the content Git already has.
func TestMigrateLayoutApplyStagesTheRenames(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for rel, body := range map[string]string{
		".pose/project.json":          `{"project_id":"p"}`,
		".pose/schema-version":        "1\n",
		".pose/specs/2026-12-02-a.md": "---\nslug: a\n---\n",
		".pose/reports/r.csv":         "a\r\n",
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
	code, out := runPose(t, root, "migrate", "layout", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("preview: %d\n%s", code, out)
	}
	var plan struct {
		Digest string `json:"digest"`
	}
	if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &plan); err != nil || plan.Digest == "" {
		t.Fatalf("preview digest: %v\n%s", err, out)
	}
	code, out = runPose(t, root, "migrate", "layout", "--apply", "--plan-digest", plan.Digest)
	if code != 0 || !strings.Contains(out, "tracked file(s) staged at their new paths") {
		t.Fatalf("apply: %d\n%s", code, out)
	}
	if got := git("ls-files", "--", ".pose/knowledge/reports/r.csv", ".pose/reports/r.csv"); got != ".pose/knowledge/reports/r.csv" {
		t.Fatalf("index holds %q, want the report at its layout-2 path", got)
	}
}
