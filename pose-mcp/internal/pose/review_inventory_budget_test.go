package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-inventory-reads-share-one-allowance R2, R4: under a budget that
// holds the inventory once, a second reader of the same operation is served
// from the memo and finds nothing missing; the sum charged never passes the
// limit.
func TestASecondInventoryReaderOfTheOperationIsNotChargedAgain(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	probe := newReviewInventoryBudget(reviewLedgerReadBudget)
	if _, err := reviewRunLedgerFindings(runTranscriptsFor(s).reviewRunLedgerFindingsMatching, "", probe); err != nil {
		t.Fatal(err)
	}
	once := reviewLedgerReadBudget - probe.remaining
	if once <= 0 {
		t.Fatal("fixture: the ledger read charged nothing")
	}
	s.capture.inventory = newReviewInventoryBudget(once)
	for reader := 1; reader <= 2; reader++ {
		findings, err := reviewRunLedgerFindings(runTranscriptsFor(s).reviewRunLedgerFindingsMatching, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if joined := strings.Join(findings, ";"); strings.Contains(joined, "read budget") {
			t.Fatalf("R2: reader %d of the operation was charged again: %s", reader, joined)
		}
	}
	if s.capture.inventory.remaining < 0 {
		t.Fatalf("R4: the operation charged %d bytes past its limit", -s.capture.inventory.remaining)
	}
	// R3: past the budget the reader reports the typed sentinel.
	s.capture.inventory = newReviewInventoryBudget(1)
	findings, _ := reviewRunLedgerFindings(runTranscriptsFor(s).reviewRunLedgerFindingsMatching, "", nil)
	if !strings.Contains(strings.Join(findings, ";"), errReviewLedgerBudget.Error()) {
		t.Fatalf("R3: an exhausted budget was not reported with the sentinel: %v", findings)
	}

}

// R1, R2: the ledger sweep charges a transcript to the operation's one
// transcript budget, the scope reads' too, and only once in the operation.
func TestTheSweepSharesTheOperationTranscriptBudget(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	run := attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	if run.TranscriptPath == "" {
		t.Skip("fixture: the run has no transcript")
	}
	var left []int64
	err := WithReviewOperationView(s, func(op ProjectRead) {
		for i := 0; i < 2; i++ {
			if _, err := reviewRunLedgerFindings(runTranscriptsFor(op).reviewRunLedgerFindingsMatching, "", nil); err != nil {
				t.Fatal(err)
			}
			budget, err := operationTranscriptBudget(FilesOrNative(op.FS), op.capture.inventory)
			if err != nil {
				t.Fatal(err)
			}
			left = append(left, budget.allowance.remaining)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if left[0] >= reviewInventoryAllowance {
		t.Fatalf("R1: the sweep did not charge the operation's allowance: %d", left[0])
	}
	if left[1] != left[0] {
		t.Fatalf("R2: the second sweep charged again: %d then %d", left[0], left[1])
	}
}

// Verdict N18: a directory listing the replayer retains is charged to its
// budget like a file's bytes.
func TestAReplayedDirectoryListingIsCharged(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.json", "b.json", "c.json"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := NewReadClosureReplayer(root)
	defer r.Close()
	before := r.budget
	if got := r.replay(ReadClosureItem{Kind: "directory", Path: root}); got == readClosureUnreplayable || got == "error" {
		t.Fatalf("control: %q", got)
	}
	if r.budget >= before {
		t.Fatal("N18: a directory listing was retained without a charge")
	}
	r.budget = 1
	if got := r.replay(ReadClosureItem{Kind: "directory", Path: root}); got != readClosureBudgetSpent {
		t.Fatalf("N18: a listing past the budget was replayed: %q", got)
	}
}

// R2 through the operation's read view: its FileInfo carries a copy of the
// stat, and a second read of the same record must still hit the memo.
func TestTheReadViewServesASecondReadFromTheMemo(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	var first, second int64
	if err := WithReviewOperationView(s, func(shared ProjectRead) {
		budget := reviewInventory(FilesOrNative(shared.FS), shared.capture.inventory)
		start := budget.remaining
		if _, err := reviewRunLedgerFindings(runTranscriptsFor(shared).reviewRunLedgerFindingsMatching, "", nil); err != nil {
			t.Fatal(err)
		}
		first = start - budget.remaining
		start = budget.remaining
		if _, err := reviewRunLedgerFindings(runTranscriptsFor(shared).reviewRunLedgerFindingsMatching, "", nil); err != nil {
			t.Fatal(err)
		}
		second = start - budget.remaining
	}); err != nil {
		t.Fatal(err)
	}
	if first <= 0 || second != 0 {
		t.Fatalf("R2: the first read charged %d, the second %d (want 0)", first, second)
	}
}

// Batch round 23, Allowance4Aggregate and Allowance4Test (R1, R4): the JSON
// records and the transcripts of one operation draw from one counter. With
// exactly what they need together nothing is refused; one byte less refuses
// a read, and the counter never goes below zero.
func TestJSONAndTranscriptReadsShareOneAllowance(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	run := attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	if run.TranscriptPath == "" {
		t.Fatal("fixture: the run has no transcript")
	}
	info, err := os.Stat(filepath.Join(s.Root, filepath.FromSlash(run.TranscriptPath)))
	if err != nil || info.Size() == 0 {
		t.Fatalf("fixture: transcript %v", err)
	}
	refused := func(findings []string) bool {
		joined := strings.Join(findings, ";")
		return strings.Contains(joined, errReviewLedgerBudget.Error()) || strings.Contains(joined, transcriptBudgetSpent) ||
			strings.Contains(joined, "review inventory allowance being spent")
	}
	measure := func(limit int64) (spent int64, findings []string, left int64) {
		if err := WithReviewOperationView(s, func(op ProjectRead) {
			budget := reviewInventory(FilesOrNative(op.FS), op.capture.inventory)
			budget.mu.Lock()
			budget.remaining = limit
			budget.mu.Unlock()
			other := op
			other.capture.inventory = nil
			nextView := WithReviewInventory(other)
			if again := reviewInventory(FilesOrNative(nextView.FS), nextView.capture.inventory); again != budget {
				t.Fatal("R1: a second coordinator of the operation made its own allowance")
			}
			found, err := reviewRunLedgerFindings(runTranscriptsFor(op).reviewRunLedgerFindingsMatching, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			findings = found
			left = budget.remaining
			spent = limit - left
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	need, findings, _ := measure(reviewInventoryAllowance)
	if refused(findings) {
		t.Fatalf("control: the full allowance refused: %v", findings)
	}
	if need <= info.Size() {
		t.Fatalf("R1: the operation charged %d bytes, not the JSON records and the %d transcript bytes together", need, info.Size())
	}
	if _, findings, left := measure(need); refused(findings) || left != 0 {
		t.Fatalf("R4: exactly the bytes needed refused a read or left %d: %v", left, findings)
	}
	if _, findings, left := measure(need - 1); !refused(findings) || left < 0 {
		t.Fatalf("R4: one byte short was not refused (left %d): %v", left, findings)
	}
}
