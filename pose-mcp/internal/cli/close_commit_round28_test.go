package cli

import (
	"os/exec"
	"strings"
	"testing"
)

// Batch round 28, Close9GitDiagnostics: the Git output a close keeps for a
// failure is bounded, whatever a hook prints.
func TestACloseKeepsABoundedGitDiagnostic(t *testing.T) {
	t.Parallel()
	out, err := closeGitOutput(exec.Command("sh", "-c", `i=0; while [ $i -lt 20000 ]; do printf 'hook noise line\n'; i=$((i+1)); done; printf 'the last line'; exit 1`))
	if err == nil {
		t.Fatal("the failure was lost")
	}
	if len(out) > closeGitDiagnosticBytes+8 || !strings.HasSuffix(out, "the last line") {
		t.Fatalf("Close9GitDiagnostics: %d bytes kept, tail %q", len(out), out[max(0, len(out)-20):])
	}
}
