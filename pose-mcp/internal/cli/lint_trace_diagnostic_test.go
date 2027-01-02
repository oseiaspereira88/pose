package cli

import (
	"strings"
	"testing"
)

// Batch review round 3 of pose-ready-check-refuses-duplicate-trace, B1: a
// malformed trace bullet reaches the finding bounded and without control
// characters, with the parser's reason and requirement first.
func TestATraceDiagnosticIsBoundedAndSafe(t *testing.T) {
	t.Parallel()
	msg := "R1: invalid disposition \"x\x1b[2J" + strings.Repeat("y", 5000) + "\""
	got := boundedLintDiagnostic(msg)
	if strings.ContainsRune(got, 0x1b) || len([]rune(got)) > 301 || !strings.HasPrefix(got, "R1: invalid disposition") {
		t.Fatalf("diagnostic: %q", got)
	}
}
