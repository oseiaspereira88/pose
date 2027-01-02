package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// TestAPassedCutCanBeWithdrawnOnce covers spec pose-check-warnings-are-real
// R5: only a prepared cut the project's version passed, with no tag and no
// event, is withdrawn, with a reason; pose check then no longer judges it,
// and a withdrawn cut that is tagged afterwards is an error.
func TestAPassedCutCanBeWithdrawnOnce(t *testing.T) {
	t.Parallel()
	root := versionSourceProject(t, versionSourceTextPolicy, "VERSION", "0.2.0\n")
	releaseGit(t, root, "init", "-q")
	releaseGit(t, root, "add", "-A")
	releaseGit(t, root, "commit", "-qm", "base")
	if out, code := runReleaseMain(root, "prepare", "--version", "v0.2.0", "--apply"); code != 0 {
		t.Fatalf("prepare: %d %s", code, out)
	}
	if out, code := runReleaseMain(root, "withdraw", "--version", "v0.2.0", "--reason", "never shipped"); code == 0 || !strings.Contains(out, "has not passed it") {
		t.Fatalf("R5: a cut that can still be tagged was withdrawn: %d %s", code, out)
	}
	writeReleaseFixture(t, root, "VERSION", "0.3.0\n")
	if out, code := runReleaseMain(root, "withdraw", "--version", "v0.2.0"); code == 0 {
		t.Fatalf("R5: a withdrawal with no reason was taken: %s", out)
	}
	if text, _ := runCheckVerdict(t, root); !strings.Contains(text, "release: v0.2.0 is a prepared cut") {
		t.Fatalf("R5: the fixture's check does not warn about the passed cut:\n%s", text)
	}
	checks := posemodel.ReleaseChecks(posemodel.Store{Root: root})
	if skip, _ := checks.WithdrawalIssue("v0.2.0"); skip {
		t.Fatal("R5: a cut not withdrawn was skipped")
	}
	if out, code := runReleaseMain(root, "withdraw", "--version", "v0.2.0", "--reason", "v0.3.0 shipped its specs"); code != 0 || !strings.Contains(out, "release.withdrawn=v0.2.0") {
		t.Fatalf("R5: withdraw: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/releases/v0.2.0/manifest.json")); err != nil {
		t.Fatal("R5: the withdrawn cut's manifest is gone")
	}
	if skip, issue := checks.WithdrawalIssue("v0.2.0"); !skip || issue != "" {
		t.Fatalf("R5: a sound withdrawal: %v %q", skip, issue)
	}
	if text, _ := runCheckVerdict(t, root); strings.Contains(text, "release: v0.2.0") {
		t.Fatalf("R5: the check still judges the withdrawn cut:\n%s", text)
	}
	if out, code := runReleaseMain(root, "withdraw", "--version", "v0.2.0", "--reason", "again"); code == 0 || !strings.Contains(out, "already withdrawn") {
		t.Fatalf("R5: a second withdrawal: %d %s", code, out)
	}
	releaseGit(t, root, "add", "-A")
	releaseGit(t, root, "commit", "-qm", "cut")
	releaseGit(t, root, "tag", "v0.2.0")
	if skip, issue := checks.WithdrawalIssue("v0.2.0"); !skip || !strings.Contains(issue, "is withdrawn, and it is tagged") {
		t.Fatalf("R5: a withdrawn cut that was tagged: %v %q", skip, issue)
	}
	writeReleaseFixture(t, root, ".pose/releases/v0.2.0/withdrawn.json", `{"schema_version":1,"version":"v0.2.0","withdrawn_at":"x","reason":""}`)
	if skip, issue := checks.WithdrawalIssue("v0.2.0"); !skip || !strings.Contains(issue, "with a reason") {
		t.Fatalf("R5: a withdrawal with no reason: %v %q", skip, issue)
	}
}

// TestAWithdrawalIsReadToItsEnd covers R5: a record with trailing data or an
// unknown field is no withdrawal.
func TestAWithdrawalIsReadToItsEnd(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	good := `{"schema_version":1,"version":"v0.2.0","withdrawn_at":"2026-12-16T00:00:00Z","reason":"passed"}`
	for name, body := range map[string]string{"trailing": good + "{}", "unknown": strings.Replace(good, `"reason"`, `"other":1,"reason"`, 1)} {
		writeReleaseFixture(t, root, ".pose/releases/v0.2.0/withdrawn.json", body)
		if _, ok, err := posemodel.ReleaseChecks(posemodel.Store{Root: root}).Withdrawal("v0.2.0"); !ok || err == nil {
			t.Errorf("R5 %s: the record was taken: %v %v", name, ok, err)
		}
	}
	writeReleaseFixture(t, root, ".pose/releases/v0.2.0/withdrawn.json", good)
	if _, ok, err := posemodel.ReleaseChecks(posemodel.Store{Root: root}).Withdrawal("v0.2.0"); !ok || err != nil {
		t.Fatalf("R5: a sound record: %v %v", ok, err)
	}
}
