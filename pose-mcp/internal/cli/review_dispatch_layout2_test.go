package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// On layout 2 the agent policy and the continuation ledger live elsewhere than
// their layout-1 names, which are then barrier files: a review is dispatched,
// says how it may continue, is resumed and is handed off there as on layout 1.
func TestReviewDispatchResumesAndHandsOffOnLayout2(t *testing.T) {
	t.Parallel()
	root := dispatchInstanceWith(t, func(root string, git func(args ...string) string) {
		for _, name := range []string{"policy", "review-profiles", "specs"} {
			to := filepath.Join(root, filepath.FromSlash(posemodel.InstanceSpellings(name)[1]))
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(root, ".pose", name), to); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"policy", "review-profiles", "specs", "review-continuations"} {
			writeCloseoutCLIFile(t, root, ".pose/"+name, "barrier\n")
		}
		writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":2,"project_id":"alpha","layout_version":2}`)
		git("add", "-A")
	})
	limited := posemodel.ReviewerAdapter{Command: []string{"sh", "-c", "printf 'session: fixture-private-session\\nreset: 2030-01-01T00:00:00Z\\n'; exit 75"}, Vendor: "fixture", Model: "fixture", MaxRunsPerBundle: 2,
		Limit: &posemodel.ReviewerLimit{ExitCodes: []int{75}, ResetPattern: `reset: (\S+)`}, Session: &posemodel.ReviewerSession{Pattern: `session: (\S+)`},
		Resume: &posemodel.ReviewerResume{Command: []string{"sh", "-c", `test "$1" = fixture-private-session || exit 2; printf 'decision: approved\n'`, "sh", "{session}"}}}
	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{"limited": limited, "other": {Command: []string{"sh", "-c", "printf 'decision: approved\\n'"}, Vendor: "other", Model: "fixture"}})
	for _, next := range [][]string{{"resume", "first"}, {"handoff", "second", "--to", "other"}} {
		label := next[1]
		code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "limited", "--label", label, "--reason", "fixture")
		if code != 1 || !strings.Contains(out, "delegate.status=interrupted") || strings.Contains(out, "not a directory") {
			t.Fatalf("%s: %d %s", label, code, out)
		}
		if code, out := runPose(t, root, append([]string{"delegate"}, next...)...); code != 0 || !strings.Contains(out, "delegate.status=completed") {
			t.Fatalf("%v: %d %s", next, code, out)
		}
	}
	if runs, lost, err := posemodel.ReviewRuns(posemodel.ProjectRead{Root: root}).ReadReviewRuns(""); err != nil || len(lost) != 0 || len(runs) != 4 {
		t.Fatalf("runs: %d %v %v", len(runs), lost, err)
	}
}
