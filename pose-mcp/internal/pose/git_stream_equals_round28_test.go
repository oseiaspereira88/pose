package pose

import (
	"os/exec"
	"strings"
	"testing"
)

// Batch round 28, Autocrlf13StderrCount and Autocrlf13Exit141: the count is
// every byte the conversion wrote to stderr, and an exit 141 that came with
// a reason, after output that already differed, is the conversion's own
// failure, not the closed pipe.
func TestAnExplicitExit141IsAFailureWithItsFullCount(t *testing.T) {
	script := "printf 'abx'; sleep 0.2; head -c 5000 /dev/zero | tr '\\0' e >&2; exit 141"
	same, err := streamEquals(exec.Command("sh", "-c", script), []byte("abc"))
	if same || err == nil {
		t.Fatalf("Autocrlf13Exit141: an explicit 141 with a reason was taken for the closed pipe: %v %v", same, err)
	}
	if !strings.Contains(err.Error(), "wrote 5000 bytes") {
		t.Fatalf("Autocrlf13StderrCount: %v", err)
	}
	// A 141 with nothing on stderr is still the stop a closed output causes.
	if same, err := streamEquals(exec.Command("sh", "-c", "printf 'abx'; sleep 0.2; exit 141"), []byte("abc")); same || err != nil {
		t.Fatalf("a silent 141 after a mismatch: %v %v", same, err)
	}
}
