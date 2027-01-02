package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisionLinks(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "project")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	c := &nativeChecker{root: root, stdout: &out}
	rms := map[string]checkRoadmap{"road": {slug: "road", front: "flow"}}
	c.checkVision(rms)
	if c.errors != 1 {
		t.Fatal("missing front", out.String())
	}
	data := `{"schema_version":1,"fronts":[{"id":"flow","owner":"team","outcome":"shorter waits","roadmaps":["road"],"evidence":[{"observation":"one day","source":"knowledge:flow"}]}]}`
	for i, raw := range []string{data, strings.Replace(data, "knowledge:flow", "", 1), strings.Replace(data, `"flow"`, `"other"`, 1)} {
		if err := os.WriteFile(filepath.Join(dir, "vision.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		c.errors = 0
		c.checkVision(rms)
		if (i == 0) != (c.errors == 0) {
			t.Fatal(i, out.String())
		}
	}
}
func TestVisionRecord(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	c := &nativeChecker{root: "../../..", stdout: &out}
	doc, err := readVision(c.fsys(), c.root)
	if err != nil || len(doc.Fronts) == 0 || len(doc.Fronts[0].Evidence) == 0 {
		t.Fatal(doc, err)
	}
	if doc.Fronts[0].Evidence[0].Source == "" {
		t.Fatal("source missing")
	}
}
