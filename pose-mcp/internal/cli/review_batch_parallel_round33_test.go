package cli

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

// Batch round 33, N9: a group that ended while the last admission was saved
// leaves the saved running list before the pass waits again, so status does
// not show it running until another group ends.
func TestAnEndedGroupLeavesTheSavedRunningList(t *testing.T) {
	oldDispatch, oldHook := batchDispatchChild, batchAfterAdmissionSave
	t.Cleanup(func() { batchDispatchChild, batchAfterAdmissionSave = oldDispatch, oldHook })
	root, b, jobs := scheduleBatch(t, "g1", "g2")
	var seen []string
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		if args[3] == "g2" {
			dir, err := batchGitDir(root)
			if err == nil {
				if raw, err := os.ReadFile(batchRecordPath(dir, b.ID)); err == nil {
					var saved reviewBatch
					if json.Unmarshal(raw, &saved) == nil {
						seen = saved.Running
					}
				}
			}
		}
		return 0, `{"members":[]}`, ""
	}
	admissions := 0
	batchAfterAdmissionSave = func() {
		admissions++
		if admissions == 2 {
			// g1 ends while g2's admission is being saved.
			time.Sleep(150 * time.Millisecond)
		}
	}
	if _, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(seen, "g1") || !slices.Contains(seen, "g2") {
		t.Fatalf("N9: the saved running list while g2 ran is %v", seen)
	}
}
