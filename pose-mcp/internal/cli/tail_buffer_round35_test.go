package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"strings"
	"testing"
)

// Batch round 35, operator Tail8: a trim that cuts a URL's scheme drops the
// incomplete token, so its credentials never reach the report.
func TestATrimmedTailDropsItsCutToken(t *testing.T) {
	t.Parallel()
	tail := &valcap.TailBuffer{Capacity: 40}
	tail.Write([]byte("fatal: could not read https://user:secret-token@example.invalid/repo.git\nnext line\n"))
	got := scrubGitDiagnostic(tail.String())
	if strings.Contains(got, "secret-token") {
		t.Fatalf("Tail8: credentials survived a trim: %q", got)
	}
	if !strings.Contains(got, "next line") {
		t.Fatalf("the rest of the tail was lost: %q", got)
	}
}
