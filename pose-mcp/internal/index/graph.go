package index

import "github.com/harne8/pose-mcp/internal/core"

// SpecInput keeps the renderer independent of the catalog and resolution types.
// Resolutions retains the original slice so publication can check a prior head.
type SpecInput[R any] struct {
	Slug, Status, Path string
	DependsOn          []string
	Priority           *int
	Resolutions        []R
}

// SpecGraph preserves catalog order for edges, including the original spelling
// of qualified references. Duplicate identities invalidate the entire graph.
func SpecGraph[R any](root, project string, specs []SpecInput[R]) (map[string]any, bool) {
	nodes := make(map[string]any, len(specs))
	edges := []map[string]string{}
	for _, spec := range specs {
		if _, exists := nodes[spec.Slug]; exists {
			return nil, false
		}
		identity, _ := core.ParseArtifactRef("spec:" + spec.Slug)
		identity.Project = project
		nodes[spec.Slug] = map[string]any{"identity": identity, "dependency_resolutions": spec.Resolutions, "status": spec.Status, "depends_on": spec.DependsOn, "priority": spec.Priority, "path": RelativePath(root, spec.Path)}
		for _, raw := range spec.DependsOn {
			if ref, err := core.ParseArtifactRef(raw); err == nil && ref.Kind == "spec" {
				edges = append(edges, map[string]string{"from": spec.Slug, "to": raw})
			}
		}
	}
	return map[string]any{"schemaVersion": 1, "specs": nodes, "edges": edges}, true
}
