package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"
)

const (
	reviewHistoryTimeout  = 10 * time.Second
	reviewHistoryGitLimit = 450
)

func reviewHistoryWithinBudget(elapsed time.Duration, calls int) bool {
	return elapsed <= reviewHistoryTimeout && calls > 0 && calls <= reviewHistoryGitLimit
}

func TestReviewCheckHistoryLimits(t *testing.T) {
	t.Parallel()
	if !reviewHistoryWithinBudget(reviewHistoryTimeout, reviewHistoryGitLimit) ||
		reviewHistoryWithinBudget(reviewHistoryTimeout+1, 1) ||
		reviewHistoryWithinBudget(0, 0) || reviewHistoryWithinBudget(0, reviewHistoryGitLimit+1) {
		t.Fatal("unobserved or excessive work must fail the budget")
	}
}

func TestReviewCheckHistoryBudget(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("POSE_REVIEW_CHECK_BENCH") != "1" {
		t.Skip("opt in on Linux with POSE_REVIEW_CHECK_BENCH=1")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pose")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/pose")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_DEFAULT_HASH", "sha1")
	t.Setenv("GIT_AUTHOR_DATE", "2026-08-03T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-08-03T00:00:00Z")
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	root := closeoutCLIFixture(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"},"review_bundles":true,"review_bundles_adopted_at":"2026-08-02"}`)
	withCommitIdentity(t, root)
	writeCloseoutCLIFile(t, root, "alpha.txt", "implementation\n")
	writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"proj.history"}`)
	writeCloseoutCLIFile(t, root, ".gitignore", ".pose/indexes/generations/\n")
	artifactGit(t, root, "add", ".")
	artifactGit(t, root, "commit", "-qm", "prepare review\n\nPOSE-Spec: alpha")
	for i := range 64 {
		slug := fmt.Sprintf("history-%02d", i)
		writeCloseoutCLIFile(t, root, ".pose/specs/"+slug+".md", fmt.Sprintf(
			"---\nslug: %s\nstatus: done\ncreated_at: 2026-08-02\ncompleted_at: 2026-08-03\n---\n# Spec: %s\n\n## 3. Technical Plan\n\n### Artifacts\n- created: %s.txt\n", slug, slug, slug))
		writeCloseoutCLIFile(t, root, slug+".txt", slug+"\n")
		artifactGit(t, root, "add", ".")
		artifactGit(t, root, "commit", "-qm", "fixture\n\nPOSE-Spec: "+slug)
	}
	if code, _, detail := runIndex(t, root); code != 0 {
		t.Fatalf("index: %s", detail)
	}

	trace := filepath.Join(tmp, "git-events")
	ctx, cancel := context.WithTimeout(t.Context(), reviewHistoryTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "review-check", "spec:alpha")
	cmd.Dir = root
	cmd.Env = []string{"HOME=" + tmp, "PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_TRACE2_EVENT=" + trace, "POSE_USAGE_SUPPRESS_CLI=1"}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("expected unapproved review in %s, got %v after %s: %s %s", reviewHistoryTimeout, err, elapsed, stdout.String(), stderr.String())
	}
	events, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	calls := bytes.Count(events, []byte(`"event":"start"`))
	t.Logf("review-check: %s, %d git processes", elapsed, calls)
	if !reviewHistoryWithinBudget(elapsed, calls) {
		t.Fatalf("expected 1..%d git processes within %s", reviewHistoryGitLimit, reviewHistoryTimeout)
	}
	// Only the read-view identity binds the temporary checkout. Keep the
	// actual scope digest, assurance, freshness and coverage in the golden.
	view := regexp.MustCompile(`(?m)^review[.]read_view=id:sha256:[a-f0-9]{64} `)
	got := "stdout\n" + view.ReplaceAllString(stdout.String(), "review.read_view=id:<checkout> ") + "stderr\n" + stderr.String()
	want, err := os.ReadFile("testdata/review-check-history.golden")
	if err != nil || got != string(want) {
		t.Fatalf("review-check golden mismatch (%v):\n%s", err, got)
	}
}
