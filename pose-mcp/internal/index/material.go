package index

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
)

// SpecMaterial[R] is the dependency-resolution projection emitted
// for one spec by `pose index`.
type SpecMaterial[R any] struct {
	Slug                  string `json:"slug"`
	DependencyResolutions []R    `json:"dependency_resolutions"`
}

// RoadmapMaterial[A] is the acceptance projection emitted for one
// roadmap by `pose index`.
type RoadmapMaterial[A any] struct {
	Slug       string `json:"slug"`
	Acceptance A      `json:"acceptance"`
}

// Projection[R,A] contains only the federated semantic
// inputs represented in the generated indexes. It deliberately excludes
// unrelated foreign files and roots.
type Projection[R, A any] struct {
	SchemaVersion int                  `json:"schema_version"`
	Specs         []SpecMaterial[R]    `json:"specs"`
	Roadmaps      []RoadmapMaterial[A] `json:"roadmaps"`
}

// Material[S,M,R,A] carries both the semantic input projection and the
// source records used to build index outputs. The projection is shared by the
// builder and the generation binding so output bytes and their binding cannot
// be computed from separate, interleaved reads.
type Material[S, M, R, A any] struct {
	Projection                Projection[R, A]
	Specs                     []S
	Roadmaps                  []M
	SpecDependencyResolutions map[string][]R
	RoadmapAcceptances        map[string]A
	Projects                  []string
	ReferencedProjects        []string
	RequiresPrimaryRevision   bool
}

// Collector receives the operation's authorized sources. Semantic returns
// an independent projection and the referenced project for a resolution.
type Collector[S, M, R, A any] struct {
	Project           string
	Available         func(string) bool
	Specs             func() ([]S, error)
	Roadmaps          func() ([]M, error)
	SpecID            func(S) string
	RoadmapID         func(M) string
	Dependencies      func(S) []string
	Resolve           func(string) R
	Semantic          func(R) (R, string)
	Accept            func(string) (A, error)
	ProjectAcceptance func(A) A
	VisitProjects     func(A, func(string))
}

func (c Collector[S, M, R, A]) Collect() (Material[S, M, R, A], error) {
	specs, err := c.Specs()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Material[S, M, R, A]{}, fmt.Errorf("pose: listing specs for index material: %w", err)
	}
	roadmaps, err := c.Roadmaps()
	if err != nil {
		return Material[S, M, R, A]{}, fmt.Errorf("pose: listing roadmaps for index material: %w", err)
	}
	// Catalogue readers may return operation-owned slices also consumed by
	// other projections. Keep ordering local to this capture.
	specs = slices.Clone(specs)
	roadmaps = slices.Clone(roadmaps)
	sort.Slice(specs, func(i, j int) bool { return c.SpecID(specs[i]) < c.SpecID(specs[j]) })
	sort.Slice(roadmaps, func(i, j int) bool { return c.RoadmapID(roadmaps[i]) < c.RoadmapID(roadmaps[j]) })

	material := Material[S, M, R, A]{
		Specs:                     specs,
		Roadmaps:                  roadmaps,
		SpecDependencyResolutions: make(map[string][]R, len(specs)),
		RoadmapAcceptances:        make(map[string]A, len(roadmaps)),
		Projection: Projection[R, A]{
			SchemaVersion: 1,
			Specs:         make([]SpecMaterial[R], 0, len(specs)),
			Roadmaps:      make([]RoadmapMaterial[A], 0, len(roadmaps)),
		},
	}
	projects := ProjectSet{Local: c.Project, Available: c.Available}
	for _, spec := range specs {
		deps := c.Dependencies(spec)
		resolutions := make([]R, 0, len(deps))
		semanticResolutions := make([]R, 0, len(deps))
		for _, raw := range deps {
			resolution := c.Resolve(raw)
			resolutions = append(resolutions, resolution)
			semantic, owner := c.Semantic(resolution)
			semanticResolutions = append(semanticResolutions, semantic)
			projects.Add(owner)
		}
		material.SpecDependencyResolutions[c.SpecID(spec)] = resolutions
		material.Projection.Specs = append(material.Projection.Specs, SpecMaterial[R]{
			Slug: c.SpecID(spec), DependencyResolutions: semanticResolutions,
		})
	}
	for _, roadmap := range roadmaps {
		acceptance, err := c.Accept(c.RoadmapID(roadmap))
		if err != nil {
			return Material[S, M, R, A]{}, fmt.Errorf("pose: federated roadmap %s: %w", c.RoadmapID(roadmap), err)
		}
		material.RoadmapAcceptances[c.RoadmapID(roadmap)] = acceptance
		material.Projection.Roadmaps = append(material.Projection.Roadmaps, RoadmapMaterial[A]{
			Slug: c.RoadmapID(roadmap), Acceptance: c.ProjectAcceptance(acceptance),
		})
		c.VisitProjects(acceptance, projects.Add)
	}
	material.Projects, material.ReferencedProjects = projects.Sorted()
	return material, nil
}

func (p Projection[R, A]) Digest() (string, bool) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", false
	}
	return digest(raw), true
}
