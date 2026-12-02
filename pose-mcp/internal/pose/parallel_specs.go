package pose

import (
	"path"
	"sort"
	"strconv"
	"strings"
)

// SpecFootprint is what a spec is expected to touch, for deciding which specs
// can be implemented at once (spec pose-parallel-spec-execution).
type SpecFootprint struct {
	Slug string `json:"slug"`
	// Paths are the declared artifact paths; when a spec declares none, its
	// components stand for its footprint and ByArtifacts is false.
	Paths       []string `json:"paths,omitempty"`
	Components  []string `json:"components,omitempty"`
	ByArtifacts bool     `json:"by_artifacts"`
	DependsOn   []string `json:"depends_on,omitempty"`
	Priority    *int     `json:"priority,omitempty"`
	CreatedAt   string   `json:"created_at,omitempty"`
}

// ParallelSpecPlan groups specs into batches that may be implemented at the
// same time.
type ParallelSpecPlan struct {
	Max        int             `json:"max_parallel_specs"`
	Batches    [][]string      `json:"batches"`
	Footprints []SpecFootprint `json:"footprints"`
}

// ParallelSpecPlan plans the given specs, or every draft and ready spec when
// none is given, into batches of at most max specs (R2). Two specs share a
// batch only when neither depends on the other and their footprints do not
// overlap (R4); a spec waits for the batch after the one that holds a spec it
// depends on.
func (s Store) ParallelSpecPlan(slugs []string, max int) (ParallelSpecPlan, error) {
	if max < 1 {
		max = 1
	}
	var specs []Spec
	if len(slugs) == 0 {
		listed, err := s.ListSpecs("draft,ready", "")
		if err != nil {
			return ParallelSpecPlan{}, err
		}
		// A listing may not carry the body the artifacts are read from.
		for _, spec := range listed {
			slugs = append(slugs, spec.Slug)
		}
	}
	for _, slug := range slugs {
		spec, err := s.GetSpec(slug)
		if err != nil {
			return ParallelSpecPlan{}, err
		}
		specs = append(specs, *spec)
	}
	policy, _ := LoadArtifactPolicy(s.Root)
	footprints := make([]SpecFootprint, 0, len(specs))
	for _, spec := range specs {
		fp := SpecFootprint{Slug: spec.Slug, Components: spec.Components, DependsOn: spec.DependsOn, Priority: spec.Priority, CreatedAt: spec.CreatedAt}
		if claims, _, err := ParseArtifactClaims(spec, policy); err == nil {
			for _, claim := range claims {
				for _, p := range []string{claim.Path, claim.OldPath, claim.NewPath} {
					if p != "" {
						fp.Paths = append(fp.Paths, path.Clean(p))
					}
				}
			}
		}
		fp.ByArtifacts = len(fp.Paths) > 0
		sort.Strings(fp.Paths)
		footprints = append(footprints, fp)
	}
	sort.SliceStable(footprints, func(i, j int) bool {
		a, b := footprints[i], footprints[j]
		if pa, pb := priorityRank(a.Priority), priorityRank(b.Priority); pa != pb {
			return pa < pb
		}
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt < b.CreatedAt
		}
		return a.Slug < b.Slug
	})
	plan := ParallelSpecPlan{Max: max, Footprints: footprints, Batches: [][]string{}}
	placed := map[string]bool{}
	inPlan := map[string]bool{}
	for _, fp := range footprints {
		inPlan[fp.Slug] = true
	}
	remaining := append([]SpecFootprint(nil), footprints...)
	for len(remaining) > 0 {
		batch := []SpecFootprint{}
		next := []SpecFootprint{}
		for _, fp := range remaining {
			ready := len(batch) < max
			for _, dep := range fp.DependsOn {
				if inPlan[dep] && !placed[dep] {
					ready = false
				}
			}
			for _, member := range batch {
				if footprintsConflict(fp, member) {
					ready = false
				}
			}
			if ready {
				batch = append(batch, fp)
			} else {
				next = append(next, fp)
			}
		}
		if len(batch) == 0 {
			// A dependency cycle among the planned specs: place the first
			// alone so the plan always ends.
			batch, next = next[:1], next[1:]
		}
		names := []string{}
		for _, fp := range batch {
			names = append(names, fp.Slug)
			placed[fp.Slug] = true
		}
		plan.Batches = append(plan.Batches, names)
		remaining = next
	}
	return plan, nil
}

func priorityRank(p *int) int {
	if p == nil {
		return int(^uint(0) >> 1)
	}
	return *p
}

// footprintsConflict reports two specs that must not be implemented at once:
// one depends on the other, they declare overlapping paths, or either has no
// declared paths and they share a component (or either names none).
func footprintsConflict(a, b SpecFootprint) bool {
	for _, dep := range a.DependsOn {
		if dep == b.Slug {
			return true
		}
	}
	for _, dep := range b.DependsOn {
		if dep == a.Slug {
			return true
		}
	}
	if a.ByArtifacts && b.ByArtifacts {
		for _, pa := range a.Paths {
			for _, pb := range b.Paths {
				if pathsOverlap(pa, pb) {
					return true
				}
			}
		}
		return false
	}
	if len(a.Components) == 0 || len(b.Components) == 0 {
		return true
	}
	for _, ca := range a.Components {
		for _, cb := range b.Components {
			if ca == cb {
				return true
			}
		}
	}
	return false
}

func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// MaxParallelSpecs resolves work.max_parallel_specs, 1 when unreadable.
func MaxParallelSpecs(root string) int {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return 1
	}
	value, err := settings.Resolve(SettingMaxParallelSpecs)
	if err != nil {
		return 1
	}
	n, err := strconv.Atoi(value.Value)
	if err != nil || n < 1 {
		return 1
	}
	return n
}
