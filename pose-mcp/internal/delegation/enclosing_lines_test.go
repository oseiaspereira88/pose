package delegation

import "testing"

// Batch round 15, codex-limit-reset N11: a span ending with its line's
// newline does not take in the following line.
func TestASpanEndingAtANewlineStaysOnItsLine(t *testing.T) {
	text := "usage limit reached\ntry again at 12:06 PM\n"
	if got := enclosingLines(text, 0, len("usage limit reached\n")); got != "usage limit reached" {
		t.Fatalf("enclosing lines = %q", got)
	}
	if got := enclosingLines(text, 0, 5); got != "usage limit reached" {
		t.Fatalf("enclosing lines of an inner span = %q", got)
	}
}
