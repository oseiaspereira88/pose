package cli

import (
	"strings"
	"testing"
)

// Batch round 24, prepares N604: what a batch keeps of a step's output is
// bounded, and a capture that outgrew the bound says so.
func TestABatchCaptureKeepsOnlyItsBound(t *testing.T) {
	t.Parallel()
	c := &batchCapture{limit: 8}
	for _, chunk := range []string{"12345", "6789", "abc"} {
		if n, err := c.Write([]byte(chunk)); err != nil || n != len(chunk) {
			t.Fatalf("a write past the bound failed the producer: %d %v", n, err)
		}
	}
	if c.String() != "12345678" || !c.truncated {
		t.Fatalf("the capture kept %q (truncated %v)", c.String(), c.truncated)
	}
	whole := &batchCapture{limit: 8}
	_, _ = whole.Write([]byte("12345678"))
	if whole.truncated {
		t.Fatal("output that fits the bound was reported as cut")
	}
	if !strings.HasPrefix(c.String(), "1234") {
		t.Fatal("the head of the output was not kept")
	}
}
