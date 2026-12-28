package pose

import (
	idx "github.com/harne8/pose-mcp/internal/index"

	fedcap "github.com/harne8/pose-mcp/internal/federation"

	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// IndexFederatedSpecMaterial is the dependency-resolution projection emitted
// for one spec by `pose index`.
type IndexFederatedSpecMaterial struct {
	Slug                  string               `json:"slug"`
	DependencyResolutions []ArtifactResolution `json:"dependency_resolutions"`
}

// IndexFederatedRoadmapMaterial is the acceptance projection emitted for one
// roadmap by `pose index`.
type IndexFederatedRoadmapMaterial struct {
	Slug       string                           `json:"slug"`
	Acceptance FederatedRoadmapAcceptanceReport `json:"acceptance"`
}

// IndexFederatedMaterialProjection contains only the federated semantic
// inputs represented in the generated indexes. It deliberately excludes
// unrelated foreign files and roots.
type IndexFederatedMaterialProjection struct {
	SchemaVersion int                             `json:"schema_version"`
	Specs         []IndexFederatedSpecMaterial    `json:"specs"`
	Roadmaps      []IndexFederatedRoadmapMaterial `json:"roadmaps"`
}

// IndexFederatedMaterial carries both the semantic input projection and the
// source records used to build index outputs. The projection is shared by the
// builder and the generation binding so output bytes and their binding cannot
// be computed from separate, interleaved reads.
type IndexFederatedMaterial struct {
	Projection                IndexFederatedMaterialProjection
	Specs                     []Spec
	Roadmaps                  []Roadmap
	SpecDependencyResolutions map[string][]ArtifactResolution
	RoadmapAcceptances        map[string]FederatedRoadmapAcceptanceReport
	Projects                  []string
	ReferencedProjects        []string
	RequiresPrimaryRevision   bool
}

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
	specs, err := Specs(store).List("", "")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return IndexFederatedMaterial{}, fmt.Errorf("pose: listing specs for index material: %w", err)
	}
	roadmaps, err := Roadmaps(store).List()
	if err != nil {
		return IndexFederatedMaterial{}, fmt.Errorf("pose: listing roadmaps for index material: %w", err)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Slug < specs[j].Slug })
	sort.Slice(roadmaps, func(i, j int) bool { return roadmaps[i].Slug < roadmaps[j].Slug })

	material := IndexFederatedMaterial{
		Specs:                     specs,
		Roadmaps:                  roadmaps,
		SpecDependencyResolutions: make(map[string][]ArtifactResolution, len(specs)),
		RoadmapAcceptances:        make(map[string]FederatedRoadmapAcceptanceReport, len(roadmaps)),
		Projection: IndexFederatedMaterialProjection{
			SchemaVersion: 1,
			Specs:         make([]IndexFederatedSpecMaterial, 0, len(specs)),
			Roadmaps:      make([]IndexFederatedRoadmapMaterial, 0, len(roadmaps)),
		},
	}
	projects := idx.ProjectSet{Local: project, Available: func(id string) bool {
		if resolver.Authorize != nil && !resolver.Authorize(id) {
			return false
		}
		_, err := resolver.Roots.StoreFor(id)
		return err == nil
	}}
	for _, spec := range specs {
		resolutions := make([]ArtifactResolution, 0, len(spec.DependsOn))
		semanticResolutions := make([]ArtifactResolution, 0, len(spec.DependsOn))
		for _, raw := range spec.DependsOn {
			resolution := resolver.Resolve(project, raw)
			resolutions = append(resolutions, resolution)
			semanticResolution := resolution
			// Same-project resolution revisions describe repository HEAD, while
			// the identity, state, status, digest and dependency edges below carry
			// the semantic result. Keep local unrelated commits out of the index
			// binding; the generated output still preserves the observed revision.
			if semanticResolution.Identity.Project == project {
				semanticResolution.Revision = ""
			}
			semanticResolutions = append(semanticResolutions, semanticResolution)
			projects.Add(resolution.Identity.Project)
		}
		material.SpecDependencyResolutions[spec.Slug] = resolutions
		material.Projection.Specs = append(material.Projection.Specs, IndexFederatedSpecMaterial{
			Slug: spec.Slug, DependencyResolutions: semanticResolutions,
		})
	}
	for _, roadmap := range roadmaps {
		acceptance, err := store.FederatedRoadmapAcceptance(project, roadmap.Slug, resolver)
		if err != nil {
			return IndexFederatedMaterial{}, fmt.Errorf("pose: federated roadmap %s: %w", roadmap.Slug, err)
		}
		material.RoadmapAcceptances[roadmap.Slug] = acceptance
		material.Projection.Roadmaps = append(material.Projection.Roadmaps, IndexFederatedRoadmapMaterial{
			Slug: roadmap.Slug, Acceptance: fedcap.IndexAcceptance(project, acceptance),
		})
		for _, dependency := range acceptance.Manifest.Dependencies {
			projects.Add(dependency.Identity.Project)
		}
	}
	material.Projects, material.ReferencedProjects = projects.Sorted()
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
	raw, err := json.Marshal(material)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), true
}
