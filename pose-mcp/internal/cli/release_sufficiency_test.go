package cli

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/version"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cutFixture(t *testing.T) (string, string) {
	root := t.TempDir()
	target := "v" + version.ReleaseBase()
	markAsEngineRepository(t, root)
	writeReleaseFixture(t, root, ".pose/release-policy.json", `{"schema_version":1,"adopted_at":"2026-08-03","provider":"github","repository":"owner/repo"}`)
	writeReleaseFixture(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: done\n---\n")
	writeReleaseFixture(t, root, ".pose/changelogs/unreleased/alpha.md", "---\nspec: alpha\ncategory: added\nbreaking: false\n---\n\nAdds alpha.\n")
	return root, target
}
func TestReleaseSufficiencyCLI(t *testing.T) {
	t.Parallel()
	root, target := cutFixture(t)
	plan := func() pose.ReleasePlan {
		out, errs, code := runCLI(t, root, "release", "plan", "--version", target, "--json")
		var p pose.ReleasePlan
		if code != 0 || json.Unmarshal([]byte(out), &p) != nil {
			t.Fatal(out, errs)
		}
		return p
	}
	original := plan()
	if len(original.Blockers) > 0 {
		t.Fatal(original.Blockers)
	}
	writeReleaseFixture(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: draft\n---\n")
	if len(plan().Blockers) == 0 {
		t.Fatal("draft")
	}
	writeReleaseFixture(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: done\n---\n")
	for _, ref := range []string{"manual-review:proof.md", "evidence:e2e", "check:absent", "surface:missing"} {
		writeReleaseFixture(t, root, "proof.md", "signed off")
		writeReleaseFixture(t, root, ".pose/roadmaps/release.md", "---\nslug: release\nstatus: in-progress\n---\n## Milestone: ship\n- specs: alpha\n## Cut criteria\n- C1: "+ref+"\n")
		if len(plan().Blockers) == 0 {
			t.Fatal(ref)
		}
		if _, _, code := runCLI(t, root, "release", "prepare", "--version", target, "--apply"); code == 0 {
			t.Fatal(ref)
		}
	}
	if out, errs, code := runCLI(t, root, "release", "prepare", "--version", target, "--expect-plan", original.Binding, "--apply"); code == 0 || !strings.Contains(out+errs, "stale") {
		t.Fatal(out, errs)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/changelogs/unreleased/alpha.md")); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSelectionCLI(t *testing.T) {
	t.Parallel()
	root, v := cutFixture(t)
	writeReleaseFixture(t, root, ".pose/changelogs/unreleased/beta.md", "---\nspec: beta\ncategory: fixed\n---\nBeta.\n")
	out, errs, code := runCLI(t, root, "release", "plan", "--scope", "spec:alpha", "--version", v, "--json")
	var p pose.ReleasePlan
	if code != 0 || json.Unmarshal([]byte(out), &p) != nil || p.Scope != "spec:alpha" || len(p.Outside) != 1 {
		t.Fatal(out, errs)
	}
	out, errs, code = runCLI(t, root, "release", "prepare", "--scope", "spec:alpha", "--version", v, "--expect-plan", p.Binding, "--apply", "--json")
	var r pose.OperationResult
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Outcome != pose.OutcomeCompleted {
		t.Fatal(out, errs)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/changelogs/unreleased/beta.md")); err != nil {
		t.Fatal(err)
	}
}
