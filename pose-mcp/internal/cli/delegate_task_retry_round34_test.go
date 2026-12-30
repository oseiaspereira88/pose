package cli

import (
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 34, reclaims C20: a continuation that fails before it
// launches gives its attempt's marker back, so a retry of the same resume
// starts and is recorded.
func TestAResumeThatNeverLaunchedCanBeRetried(t *testing.T) {
	root, _, prompt := taskInstance(t)
	if code, out, errOut := runPoseSplit(t, root, "delegate", "task", prompt, "--agent", "limited", "--label", "retry"); code == 0 {
		t.Fatalf("fixture: the limited task completed: %s %s", out, errOut)
	}
	runs, _ := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns()
	if len(runs) != 1 {
		t.Fatalf("runs: %v", runs)
	}
	missingTemp := filepath.Join(t.TempDir(), "missing")
	// Windows reads TMP or TEMP, not TMPDIR (batch round 37, reclaims
	// S13).
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, missingTemp)
	}
	if code, out, errOut := runPoseSplit(t, root, "delegate", "resume", runs[0].RunID, "--prompt", prompt); code == 0 {
		t.Fatalf("fixture: the continuation started without a temporary directory: %s %s", out, errOut)
	}
	// TMP and TEMP are restored with it, as Windows reads them (batch
	// round 38, reclaims W12).
	restored := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, restored)
	}
	_, out, errOut := runPoseSplit(t, root, "delegate", "resume", runs[0].RunID, "--prompt", prompt)
	if strings.Contains(out+errOut, "is active") {
		t.Fatalf("C20: the retry found the attempt still marked active: %s %s", out, errOut)
	}
	if after, _ := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns(); len(after) != 2 {
		t.Fatalf("C20: the retry recorded no run: %d runs (%s %s)", len(after), out, errOut)
	}
}
