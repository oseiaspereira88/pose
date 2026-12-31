package pose

import (
	idx "github.com/harne8/pose-mcp/internal/index"

	fedcap "github.com/harne8/pose-mcp/internal/federation"

	"errors"
	"fmt"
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
func BuildIndexFederatedMaterialIn[S readInput](input S) (IndexFederatedMaterial, error) {
	store := projectRead(input)
	resolver := ArtifactResolver{}
	project := store.Federation.ProjectID
	if store.Federation.Resolver != nil {
		resolver = *store.Federation.Resolver
		if resolver.Roots == nil {
			return IndexFederatedMaterial{}, errors.New("pose: authorized project roots are unavailable for index material")
		}
	} else {
		var err error
		resolver, project, err = EnvironmentArtifactResolverIn(FilesOrNative(store.FS), store.Root, "")
		if err != nil {
			return IndexFederatedMaterial{}, fmt.Errorf("pose: index material resolver: %w", err)
		}
	}
	if project == "" {
		var found, ambiguous, overflow bool
		project, found, ambiguous, overflow = uniqueProjectIDForRootIn(FilesOrNative(store.FS), resolver.Roots, store.Root, resolver.Authorize)
		if overflow {
			return IndexFederatedMaterial{}, errors.New("pose: index material root identity exceeds the authorized-root snapshot budget")
		}
		if ambiguous {
			return IndexFederatedMaterial{}, errors.New("pose: index material root has multiple authorized project identities")
		}
		if !found {
			project = DefaultProjectIDIn(FilesOrNative(store.FS), store.Root)
			if ValidateSlug(project) != nil || resolver.Authorize != nil && !resolver.Authorize(project) {
				return IndexFederatedMaterial{}, errors.New("pose: index material project identity is not authorized")
			}
			bound, err := resolver.Roots.StoreFor(project)
			if err != nil || !sameProjectRoot(FilesOrNative(store.FS), bound.Root, store.Root) {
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
		Roadmaps:     Roadmaps(store.Root, store.FS).List,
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
			return indexAcceptanceFor(store).FederatedRoadmapAcceptance(project, slug, resolver)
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
	material.RequiresPrimaryRevision = indexMaterialRequiresPrimaryRevision(store.Root, FilesOrNative(store.FS), resolver, project, material)
	return material, nil
}

// A local dependency contributes source status only. Consulting its receipt
// would read the index whose inputs this collector is computing.
func indexAcceptanceFor(store ProjectRead) AcceptanceReader {
	reader := AcceptanceFor(store)
	reader.indexMaterial = true
	return reader
}

func indexMaterialRequiresPrimaryRevision(root string, files Files, resolver ArtifactResolver, localProject string, material IndexFederatedMaterial) bool {
	return fedcap.RequiresPrimaryRevision(material.RoadmapAcceptances, localProject, root, func() bool { return hasGitMetadataIn(files, root) }, func(id string) (string, error) {
		foreign, err := resolver.Roots.StoreFor(id)
		if err != nil {
			return "", err
		}
		return foreign.Root, nil
	}, files.EvalSymlinks)
}

// IndexFederatedMaterialDigest returns the stable semantic digest bound to an
// index generation. The digest does not include root paths or unrelated files.
func IndexFederatedMaterialDigest(material IndexFederatedMaterialProjection) (string, bool) {
	return material.Digest()
}
