//go:build unix

package pose

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Batch round 27, N12WaitAfterMismatch: a conversion that differs and then
// stops writing without ending is killed after the grace; the mismatch
// stands.
func TestAMismatchDoesNotWaitOnASilentConversion(t *testing.T) {
	defer func(old time.Duration) { materializedMismatchGrace = old }(materializedMismatchGrace)
	materializedMismatchGrace = 200 * time.Millisecond
	cmd := exec.Command("sh", "-c", `printf x; exec >&-; sleep 30`)
	started := time.Now()
	same, err := streamEquals(cmd, []byte("y"))
	if same || err != nil {
		t.Fatalf("a mismatch was not reported as one: %v %v", same, err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("N12WaitAfterMismatch: the comparison waited %s on a silent conversion", elapsed)
	}
}

// Batch round 27, N12UnsafeDiagnostic: a failed conversion's error does not
// carry the conversion's stderr text.
func TestAFailedConversionKeepsItsStderrOut(t *testing.T) {
	cmd := exec.Command("sh", "-c", `echo filter-said-something-private >&2; exit 3`)
	_, err := streamEquals(cmd, []byte(""))
	if err == nil {
		t.Fatal("a failed conversion was not an error")
	}
	if strings.Contains(err.Error(), "filter-said-something-private") {
		t.Fatalf("N12UnsafeDiagnostic: the error carries the conversion's stderr: %v", err)
	}
	if !strings.Contains(err.Error(), "bytes to stderr") {
		t.Fatalf("the error does not say stderr was withheld: %v", err)
	}
}

// Batch round 28, Autocrlf13PipeJoin: a descendant that inherits the
// conversion's pipes holds neither the mismatch nor the stall past their
// bounds, and a genuine exit failure is kept when the grace elapses.
func TestADescendantHoldingThePipesDoesNotHoldTheComparison(t *testing.T) {
	defer func(grace, timeout time.Duration) {
		materializedMismatchGrace, materializedConversionTimeout = grace, timeout
	}(materializedMismatchGrace, materializedConversionTimeout)
	materializedMismatchGrace, materializedConversionTimeout = 200*time.Millisecond, 500*time.Millisecond
	for _, tc := range []struct {
		name, script string
		failure      bool
	}{
		{"a mismatch whose descendant holds stderr", `printf x; (sleep 30) & exit 0`, false},
		{"a failed mismatch whose descendant holds stderr", `printf x; (sleep 30) & exit 3`, true},
		{"a stall whose descendant holds stdout", `(sleep 30) & sleep 30`, true},
	} {
		started := time.Now()
		same, err := streamEquals(exec.Command("sh", "-c", tc.script), []byte("y"))
		if elapsed := time.Since(started); elapsed > 10*time.Second {
			t.Fatalf("Autocrlf13PipeJoin: %s held the comparison %s", tc.name, elapsed)
		}
		if same || (err != nil) != tc.failure {
			t.Fatalf("Autocrlf13PipeJoin: %s gave same=%v err=%v", tc.name, same, err)
		}
	}
}
