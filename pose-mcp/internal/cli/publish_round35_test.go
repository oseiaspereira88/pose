package cli

import (
	"strings"
	"testing"
)

// Batch round 35, operator Last8: a log longer than the diagnostic's size
// cut keeps its final error.
func TestALongLogKeepsItsFinalError(t *testing.T) {
	t.Parallel()
	out := strings.Repeat("progress line that says nothing much\n", 200) + "FATAL: the final error\n"
	if text := publishFailureText("validate", 1, out); !strings.Contains(text, "FATAL: the final error") {
		t.Fatalf("Last8: the final error is lost:\n%s", text)
	}
}
