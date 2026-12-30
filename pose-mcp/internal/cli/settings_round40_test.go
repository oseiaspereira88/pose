package cli

import (
	"os"
	"strings"
	"testing"
)

// Batch round 40, N120: the one-line description pose settings list shows,
// in text and JSON, stays as the spec fixed it; only the page summary says
// the same-process exception.
func TestTheListDescriptionOfAutoCleanupStays(t *testing.T) {
	t.Parallel()
	const listed = "proven only the directories whose recorded owner is gone, retention also"
	root := t.TempDir()
	for _, args := range [][]string{nil, {"--json"}} {
		code, out := runSettings(t, root, args...)
		if code != 0 || !strings.Contains(out, listed) || strings.Contains(out, "released by the collecting process") {
			t.Fatalf("N120: settings %v: %d %s", args, code, out)
		}
	}
	page, err := os.ReadFile("../../../docs-site/docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "or released by the collecting process itself, retention also") {
		t.Fatal("N120: the page summary lost the same-process exception")
	}
}
