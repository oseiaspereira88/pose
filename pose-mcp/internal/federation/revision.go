package federation

import (
	"path/filepath"
	"strings"
)

// RequiresPrimaryRevision distinguishes standalone foreign projects from
// sources checked into the primary repository. A resolved root whose
// location cannot be established must still bind the primary revision.
func RequiresPrimaryRevision(reports map[string]FederatedRoadmapAcceptanceReport, localProject, root string, hasGit func() bool, resolve, realPath func(string) (string, error)) bool {

	for _, report := range reports {
		for _, dependency := range report.Manifest.Dependencies {
			if dependency.Identity.Project == localProject && dependency.SourceDigest != "" {
				// Roadmap acceptance proves the local artifact against its
				// committed revision; a worktree-only answer is not enough.
				return true
			}
			if dependency.Identity.Project == "" || dependency.Identity.Project == localProject || dependency.SourceDigest == "" || dependency.SourceRevision == "" || !hasGit() {
				continue
			}
			foreign, err := resolve(dependency.Identity.Project)
			if err != nil {
				continue
			}
			localReal, localErr := realPath(root)
			foreignReal, foreignErr := realPath(foreign)
			if localErr != nil || foreignErr != nil {
				return true
			}
			relative, err := filepath.Rel(localReal, foreignReal)
			if err != nil {
				return true
			}
			inside := relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
			if inside {
				return true
			}
		}
	}
	return false
}
