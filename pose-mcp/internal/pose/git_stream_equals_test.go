package pose

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Batch round 24, N92: the expected bytes are compared as they stream, read
// no further than the file's length plus one byte; a far larger output is
// stopped, not held.
func TestStreamEqualsStopsAtTheFirstDifference(t *testing.T) {
	for _, tc := range []struct {
		script, want string
		same         bool
	}{
		{"printf 'abc'", "abc", true},
		{"printf 'ab'", "abc", false},
		{"printf 'abcd'", "abc", false},
		{"printf 'abx'", "abc", false},
	} {
		same, err := streamEquals(exec.Command("sh", "-c", tc.script), []byte(tc.want))
		if err != nil || same != tc.same {
			t.Fatalf("%s against %q: %v %v", tc.script, tc.want, same, err)
		}
	}
	start := time.Now()
	same, err := streamEquals(exec.Command("sh", "-c", "yes y | head -c 2000000000"), []byte("y\ny\n"))
	if err != nil || same {
		t.Fatalf("an endless output: %v %v", same, err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("the comparison read the whole output: %s", time.Since(start))
	}
}

// Batch round 26, Autocrlf11StreamError: a command that fails on its own
// after output that already differed is a snapshot failure naming its stderr's
// size, never its text (round 27, N12UnsafeDiagnostic),
// not an inequality; a command stopped by the closed output is not one.
func TestStreamEqualsReportsTheCommandsOwnFailure(t *testing.T) {
	same, err := streamEquals(exec.Command("sh", "-c", "printf 'abx'; sleep 0.2; echo conversion failed >&2; exit 128"), []byte("abc"))
	if same || !errors.Is(err, ErrGitUnknown) || !strings.Contains(err.Error(), "wrote 18 bytes to stderr") || strings.Contains(err.Error(), "conversion failed") {
		t.Fatalf("Autocrlf11StreamError: a failed conversion after differing output: %v %v", same, err)
	}
	if same, err := streamEquals(exec.Command("sh", "-c", "printf 'ab'; exit 3"), []byte("ab")); same || err == nil {
		t.Fatalf("Autocrlf11StreamError: a failed command with matching output: %v %v", same, err)
	}
}

// Batch round 27, N12Clock: a conversion that stalls before any output is
// killed at its deadline and is a failure, not a hang.
func TestAStalledConversionEndsAtItsDeadline(t *testing.T) {
	saved := materializedConversionTimeout
	t.Cleanup(func() { materializedConversionTimeout = saved })
	materializedConversionTimeout = 200 * time.Millisecond
	start := time.Now()
	_, err := streamEquals(exec.Command("sh", "-c", "exec sleep 30"), []byte("x"))
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("N12Clock: a stalled conversion was not ended: %v after %s", err, time.Since(start))
	}
}
