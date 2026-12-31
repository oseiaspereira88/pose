package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 28, N905: one allowance bounds the actual mixed read total of
// an operation. JSON records, a transcript verified by two consumers and a
// replay confirmed once are admitted once per object, so the allowance that
// covers the unique bytes exactly gives the control's results; one byte
// less stops the last read as a spent allowance, the earlier results
// unchanged.
func TestOneAllowanceBoundsTheMixedReadTotal(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) string {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	record := write(".pose/reviews/runs/r1.json", `{"run_id":"r1"}`)
	transcript := "the transcript of the run\n"
	write(".pose/reviews/runs/r1/transcript.log", transcript)
	replayed := write("lib/input.go", "package lib\n")
	sum := sha256.Sum256([]byte(transcript))
	run := ReviewRun{RunID: "r1", Scope: "spec:a", TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
	unique := int64(len(`{"run_id":"r1"}`) + len(transcript) + len("package lib\n"))
	closure := ReadClosure{Items: []ReadClosureItem{{Kind: "file", Path: replayed, Digest: readClosureFileDigest([]byte("package lib\n"), nil)}}}

	operate := func(limit int64) (jsonErr error, transcriptWhy string, replayErr error, left int64) {
		budget := newReviewInventoryBudget(limit)
		store := ProjectRead{Root: root, capture: readCapture{inventory: budget}}
		for i := 0; i < 2; i++ {
			if _, err := budget.read(NativeFiles(), record, func() ([]byte, error) { return os.ReadFile(record) }); err != nil {
				jsonErr = err
			}
		}
		ledger, _ := operationTranscriptBudget(FilesOrNative(store.FS), store.capture.inventory)
		for i := 0; i < 2; i++ {
			if why := ledger.charge(NativeFiles(), run.RunID, filepath.Join(root, filepath.FromSlash(run.TranscriptPath))); why != "" {
				transcriptWhy = why
				continue
			}
			if why := runTranscriptsFor(store).reviewRunTranscriptIntact(run); why != "" {
				transcriptWhy = why
			}
		}
		first := ReadClosures(store).NewInventoryReadClosureReplayer(root)
		defer first.Close()
		replayErr = first.Verify(closure)
		if replayErr == nil {
			confirm := ReadClosures(store).NewInventoryReadClosureReplayer(root).ConfirmationOf(first)
			defer confirm.Close()
			replayErr = confirm.Verify(closure)
		}
		budget.mu.Lock()
		left = budget.remaining
		budget.mu.Unlock()
		return
	}
	jsonErr, why, replayErr, left := operate(unique)
	if jsonErr != nil || why != "" || replayErr != nil || left != 0 {
		t.Fatalf("N905: an allowance of exactly the unique bytes: %v %q %v, %d left", jsonErr, why, replayErr, left)
	}
	jsonErr, why, replayErr, _ = operate(unique - 1)
	if jsonErr != nil || why != "" || !errors.Is(replayErr, ErrReadClosureAllowanceSpent) {
		t.Fatalf("N905: one byte less: %v %q %v", jsonErr, why, replayErr)
	}
}

// Batch round 28, N906: a memo hit binds the memoized bytes to the
// consuming view's capture, so its audit confirms the content it used.
func TestAMemoHitIsCapturedByTheConsumingView(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record.json")
	if err := os.WriteFile(path, []byte(`{"x":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	budget := newReviewInventoryBudget(1 << 20)
	if _, err := budget.read(NativeFiles(), path, func() ([]byte, error) { return os.ReadFile(path) }); err != nil {
		t.Fatal(err)
	}
	base, view := beginGovernanceReadView(ProjectRead{Root: root})
	files := FilesOrNative(view.bindProducer(base, "n906-consumer").FS)
	raw, err := budget.read(files, path, func() ([]byte, error) { t.Fatal("the memo was missed"); return nil, nil })
	if err != nil || string(raw) != `{"x":1}` {
		t.Fatalf("the memo hit: %q %v", raw, err)
	}
	view.mu.Lock()
	captured := view.files[view.pathKey(path)]
	view.mu.Unlock()
	// The capture is the consumer's own producer, the one its stat was
	// routed under (batch round 30, N1102).
	if captured == nil || string(captured.bytes) != `{"x":1}` || !captured.producers["n906-consumer"] {
		t.Fatalf("N906/N1102: the consuming view did not capture the memoized content under the consumer: %+v", captured)
	}
}
