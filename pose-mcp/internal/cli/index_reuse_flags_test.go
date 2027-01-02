package cli

import (
	"bytes"
	"testing"
)

// --no-reuse and --verify hold the
// bypass the collector reads, and a plain run does not.
func TestIndexFlagsReachTheReuseBypass(t *testing.T) {
	saved := indexAfterFlags
	t.Cleanup(func() { indexAfterFlags = saved })
	for _, flags := range [][]string{{"--no-reuse"}, {"--verify"}, nil} {
		held := false
		indexAfterFlags = func() { held = patchDigestReuseDisabled.Load() }
		var out, errOut bytes.Buffer
		cmdIndex(t.TempDir(), flags, &out, &errOut)
		if held != (flags != nil) {
			t.Fatalf("pose index %v: bypass=%v", flags, held)
		}
	}
}
