package cli

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/testgit"
)

// Batch round 34, N4: when the corrected running list cannot be saved
// after a group ended during the next admission, that next group does not
// start and the failure is the pass's error.
func TestAFailedCorrectionSaveStopsAdmission(t *testing.T) {
	testgit.SkipUnlessModesBind(t)
	oldDispatch, oldHook := batchDispatchChild, batchAfterAdmissionSave
	t.Cleanup(func() { batchDispatchChild, batchAfterAdmissionSave = oldDispatch, oldHook })
	root, b, jobs := scheduleBatch(t, "g1", "g2")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	var dispatched []string
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		dispatched = append(dispatched, args[3])
		return 0, `{"members":[]}`, ""
	}
	admissions := 0
	batchAfterAdmissionSave = func() {
		admissions++
		if admissions == 2 {
			time.Sleep(150 * time.Millisecond)
			os.Chmod(dir, 0o555)
		}
	}
	_, err = dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err == nil || strings.Contains(strings.Join(dispatched, ","), "g2") {
		t.Fatalf("N4: after a failed correction save g2 ran %v (err %v)", dispatched, err)
	}
}

// Batch round 34, runs N2: a dispatch that ends while the review process
// it recorded still runs keeps its slot until that process ends. The shim
// confirms its cleanup as it ends, which a dead shim's release requires
// (batch round 35, runs Proof10).
func TestADispatchKeepsItsSlotWhileItsShimRuns(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("process liveness is read from /proc")
	}
	dir := t.TempDir()
	batchChildren.mu.Lock()
	saved := batchChildren.dir
	batchChildren.mu.Unlock()
	batchChildren.reset(dir)
	t.Cleanup(func() { batchChildren.reset(saved) })
	start := time.Now()
	code, _, errOut := batchChildStep("sh", dir, "-c", `st() { sed 's/.*) //' "/proc/$1/stat" | cut -d' ' -f20; }; sh -c 'sleep 0.6; echo "cleaned start=$(sed "s/.*) //" /proc/$$/stat | cut -d" " -f20)" > "$1/$$.cleaned"' sh "$1" & printf '{"pid":%d,"start":"%s","parent":%d,"shim":true}' $! "$(st $!)" $$ > "$1/$!.json"; exit 0`, "sh", dir)
	if code != 0 {
		t.Fatalf("fixture: %d %s", code, errOut)
	}
	if elapsed := time.Since(start); elapsed < 500*time.Millisecond {
		t.Fatalf("N2: the slot was released %v after the dispatch, with its shim still running", elapsed)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("N2: the ended shim's record stayed: %v", entries)
	}
}

// Batch round 34, N3: while a parallel pass settles its groups no approval
// closes: the closes run after the pass's records are committed, in group
// order.
func TestAParallelPassDefersItsCloses(t *testing.T) {
	t.Parallel()
	wt := newGitRepo(t)
	b := &reviewBatch{Scopes: []reviewBatchScope{{Slug: "alpha", State: batchApproved}}}
	b.deferCloses(true)
	s := b.scope("alpha")
	closeApproved(wt, s)
	if s.State != batchApproved || !strings.Contains(s.Reason, "once the pass's records are committed") {
		t.Fatalf("N3: a close ran while the pass settled: %+v", s)
	}
}
