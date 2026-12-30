package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, N901 and N902: a transcript verified once in an operation
// is not read again by a later consumer of the same object, standalone
// history included, while a second root holding the same run with another
// transcript is verified on its own file.
func TestATranscriptObjectIsReadOncePerOperation(t *testing.T) {
	write := func(root string, body []byte) ReviewRun {
		t.Helper()
		sum := sha256.Sum256(body)
		dir := filepath.Join(root, ".pose", "reviews", "runs", "r1")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transcript.log"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		return ReviewRun{RunID: "r1", Scope: "spec:a", TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
	}
	first, second := t.TempDir(), t.TempDir()
	run := write(first, []byte("first transcript\n"))
	write(second, []byte("another transcript\n"))
	store := WithReviewInventory(ProjectRead{Root: first})
	before := transcriptVerificationReads.Load()
	for i := 0; i < 2; i++ {
		if why := runTranscriptsFor(store).reviewRunTranscriptIntact(run); why != "" {
			t.Fatalf("control: %s", why)
		}
	}
	if n := transcriptVerificationReads.Load() - before; n != 1 {
		t.Fatalf("N901: the same transcript object was read %d times", n)
	}
	// The second root shares the allowance and the ledger, and holds the
	// same run with another transcript: it is read, and it does not match.
	other := ProjectRead{Root: second, capture: readCapture{inventory: store.capture.inventory}}
	if why := runTranscriptsFor(other).reviewRunTranscriptIntact(run); why == "" {
		t.Fatal("N902: the second root inherited the first root's verification")
	}
	ledger, _ := operationTranscriptBudget(FilesOrNative(store.FS), store.capture.inventory)
	a := ledger.charge(NativeFiles(), "r1", filepath.Join(first, ".pose/reviews/runs/r1/transcript.log"))
	spent := store.capture.inventory.remaining
	b := ledger.charge(NativeFiles(), "r1", filepath.Join(second, ".pose/reviews/runs/r1/transcript.log"))
	if a != "" || b != "" || store.capture.inventory.remaining >= spent {
		t.Fatalf("N902: the second root's transcript was not admitted on its own: %q %q", a, b)
	}
}

func TestRunTranscriptsRefuseConflictingRelocation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := []byte("valid original")
	if err := os.WriteFile(filepath.Join(root, "original"), body, 0600); err != nil {
		t.Fatal(err)
	}
	reader := runTranscripts{root: root, files: NativeFiles(), resolve: func(path string) (string, error) {
		if path != "original" {
			t.Fatal(path)
		}
		return "", os.ErrPermission
	}}
	sum := sha256.Sum256(body)
	why := reader.checkReviewRunTranscript(ReviewRun{TranscriptPath: "original", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])})
	if !strings.Contains(why, os.ErrPermission.Error()) {
		t.Fatal(why)
	}
}
