package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 26, inventory N702: the scopes of one coordinator keep their
// operation values, a transcript's admission and verdict among them, in the
// coordinator's memo, so a value two scopes need is computed once, and every
// scope draws from the coordinator's one allowance.
func TestScopesOfOneCoordinatorShareTheOperationMemo(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	counts := countLedgerComputations(t)
	var budgets []*reviewInventoryBudget
	err := WithReviewCoordinator(WithReviewInventory(ProjectRead{Root: root}), func(shared ProjectRead) error {
		for i := 0; i < 2; i++ {
			if err := WithReviewScopeOperationView(shared, func(scope ProjectRead) error {
				budgets = append(budgets, reviewInventory(FilesOrNative(scope.FS), scope.capture.inventory))
				if _, err := operationScopedValue(FilesOrNative(scope.FS), "n702-probe\x00allowance", func() int { return 1 }); err != nil {
					return err
				}
				_, err := viewScopedValue(FilesOrNative(scope.FS), "n803-probe\x00verdict", func() int { return 1 })
				return err
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := counts()["n702-probe"]; n != 1 {
		t.Fatalf("N702: two scopes computed the same operation value %d times", n)
	}
	// Batch round 27, N803: a verdict is each scope's own, made from reads
	// its capture holds.
	if n := counts()["n803-probe"]; n != 2 {
		t.Fatalf("N803: a verdict made in one scope was served to another (%d computations)", n)
	}
	if len(budgets) != 2 || budgets[0] != budgets[1] {
		t.Fatal("N702: the scopes drew from different allowances")
	}
}

// Batch round 27, N803: two scopes of one coordinator each verify a
// transcript they both select, through their own view, and the transcript is
// charged to the shared allowance once.
func TestEachScopeVerifiesTheTranscriptItsConclusionRestsOn(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	body := []byte("transcript\n")
	sum := sha256.Sum256(body)
	runDir := filepath.Join(root, ".pose", "reviews", "runs", "r1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "transcript.log"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	run := ReviewRun{RunID: "r1", Scope: "spec:a", TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
	all := reviewRunsRead{runs: []ReviewRun{run}, witnessed: []ReviewRun{run}}
	counts := countLedgerComputations(t)
	var budgets []*reviewInventoryBudget
	err := WithReviewCoordinator(WithReviewInventory(ProjectRead{Root: root}), func(shared ProjectRead) error {
		for i := 0; i < 2; i++ {
			if err := WithReviewScopeOperationView(shared, func(scope ProjectRead) error {
				budgets = append(budgets, reviewInventory(FilesOrNative(scope.FS), scope.capture.inventory))
				lost, err := runTranscriptsFor(scope).reviewRunTranscriptLosses(all, func(ReviewRun) bool { return true })
				if err == nil && len(lost) != 0 {
					t.Errorf("control: %v", lost)
				}
				return err
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := counts()["review-run-transcript-verdict"]; n != 2 {
		t.Fatalf("N803: one scope's transcript verdict was served to another (%d verifications)", n)
	}
	if len(budgets) != 2 || budgets[0] != budgets[1] {
		t.Fatal("the scopes drew from different allowances")
	}
	if spent := reviewInventoryAllowance - budgets[0].remaining; spent != int64(len(body)) {
		t.Fatalf("the transcript was charged %d bytes, not once (%d)", spent, len(body))
	}
}
