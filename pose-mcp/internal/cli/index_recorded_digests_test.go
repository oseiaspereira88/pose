package cli

import (
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
)

// Batch round 24, R8Comparison: a show/2 set whose comparison failed is
// reported as an unverified warning of the result, not only as a hint.
func TestAnUnverifiedLegacyDigestIsAWarningOfTheResult(t *testing.T) {
	t.Parallel()
	var hints []string
	warnings := map[string]string{}
	reportPatchRenderingDrift([]string{"alpha\x00object missing", "beta"}, func(h string) { hints = append(hints, h) }, func(f cliout.Finding) { warnings[f.Code] = f.Message })
	if len(hints) != 2 || !strings.Contains(warnings["patch-rendering-unverified"], "alpha") || !strings.Contains(warnings["patch-rendering-drift"], "beta") {
		t.Fatalf("R8Comparison: hints %v, warnings %v", hints, warnings)
	}
}
