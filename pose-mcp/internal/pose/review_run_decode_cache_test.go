package pose

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func decodeCacheRun(id, status string) []byte {
	return []byte(`{"schema_version":1,"run_id":"` + id + `","bundle_id":"rvb-1","scope":"spec:a","status":"` + status + `","started_at":"2026-12-16T00:00:00Z","ended_at":"2026-12-16T00:01:00Z","batch_touched":["a.go"]}`)
}

// TestARunRecordIsDecodedOncePerProcess covers spec
// pose-review-runs-are-decoded-once-per-process R1: identical bytes under the
// same name find the kept decoding; other bytes, or another name, are
// decoded for themselves; a caller's run shares nothing with the kept one.
func TestARunRecordIsDecodedOncePerProcess(t *testing.T) {
	raw := decodeCacheRun("rrn-decode-once", "completed")
	first := decodeReviewRunRecord("rrn-decode-once.json", raw, "")
	again := decodeReviewRunRecord("rrn-decode-once.json", append([]byte(nil), raw...), digestBytes(raw))
	if first != again {
		t.Fatal("R1: identical bytes were decoded again")
	}
	if first.laxErr != nil || first.lax.RunID != "rrn-decode-once" {
		t.Fatalf("R1: the record: %v", first.laxErr)
	}
	// A rewritten record is decoded for itself and judged on its bytes.
	rewritten := decodeReviewRunRecord("rrn-decode-once.json", decodeCacheRun("rrn-decode-once", "unknown"), "")
	if rewritten == first || rewritten.validateErr == nil || !strings.Contains(rewritten.validateErr.Error(), "status") {
		t.Fatal("R1: a rewritten record took the kept decoding")
	}
	// The name is part of what is judged.
	if other := decodeReviewRunRecord("rrn-other.json", raw, ""); other == first || other.validateErr == nil || !strings.Contains(other.validateErr.Error(), "not named after") {
		t.Fatal("R1: a record under another name took the kept decoding")
	}
	// A caller's run is its own.
	run := first.laxRun()
	run.BatchTouched[0] = "changed.go"
	run.Status = "failed"
	if next := first.laxRun(); next.BatchTouched[0] != "a.go" || next.Status != "completed" {
		t.Fatalf("R1: a caller changed the kept run: %+v", next)
	}
	strict, err := first.strictRun(raw)
	if err != nil || strict.RunID != "rrn-decode-once" {
		t.Fatalf("R1: strict decoding: %v", err)
	}
	strict.BatchTouched[0] = "x"
	if again, _ := first.strictRun(raw); again.BatchTouched[0] != "a.go" {
		t.Fatal("R1: a caller changed the kept strict run")
	}
	// Strict decoding still refuses what lax decoding accepts.
	extra := append(decodeCacheRun("rrn-decode-extra", "completed")[:0:0], bytes.Replace(decodeCacheRun("rrn-decode-extra", "completed"), []byte(`{`), []byte(`{"unknown_field":1,`), 1)...)
	loose := decodeReviewRunRecord("rrn-decode-extra.json", extra, "")
	if loose.laxErr != nil {
		t.Fatalf("R1: lax decoding: %v", loose.laxErr)
	}
	if _, err := loose.strictRun(extra); err == nil {
		t.Fatal("R1: strict decoding accepted an unknown field")
	}
}

// TestAReadIsSizedOnceAndStillReadToItsEnd covers R3: the buffer starts at
// the file's size, yet a file that grows, a size that lies, a reader that
// returns a byte at a time and the limit all give what io.ReadAll gives.
func TestAReadIsSizedOnceAndStillReadToItsEnd(t *testing.T) {
	content := []byte(strings.Repeat("0123456789", 1000))
	for _, hint := range []int64{-1, 0, 10, int64(len(content)), int64(len(content)) * 3} {
		got, err := readAllSized(iotest.OneByteReader(bytes.NewReader(content)), hint, 1<<20)
		if err != nil || !bytes.Equal(got, content) {
			t.Fatalf("R3: hint %d: %d bytes, %v", hint, len(got), err)
		}
	}
	// The first buffer is at most the bound; the limit itself is the
	// reader's, as readLimited sets it.
	got, err := readAllSized(io.LimitReader(bytes.NewReader(content), 100), int64(len(content)), 100)
	if err != nil || len(got) != 100 {
		t.Fatalf("R3: a limited read: %d %v", len(got), err)
	}
	failing := io.MultiReader(bytes.NewReader(content[:5]), iotest.ErrReader(io.ErrUnexpectedEOF))
	if _, err := readAllSized(failing, 5, 1<<20); err != io.ErrUnexpectedEOF {
		t.Fatalf("R3: a read error was lost: %v", err)
	}
	// Through readLimited, a file is read whole and past its limit refused.
	path := filepath.Join(t.TempDir(), "f")
	os.WriteFile(path, content, 0o644)
	f, _ := os.Open(path)
	defer f.Close()
	if raw, err := readLimited(f, int64(len(content))); err != nil || !bytes.Equal(raw, content) {
		t.Fatalf("R3: readLimited: %d %v", len(raw), err)
	}
	g, _ := os.Open(path)
	defer g.Close()
	if _, err := readLimited(g, int64(len(content))-1); err != errGovernanceReadViewBudget {
		t.Fatalf("R3: a file past the limit was read: %v", err)
	}
	if statSize(f) != int64(len(content)) || statSize(bytes.NewReader(content)) != -1 {
		t.Fatal("R3: the size hint")
	}
}
