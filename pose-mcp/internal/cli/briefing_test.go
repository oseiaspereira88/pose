package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBriefingCreate(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "templates")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	template, err := os.ReadFile("../../../.pose/governance/templates/knowledge.md")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "knowledge.md"), template, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	args := []string{"--type", "briefing", "pilot"}
	if cmdNewKnowledge(root, args, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	raw, err := os.ReadFile(strings.TrimSpace(out.String()))
	if err != nil || strings.Count(string(raw), "\n## ") != 5 || !strings.Contains(string(raw), "type: briefing") {
		t.Fatal(err, string(raw))
	}
	if cmdNewKnowledge(root, args, io.Discard, io.Discard) == 0 {
		t.Fatal("overwritten")
	}
	if cmdKnowledgeCheck(root, nil, &out, &out) != 0 {
		t.Fatal(out.String())
	}
}

func TestBriefingPromotion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	fm := map[string]string{"slug": "pilot", "promoted_to": "spec:a, roadmap:b, adr:choice.md"}
	check := func() int { return briefingLinks(root, []map[string]string{fm}, func(string, string) {}) }
	if check() == 0 {
		t.Fatal("missing links")
	}
	for _, pair := range [][2]string{{"specs/a.md", "a"}, {"roadmaps/b.md", "b"}, {"adr/choice.md", "choice"}} {
		path := filepath.Join(root, ".pose", pair[0])
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("---\nslug: "+pair[1]+"\norigin_briefing: knowledge:pilot\n---\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if check() == 0 {
		t.Fatal("missing decision maker")
	}
	fm["decided_by"] = "@maintainer"
	if check() != 0 {
		t.Fatal("reciprocal promotion")
	}
	fm["promoted_to"] = "spec:a"
	if check() == 0 {
		t.Fatal("orphan origin")
	}
}
