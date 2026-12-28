package index

import (
	"github.com/harne8/pose-mcp/internal/core"
	"testing"
)

func TestIndexSpecGraph(t *testing.T) {
	res := []string{"head"}
	in := SpecInput[string]{Slug: "sample", Status: "in-progress", Path: "spec.md", DependsOn: []string{"spec:b", "roadmap:m", "spec:a"}, Resolutions: res}
	g, ok := SpecGraph(".", "proj.index-build", []SpecInput[string]{in})
	if !ok {
		t.Fatal("valid graph rejected")
	}
	edges := g["edges"].([]map[string]string)
	node := g["specs"].(map[string]any)["sample"].(map[string]any)
	res[0] = "parent"
	if len(edges) != 2 || edges[0]["to"] != "spec:b" || edges[1]["to"] != "spec:a" || node["identity"].(core.ArtifactRef).Project != "proj.index-build" || node["dependency_resolutions"].([]string)[0] != "parent" {
		t.Fatal(g)
	}
	if dup, ok := SpecGraph(".", "proj.index-build", []SpecInput[string]{in, in}); ok || dup != nil {
		t.Fatal(dup)
	}
}
