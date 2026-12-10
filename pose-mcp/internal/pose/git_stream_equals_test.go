package pose

import (
	"os/exec"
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
