package cli

import (
	"testing"

	valcap "github.com/harne8/pose-mcp/internal/validate"
)

// Batch round 32, Prefix4: a directory named with a space keeps its own
// cache key; only Git's line terminator is stripped.
func TestASpacedPrefixKeepsItsOwnKey(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]string{" /\n": " ", "\n": "", "sub/dir/\n": "sub/dir", "a b /\n": "a b ", "x/\r\n": "x"} {
		if got := valcap.PrefixKey([]byte(out)); got != want {
			t.Errorf("Prefix4: %q gave %q, want %q", out, got, want)
		}
	}
}
