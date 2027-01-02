package cli

import (
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, N9Args: an empty --plan-digest is refused, alone, repeated
// or on a preview.
func TestAnEmptyPlanDigestIsRefused(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{
		{"migrate", "layout", "--apply", "--plan-digest", ""},
		{"migrate", "layout", "--apply", "--plan-digest", "", "--plan-digest", "sha256:x"},
		{"migrate", "layout", "--dry-run", "--plan-digest", ""},
		// Batch round 28, N11DigestFlagValue: an option token is no digest.
		{"migrate", "layout", "--apply", "--plan-digest", "--dry-run"},
	} {
		if code, _, _ := runPoseSplit(t, root, args...); code != 2 {
			t.Fatalf("%q was not refused as usage: %d", args, code)
		}
	}
}

// Batch round 27, N10-PreviewResumeAdvice: the preview's footer resumes a
// pending checkpoint with its own digest and does not advise applying a plan
// with conflicts.
func TestThePreviewFooterNamesWhatCanBeApplied(t *testing.T) {
	t.Parallel()
	pending := layoutPreviewNext(posemodel.LayoutPlan{Digest: "sha256:new", PendingCheckpoint: "sha256:saved", Conflicts: []string{"checkpoint: …"}})
	if !strings.Contains(pending, "--plan-digest sha256:saved") || strings.Contains(pending, "sha256:new") {
		t.Fatalf("N10-PreviewResumeAdvice: %s", pending)
	}
	if got := layoutPreviewNext(posemodel.LayoutPlan{Digest: "sha256:new", Conflicts: []string{"x"}}); strings.Contains(got, "--apply") {
		t.Fatalf("N10-PreviewResumeAdvice: a conflicting plan is advised to apply: %s", got)
	}
	// A clean plan is advised to apply only where this build applies it
	// (batch round 30, M13Footer).
	if got := layoutPreviewNext(posemodel.LayoutPlan{Digest: "sha256:new"}); posemodel.LayoutV2ReadersReady() && !strings.Contains(got, "--plan-digest sha256:new") {
		t.Fatalf("a clean plan is not advised to apply: %s", got)
	}
}
