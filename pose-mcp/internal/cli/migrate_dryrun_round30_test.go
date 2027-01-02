package cli

import (
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 30, M13Footer: a clean preview does not advise an apply the
// build refuses.
func TestACleanPreviewDoesNotAdviseARefusedApply(t *testing.T) {
	t.Parallel()
	next := layoutPreviewNext(posemodel.LayoutPlan{Digest: "sha256:x"})
	if posemodel.LayoutV2ReadersReady() != strings.Contains(next, "--apply") {
		t.Fatalf("M13Footer: readers ready=%v, footer %q", posemodel.LayoutV2ReadersReady(), next)
	}
}
