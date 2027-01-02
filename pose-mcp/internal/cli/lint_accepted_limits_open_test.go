package cli

import (
	"strings"
	"testing"
)

// Batch round 29, N12History: a spec in progress whose accepted limit is not
// written as `- L<N>: ...` is flagged by the plain lint, since the review
// would not see the limit; a closed spec is not judged again. The plain
// lint stays advisory: it warns and keeps its exit (batch round 30, N8).
func TestThePlainLintRefusesAnUnsealableLimit(t *testing.T) {
	t.Parallel()
	open := strings.Replace(tracedDoneSpec, "status: done", "status: in-progress", 1)
	open = strings.Replace(open, "## 6. Validation", "### Accepted limits\n- L-named: The rehearsal is not green. Accepted because nothing regresses.\n\n## 6. Validation", 1)
	if !strings.Contains(open, "L-named") || !strings.Contains(open, "in-progress") {
		t.Fatal("the fixture was not built")
	}
	rc, output := lintFixture(t, open)
	if rc != 0 || !strings.Contains(output, "the review does not see this limit") {
		t.Fatalf("an unsealable limit passed the plain lint: rc=%d %s", rc, output)
	}
	fixed := strings.Replace(open, "- L-named:", "- L1:", 1)
	if rc, output := lintFixture(t, fixed); strings.Contains(output, "the review does not see this limit") {
		t.Fatalf("a well-formed limit was refused: rc=%d %s", rc, output)
	}
}
