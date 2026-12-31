package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// Round 20 closeout: the transcripts of the ledger outgrew the read view's
// retained-bytes budget. Through a read view over the disk a transcript is
// verified by streaming its bytes into the digest, not by retaining them,
// and the view still observes its metadata.
func TestATranscriptIsVerifiedWithoutRetainingItsBytes(t *testing.T) {
	root := t.TempDir()
	body := []byte("a transcript longer than the budget\n")
	sum := sha256.Sum256(body)
	run := ReviewRun{TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
	dir := filepath.Join(root, ".pose", "reviews", "runs", "r1")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "transcript.log"), body, 0o644)
	saved := governanceReadViewMaxInputBytes
	governanceReadViewMaxInputBytes = 8
	defer func() { governanceReadViewMaxInputBytes = saved }()
	view := newGovernanceReadView(root, NativeFiles())
	store := ProjectRead{Root: root, FS: view.filesFor("transcripts")}
	if problem := runTranscriptsFor(store).checkReviewRunTranscript(run); problem != "" {
		t.Fatalf("a transcript larger than the retained budget was not verified: %s", problem)
	}
	os.WriteFile(filepath.Join(dir, "transcript.log"), []byte("edited\n"), 0o644)
	if problem := runTranscriptsFor((ProjectRead{Root: root, FS: newGovernanceReadView(root, NativeFiles()).filesFor("transcripts")})).checkReviewRunTranscript(run); problem == "" {
		t.Fatal("an edited transcript was verified")
	}
}
