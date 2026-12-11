package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 26, Cache11Ignore: the cache ignores itself, so the migration
// neither rewrites a project rule to a cache destination nor adds a cache
// spelling beside a rule no move carries.
func TestTheProjectIgnoreGainsNoCacheRule(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/bin/\n.pose/runtime-x/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, moves := range [][]LayoutMove{
		{{From: ".pose/runtime-x", To: ".pose/cache/runtime-x"}},
		nil,
	} {
		content, changed, err := planIgnoreRewrite(root, moves)
		if err != nil {
			t.Fatal(err)
		}
		if len(changed) != 0 || strings.Contains(string(content), ".pose/cache") {
			t.Fatalf("the project ignore gained a cache rule for %v: %v\n%s", moves, changed, content)
		}
	}
}
