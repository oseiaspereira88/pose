package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFollowupRoutingCLI(t *testing.T) {
	root := p01Fixture(t)
	raw := "---\nslug: origin\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [spawned: missing] @id(one) verify\n- [duplicate: gone] @id(two) verify\n- [covered: finished] @id(three) verify\n- [open] remains (owner:@a crit:low review:2026-02-29)\n"
	const path = ".pose/specs/origin/spec.md"
	writeCloseoutCLIFile(t, root, path, raw)
	writeCloseoutCLIFile(t, root, ".pose/specs/2026-10-03-gone.md", "---\nslug: gone\nstatus: abandoned\n---\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/finished/spec.md", "---\nslug: finished\nstatus: done\n---\n### Follow-up evidence\n- addresses: spec:origin#three TestCache\n")
	writeCloseoutCLIFile(t, root, "cache_test.go", "package cache\nfunc TestCache(t *testing.T){}\n")
	doc := followupsJSON(t, root)
	b, _ := json.Marshal(doc)
	if len(doc["routing_candidates"].([]any)) != 2 || doc["open"] != float64(3) || !strings.Contains(string(b), "invalid review date") {
		t.Fatal(string(b))
	}
	data, _ := json.Marshal(followupsJSON(t, root, "--candidates"))
	for _, term := range []string{"spec:origin#one", "spec:origin#two", "abandoned", "missing"} {
		if !strings.Contains(string(data), term) {
			t.Fatal(string(data))
		}
	}
	got, err := os.ReadFile(filepath.Join(root, path))
	if err != nil || string(got) != raw {
		t.Fatal(err, string(got))
	}
}
