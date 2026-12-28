package pose

import (
	idx "github.com/harne8/pose-mcp/internal/index"

	fedcap "github.com/harne8/pose-mcp/internal/federation"

	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type IndexFederatedSpecMaterial = idx.SpecMaterial[ArtifactResolution]
type IndexFederatedRoadmapMaterial = idx.RoadmapMaterial[FederatedRoadmapAcceptanceReport]
type IndexFederatedMaterialProjection = idx.Projection[ArtifactResolution, FederatedRoadmapAcceptanceReport]
type IndexFederatedMaterial = idx.Material[Spec, Roadmap, ArtifactResolution, FederatedRoadmapAcceptanceReport]

// BuildIndexFederatedMaterialIn returns the specs, roadmaps, semantic
// projections and exact foreign projects whose contents were resolved. The
// Store must carry the operation's authorized resolver when one has already
// been established; it is reused unchanged except for the captured Files the
// operation view supplies.
func BuildIndexFederatedMaterialIn(store Store) (IndexFederatedMaterial, error) {
	store.indexMaterial = true
	resolver := ArtifactResolver{}
	project := store.FederatedProjectID
	if store.FederatedResolver != nil {
		resolver = *store.FederatedResolver
		if resolver.Roots == nil {
			return IndexFederatedMaterial{}, errors.New("pose: authorized project roots are unavailable for index material")
		}
	} else {
		var err error
		resolver, project, err = EnvironmentArtifactResolverIn(store.fsys(), store.Root, "")
		if err != nil {
			return IndexFederatedMaterial{}, fmt.Errorf("pose: index material resolver: %w", err)
		}
	}
	if project == "" {
		var found, ambiguous, overflow bool
		project, found, ambiguous, overflow = uniqueProjectIDForRootIn(store.fsys(), resolver.Roots, store.Root, resolver.Authorize)
		if overflow {
			return IndexFederatedMaterial{}, errors.New("pose: index material root identity exceeds the authorized-root snapshot budget")
		}
		if ambiguous {
			return IndexFederatedMaterial{}, errors.New("pose: index material root has multiple authorized project identities")
		}
		if !found {
			project = DefaultProjectIDIn(store.fsys(), store.Root)
			if ValidateSlug(project) != nil || resolver.Authorize != nil && !resolver.Authorize(project) {
				return IndexFederatedMaterial{}, errors.New("pose: index material project identity is not authorized")
			}
			bound, err := resolver.Roots.StoreFor(project)
			if err != nil || !sameProjectRoot(store.fsys(), bound.Root, store.Root) {
				return IndexFederatedMaterial{}, errors.New("pose: index material root is outside the authorized project registry")
			}
		}
	}
	if ValidateSlug(project) != nil {
		return IndexFederatedMaterial{}, errors.New("pose: index material project identity is unavailable")
	}

	// Fresh for this build, never inherited from an earlier advisory operation.
	resolver = resolver.WithSpecSnapshots()
	store = resolver.withSpecSnapshot(project, store)
	collector := idx.Collector[Spec, Roadmap, ArtifactResolution, FederatedRoadmapAcceptanceReport]{
		Project: project, Available: func(id string) bool {
			if resolver.Authorize != nil && !resolver.Authorize(id) {
				return false
			}
			_, err := resolver.Roots.StoreFor(id)
			return err == nil
		},
		Specs:        func() ([]Spec, error) { return Specs(store).List("", "") },
		Roadmaps:     Roadmaps(store).List,
		SpecID:       func(sp Spec) string { return sp.Slug },
		RoadmapID:    func(rm Roadmap) string { return rm.Slug },
		Dependencies: func(sp Spec) []string { return sp.DependsOn },
		Resolve:      func(raw string) ArtifactResolution { return resolver.Resolve(project, raw) },
		Semantic: func(resolution ArtifactResolution) (ArtifactResolution, string) {
			if resolution.Identity.Project == project {
				resolution.Revision = ""
			}
			return resolution, resolution.Identity.Project
		},
		Accept: func(slug string) (FederatedRoadmapAcceptanceReport, error) {
			return store.FederatedRoadmapAcceptance(project, slug, resolver)
		},
		ProjectAcceptance: func(a FederatedRoadmapAcceptanceReport) FederatedRoadmapAcceptanceReport {
			return fedcap.IndexAcceptance(project, a)
		},
		VisitProjects: func(a FederatedRoadmapAcceptanceReport, add func(string)) {
			for _, dep := range a.Manifest.Dependencies {
				add(dep.Identity.Project)
			}
		},
	}
	material, err := collector.Collect()
	if err != nil {
		return IndexFederatedMaterial{}, err
	}
	material.RequiresPrimaryRevision = indexMaterialRequiresPrimaryRevision(store, resolver, project, material)
	return material, nil
}

func indexMaterialRequiresPrimaryRevision(store Store, resolver ArtifactResolver, localProject string, material IndexFederatedMaterial) bool {
	files := store.fsys()
	for _, report := range material.RoadmapAcceptances {
		for _, dependency := range report.Manifest.Dependencies {
			if dependency.Identity.Project == localProject && dependency.SourceDigest != "" {
				// Roadmap acceptance proves the local artifact against its
				// committed revision; a worktree-only answer is not enough.
				return true
			}
			if dependency.Identity.Project == "" || dependency.Identity.Project == localProject || dependency.SourceDigest == "" || dependency.SourceRevision == "" || !hasGitMetadataIn(files, store.Root) {
				continue
			}
			foreign, err := resolver.Roots.StoreFor(dependency.Identity.Project)
			if err != nil {
				continue
			}
			localReal, localErr := files.EvalSymlinks(store.Root)
			foreignReal, foreignErr := files.EvalSymlinks(foreign.Root)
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

// IndexFederatedMaterialDigest returns the stable semantic digest bound to an
// index generation. The digest does not include root paths or unrelated files.
func IndexFederatedMaterialDigest(material IndexFederatedMaterialProjection) (string, bool) {
	return material.Digest()
}
