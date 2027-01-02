package cli

import (
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-instance-layout-migrator R3: pose update moves a layout-1
// instance to layout 2 when the plan is unambiguous, stops with instructions
// when .pose/ has uncommitted changes, and a dry run only reports the plan.
func TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds two pose binaries")
	}
	bins := t.TempDir()
	build := func(name string, ldflags ...string) string {
		out := filepath.Join(bins, name)
		args := append([]string{"build"}, ldflags...)
		args = append(args, "-o", out, "../../cmd/pose")
		cmd := exec.Command("go", args...)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, raw)
		}
		return out
	}
	// The engine of before the switch installs layout 1 (R1).
	current := build("pose-current", "-ldflags", "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=not-ready")
	ready := build("pose-ready", "-ldflags", "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=ready")

	repo := t.TempDir()
	run := func(dir, bin string, args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LC_ALL=C", "POSE_PROJECT_ROOT=", "POSE_PROJECT_ROOTS=", "POSE_DEFAULT_PROJECT_ID=", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		raw, err := cmd.CombinedOutput()
		return string(raw), err
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := run(repo, "git", args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "init")
	if out, err := run(repo, current, "install", ".", "--project-id", "proj.layout", "--project-name", "layout"); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".pose", "specs")); err != nil {
		t.Fatalf("the current engine did not install layout 1: %v", err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "install", "--no-verify")

	// A dry run reports the plan and moves nothing.
	out, err := run(repo, ready, "update", "--dry-run", "--no-self")
	// The preview reports the plan and its verdict, and says it is
	// incomplete: the steps after the migration are not evaluated in the new
	// layout (batch review F9).
	_ = err
	if !strings.Contains(out, "layout migration: v1 -> v2") || !strings.Contains(out, "would be applied") || !strings.Contains(out, "INCOMPLETE") {
		t.Fatalf("the dry run did not report the plan: %v\n%s", err, out[max(0, len(out)-2500):])
	}
	if _, err := os.Stat(filepath.Join(repo, ".pose", "specs")); err != nil {
		t.Fatal("the dry run moved the instance")
	}

	// Uncommitted changes under .pose/ stop the update.
	stray := filepath.Join(repo, ".pose", "specs", "stray.md")
	if err := os.WriteFile(stray, []byte("stray\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(repo, ready, "update", "--no-self"); err == nil || !strings.Contains(out, "uncommitted changes") {
		t.Fatalf("a dirty .pose/ did not stop the update: %v\n%s", err, out)
	}
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}

	out, err = run(repo, ready, "update", "--no-self")
	if err != nil {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if !strings.Contains(out, "layout migration: regenerate the index (pose index)") {
		t.Errorf("the update did not say the index is regenerated after the migration:\n%s", out)
	}
	// The renames are staged with the committed content (R6 follow-up).
	if !strings.Contains(out, "tracked file(s) staged at their new paths") {
		t.Errorf("the update did not stage the moved files:\n%s", out)
	}
	if staged, err := run(repo, "git", "diff", "--cached", "--name-only", "--", ".pose/project/specs"); err != nil || strings.TrimSpace(staged) == "" {
		t.Errorf("no moved spec is staged: %v %q", err, staged)
	}
	raw, err := os.ReadFile(filepath.Join(repo, ".pose", "project.json"))
	if err != nil || !strings.Contains(string(raw), `"layout_version": 2`) {
		t.Fatalf("the instance does not declare layout 2: %v\n%s\n%s", err, raw, out)
	}
	for _, rel := range []string{".pose/project/specs", ".pose/governance/validation-matrix.json", ".pose/governance/policy"} {
		if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s is missing after the update: %v", rel, err)
		}
	}
	// The layout-1 path holds the barrier file, never the specs (spec
	// pose-instance-layout-switch R7).
	if !posemodel.IsLayoutMarker(filepath.Join(repo, ".pose", "specs")) {
		t.Error(".pose/specs is not the barrier after the migration")
	}
	if sv, _ := os.ReadFile(filepath.Join(repo, ".pose", "schema-version")); string(sv) != "2\n" {
		t.Errorf("the update left schema-version %q", sv)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "migrate", "--no-verify")
	if out, err := run(repo, ready, "check", "--strict"); err != nil {
		t.Fatalf("the migrated instance fails check --strict: %v\n%s", err, out)
	}
	// A barrier made partial is named by check and completed by update
	// (spec pose-instance-layout-switch R7).
	os.Remove(filepath.Join(repo, ".pose", "adr"))
	if out, err := run(repo, ready, "check", "--strict"); err == nil || !strings.Contains(out, "barrier") || !strings.Contains(out, ".pose/adr") {
		t.Fatalf("R7: check passed a partial barrier: %v\n%s", err, out)
	}
	if out, err := run(repo, ready, "update"); err != nil || !strings.Contains(out, "layout barrier (completed)") {
		t.Fatalf("R7: update did not complete the barrier: %v\n%s", err, out)
	}
	if !posemodel.IsLayoutMarker(filepath.Join(repo, ".pose", "adr")) {
		t.Fatal("R7: .pose/adr is not the barrier after the update")
	}
}

// Batch round 16 of pose-instance-layout-migrator, N5: an uncommitted root
// .gitignore, which the migration rewrites, blocks it like the instance
// directory does.
func TestAnUncommittedGitignoreBlocksTheLayoutMigration(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	os.MkdirAll(filepath.Join(repo, ".pose"), 0o755)
	text := func(en, _ string) string { return en }
	if err := layoutPathsClean(posemodel.NativeFiles(), repo, text); err != nil {
		t.Fatalf("a clean repository was refused: %v", err)
	}
	os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".pose/cache/\n"), 0o644)
	if err := layoutPathsClean(posemodel.NativeFiles(), repo, text); err == nil {
		t.Fatal("N5: an uncommitted .gitignore did not block the migration")
	}
}
