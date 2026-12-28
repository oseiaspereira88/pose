package federation

import "github.com/harne8/pose-mcp/internal/core"

func MatchingTransferRefs(projectID string, refs []string, source core.ArtifactRef) []string {
	var out []string
	for _, raw := range refs {
		parsed, err := core.ParseArtifactRef(raw)
		if err != nil {
			continue
		}
		if parsed.Project == "" {
			parsed.Project = projectID
		}
		if parsed == source {
			out = append(out, raw)
		}
	}
	return out
}

func QualifyTransferredDependencies(dependencies []string, sourceProject string) []string {
	out := make([]string, 0, len(dependencies))
	for _, raw := range dependencies {
		ref, err := core.ParseArtifactRef(raw)
		if err != nil {
			out = append(out, raw)
			continue
		}
		if ref.Project == "" {
			ref.Project = sourceProject
		}
		out = append(out, ref.String())
	}
	return out
}
