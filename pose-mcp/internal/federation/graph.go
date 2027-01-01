package federation

import (
	"github.com/harne8/pose-mcp/internal/core"
)

// Resolution is where a reference leads and what was read there.
type Resolution struct {
	Identity          core.ArtifactRef
	Status            string
	Revision, Digest  string
	Resolved          bool
	State             string
	Dependencies      []core.ArtifactRef
	CanonicalIdentity *core.ArtifactRef
	RedirectCrossings int
}

func ValidateGraph(project, raw string, limit int, resolve func(string, string) Resolution, unknown func(string, string)) string {

	// Local dependency edges retain the legacy 64-depth/256-node bounds.
	// B34's additional depth bound counts project crossings, not local edges.
	// Keep suffix heights so a shared DAG node reached by a longer path cannot
	// bypass either depth bound, without resolving its dependencies again.
	type height struct{ depth, federated int }
	visiting, visited := map[string]bool{}, map[string]height{}
	nodes := 0
	var visit func(string, string, int, int) string
	visit = func(project, raw string, depth, federatedDepth int) string {
		ref, err := core.ParseArtifactRef(raw)
		if err != nil {
			return "invalid-artifact-reference"
		}
		if ref.Project == "" {
			ref.Project = project
		}
		if ref.Project != project {
			federatedDepth++
		}
		key := ref.String()
		if visiting[key] {
			return "dependency-cycle"
		}
		suffix, seen := visited[key]
		if depth+suffix.depth > 64 ||
			limit > 0 && federatedDepth+suffix.federated > limit ||
			!seen && nodes >= 256 {
			unknown(ref.Project, "artifact dependency graph exceeded its depth or node budget")
			return "resolution-limit"
		}
		if seen {
			return ""
		}
		nodes++
		resolved := resolve(project, raw)
		if !resolved.Resolved {
			return resolved.State
		}
		// The memo is relative to the requested identity, excluding only the
		// caller's entry crossing. Its own redirect cost belongs in every hit.
		suffix.federated = resolved.RedirectCrossings
		federatedDepth += resolved.RedirectCrossings
		if limit > 0 && federatedDepth > limit {
			unknown(ref.Project, "artifact dependency graph exceeded its federated depth budget")
			return "resolution-limit"
		}
		dependencyProject := ref.Project
		if resolved.CanonicalIdentity != nil {
			dependencyProject = resolved.CanonicalIdentity.Project
		}
		visiting[key] = true
		for _, dep := range resolved.Dependencies {
			if reason := visit(dependencyProject, dep.String(), depth+1, federatedDepth); reason != "" {
				return reason
			}
			child := visited[dep.String()]
			if child.depth+1 > suffix.depth {
				suffix.depth = child.depth + 1
			}
			crossing := 0
			if dep.Project != dependencyProject {
				crossing = 1
			}
			if cost := resolved.RedirectCrossings + crossing + child.federated; cost > suffix.federated {
				suffix.federated = cost
			}
		}
		delete(visiting, key)
		visited[key] = suffix
		return ""
	}
	return visit(project, raw, 0, 0)
}
