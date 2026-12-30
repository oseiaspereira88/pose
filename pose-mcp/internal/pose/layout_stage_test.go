package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// R6 follow-up of pose-instance-layout-switch: the migration stages its
// renames with the blobs Git has, so `git add -A` afterwards keeps a file
// committed with CRLF as it was under core.autocrlf=input.
func TestTheMigrationStagesItsRenamesWithTheCommittedContent(t *testing.T) {
	root := layoutFixture(t)
	report := filepath.Join(root, ".pose", "reports", "inventory.csv")
	if err := os.MkdirAll(filepath.Dir(report), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, []byte("a,b\r\n1,2\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "config", "core.autocrlf", "false")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "instance")
	gitIn(t, root, "config", "core.autocrlf", "input")
	committed := gitIn(t, root, "rev-parse", "HEAD:.pose/reports/inventory.csv")

	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	staged, err := StageLayoutMoves(root, plan.Moves)
	if err != nil {
		t.Fatal(err)
	}
	if staged == 0 {
		t.Fatal("no moved entry was staged")
	}
	gitIn(t, root, "add", "-A")
	if got := gitIn(t, root, "rev-parse", ":.pose/knowledge/reports/inventory.csv"); got != committed {
		t.Fatalf("the moved report was encoded again: index blob %s, committed %s", got, committed)
	}
	if out := gitIn(t, root, "ls-files", "--", ".pose/reports/inventory.csv"); out != "" {
		t.Fatalf("the old path is still tracked: %q", out)
	}
}

func TestStagingFollowsAnInstanceInASubdirectoryAndSkipsOutsideGit(t *testing.T) {
	repo := relocationRepo(t)
	root := filepath.Join(repo, "app")
	file := filepath.Join(root, ".pose", "reports", "r.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "reports", "untracked.md"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "app/.pose/reports/r.md")
	gitIn(t, repo, "commit", "-q", "-m", "report")
	if err := os.MkdirAll(filepath.Join(root, ".pose", "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, ".pose", "reports"), filepath.Join(root, ".pose", "knowledge", "reports")); err != nil {
		t.Fatal(err)
	}
	moves := []LayoutMove{{From: ".pose/reports", To: ".pose/knowledge/reports", Dir: true}}
	staged, err := StageLayoutMoves(root, moves)
	if err != nil || staged != 1 {
		t.Fatalf("StageLayoutMoves = %d, %v; want the one tracked entry", staged, err)
	}
	if got := gitIn(t, repo, "ls-files", "--", "app/.pose"); got != "app/.pose/knowledge/reports/r.md" {
		t.Fatalf("index holds %q", got)
	}
	if staged, err := StageLayoutMoves(t.TempDir(), moves); err != nil || staged != 0 {
		t.Fatalf("outside Git: %d, %v", staged, err)
	}
}
