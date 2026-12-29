package pose

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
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
	// Unresolved are the prerequisites the planner cannot resolve here (a
	// malformed reference, another project's spec, a roadmap or milestone):
	// they block the spec rather than being dropped (batch review F1).
	Unresolved []string `json:"unresolved,omitempty"`
	Priority   *int     `json:"priority,omitempty"`
	CreatedAt  string   `json:"created_at,omitempty"`
	// Unreadable says why the declared artifacts could not be read; such a
	// footprint conflicts with every other.
	Unreadable string `json:"unreadable,omitempty"`
}

// ParallelSpecPlan groups specs into batches that may be implemented at the
// same time.
type ParallelSpecPlan struct {
	Max        int             `json:"max_parallel_specs"`
	Batches    [][]string      `json:"batches"`
	Footprints []SpecFootprint `json:"footprints"`
	// Blocked are the selected specs that wait for a prerequisite outside
	// the plan that is not done, with that prerequisite (batch review F2).
	Blocked map[string][]string `json:"blocked,omitempty"`
	// Cycles names the specs placed alone because their dependencies form a
	// cycle the plan cannot order (batch review F12).
	Cycles []string `json:"cycles,omitempty"`
	// MaxSource says where Max came from (batch review round 6, F10).
	MaxSource string `json:"max_source,omitempty"`
}

// localSpecDependencies reads depends_on with the shared reference grammar:
// a bare slug, spec:<slug> or xref:<this project>/spec:<slug> name a local
// spec; other references are not local prerequisites (batch review F1).
func localSpecDependencies(deps []string, local string) ([]string, []string) {
	out, unresolved := []string{}, []string{}
	for _, dep := range deps {
		ref, err := ParseArtifactRef(strings.TrimSpace(dep))
		if err != nil || ref.Kind != "spec" || ref.Project != "" && ref.Project != local {
			unresolved = append(unresolved, boundedPlanText(dep))
			continue
		}
		out = append(out, ref.Slug)
	}
	return uniqueSorted(out), uniqueSorted(unresolved)
}

// boundedPlanText is a declaration's text as a plan shows it: one line, at
// most 120 bytes.
func boundedPlanText(s string) string {
	// Control characters are escaped, so a reference cannot rewrite the
	// terminal it is shown on (batch review round 6, F11).
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// canonicalArtifactPath is the identity of an artifact path across the
// accepted instance-layout spellings (batch review F2).
func canonicalArtifactPath(p string) string {
	return LayoutV1Path(path.Clean(p))
}

// ParallelSpecPlan plans the given specs, or every draft and ready spec when
// none is given, into batches of at most max specs (R2). Two specs share a
// batch only when neither depends on the other and their footprints do not
// overlap (R4); a spec waits for the batch after the one that holds a spec it
// depends on, and a spec whose prerequisite outside the plan is not done is
// blocked, never scheduled.
func (s Store) ParallelSpecPlan(slugs []string, max int) (ParallelSpecPlan, error) {
	if max < 1 {
		max = 1
	}
	var specs []Spec
	// One catalogue observation selects the specs and gives every status;
	// a second one after the reads proves nothing changed in between
	// (batch review F6).
	statuses, err := specDependencyReaderFor(s).specStatuses()
	if err != nil {
		return ParallelSpecPlan{}, err
	}
	if len(slugs) == 0 {
		for slug, status := range statuses {
			if status == "draft" || status == "ready" {
				slugs = append(slugs, slug)
			}
		}
		sort.Strings(slugs)
	}
	// A slug selected twice is planned once (batch review F5).
	seen := map[string]bool{}
	for _, slug := range slugs {
		if seen[slug] {
			continue
		}
		seen[slug] = true
		spec, err := Specs(s).Get(slug)
		if err != nil {
			return ParallelSpecPlan{}, err
		}
		// Finished work is not planned (batch review F7).
		if spec.Status == "done" || spec.Status == "abandoned" || spec.Status == "superseded" {
			return ParallelSpecPlan{}, fmt.Errorf("pose: %s is %s; only open specs are planned", slug, spec.Status)
		}
		if spec.Status != statuses[slug] {
			return ParallelSpecPlan{}, fmt.Errorf("pose: the spec catalogue changed while it was planned; plan again")
		}
		specs = append(specs, *spec)
	}
	policy, err := LoadArtifactPolicy(s.Root)
	if err != nil {
		return ParallelSpecPlan{}, fmt.Errorf("pose: the artifact policy cannot be read: %w", err)
	}
	local, _ := ResolveDefaultProjectID(s.Root)
	if after, err := specDependencyReaderFor(s).specStatuses(); err != nil {
		return ParallelSpecPlan{}, err
	} else if !sameStatuses(statuses, after) {
		return ParallelSpecPlan{}, fmt.Errorf("pose: the spec catalogue changed while it was planned; plan again")
	}
	footprints := make([]SpecFootprint, 0, len(specs))
	for _, spec := range specs {
		deps, unresolved := localSpecDependencies(spec.DependsOn, local)
		fp := SpecFootprint{Slug: spec.Slug, Components: spec.Components, DependsOn: deps, Unresolved: unresolved, Priority: spec.Priority, CreatedAt: spec.CreatedAt}
		// A declaration that cannot be read is no footprint at all: the spec
		// conflicts with every other (batch review F3).
		claims, _, err := ParseArtifactClaims(spec, policy)
		if err != nil {
			// Named, never echoed: the declaration can hold anything
			// (batch review F5).
			fp.Unreadable = "the ### Artifacts section of " + spec.Slug + " cannot be read; lint-spec names the line"
		}
		for _, claim := range claims {
			for _, p := range []string{claim.Path, claim.OldPath, claim.NewPath} {
				if p != "" {
					fp.Paths = append(fp.Paths, canonicalArtifactPath(p))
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
	inPlan := map[string]bool{}
	for _, fp := range footprints {
		inPlan[fp.Slug] = true
	}
	// A prerequisite outside the plan that is not done blocks its
	// dependents, and so does a blocked prerequisite inside it.
	blocked := map[string][]string{}
	for changed := true; changed; {
		changed = false
		for _, fp := range footprints {
			for _, dep := range fp.Unresolved {
				reason := "unresolved prerequisite " + dep
				if !slicesContain(blocked[fp.Slug], reason) {
					blocked[fp.Slug] = append(blocked[fp.Slug], reason)
					changed = true
				}
			}
			for _, dep := range fp.DependsOn {
				reason := ""
				switch {
				case !inPlan[dep] && statuses[dep] != "done":
					reason = dep
				case inPlan[dep] && len(blocked[dep]) > 0:
					reason = dep
				}
				if reason != "" && !slicesContain(blocked[fp.Slug], reason) {
					blocked[fp.Slug] = append(blocked[fp.Slug], reason)
					changed = true
				}
			}
		}
	}
	if len(blocked) > 0 {
		plan.Blocked = blocked
	}
	placed := map[string]bool{}
	remaining := []SpecFootprint{}
	for _, fp := range footprints {
		if len(blocked[fp.Slug]) == 0 {
			remaining = append(remaining, fp)
		}
	}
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
			// A dependency cycle among the planned specs: place one of its
			// members alone, never a dependent outside it, and say so.
			at := cycleMember(next, inPlan, placed)
			batch = []SpecFootprint{next[at]}
			next = append(append([]SpecFootprint(nil), next[:at]...), next[at+1:]...)
			plan.Cycles = append(plan.Cycles, batch[0].Slug)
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

// cycleMember returns the index, in order, of the first remaining spec that
// lies on a cycle of unplaced dependencies.
func cycleMember(remaining []SpecFootprint, inPlan, placed map[string]bool) int {
	deps := map[string][]string{}
	for _, fp := range remaining {
		for _, dep := range fp.DependsOn {
			if inPlan[dep] && !placed[dep] {
				deps[fp.Slug] = append(deps[fp.Slug], dep)
			}
		}
	}
	onCycle := func(start string) bool {
		seen := map[string]bool{}
		stack := append([]string(nil), deps[start]...)
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n == start {
				return true
			}
			if seen[n] {
				continue
			}
			seen[n] = true
			stack = append(stack, deps[n]...)
		}
		return false
	}
	for i, fp := range remaining {
		if onCycle(fp.Slug) {
			return i
		}
	}
	return 0
}

func slicesContain(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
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
	if a.Unreadable != "" || b.Unreadable != "" {
		return true
	}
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
	// A spec judged by its components: tags compare without case, and a
	// declared path of the other spec inside one of its components overlaps
	// it (batch review F4).
	byComponents := func(x, y SpecFootprint) bool {
		if len(x.Components) == 0 {
			return true
		}
		for _, cx := range x.Components {
			cx = strings.ToLower(strings.Trim(path.Clean(cx), "/"))
			for _, cy := range y.Components {
				if strings.EqualFold(cx, strings.Trim(path.Clean(cy), "/")) {
					return true
				}
			}
			for _, p := range y.Paths {
				if pathsOverlap(strings.ToLower(p), cx) {
					return true
				}
			}
		}
		return false
	}
	if !a.ByArtifacts && byComponents(a, b) || !b.ByArtifacts && byComponents(b, a) {
		return true
	}
	return false
}

// pathsOverlap compares without case: on a case-insensitive file system two
// spellings are one file, so they conservatively overlap (batch review round
// 6, F1).
func pathsOverlap(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// MaxParallelSpecs resolves work.max_parallel_specs, 1 when unreadable.
func MaxParallelSpecs(root string) int {
	n, _, _ := MaxParallelSpecsChoice(root)
	return n
}

// MaxParallelSpecsChoice resolves work.max_parallel_specs with where it came
// from, and why a stored value was set aside (batch review F10).
func MaxParallelSpecsChoice(root string) (n int, source, problem string) {
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		return 1, "default", "the settings file cannot be read: " + err.Error()
	}
	value, err := settings.Resolve(settingapi.SettingMaxParallelSpecs)
	if err != nil {
		return 1, "default", err.Error()
	}
	source = "setting work.max_parallel_specs"
	if value.Source == "default" {
		source = "default"
	}
	n, err = strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return 1, "default", "work.max_parallel_specs is not a positive integer"
	}
	return n, source, ""
}

// specStatuses is one observation of the catalogue: every spec's status.
func (s specDependencyReader) specStatuses() (map[string]string, error) {
	all, err := s.list("", "")
	if err != nil {
		return nil, err
	}
	statuses := make(map[string]string, len(all))
	for _, spec := range all {
		// A slug two specs claim has no one status: a prerequisite could be
		// read as done while another copy is not (batch review round 7, N1).
		if _, dup := statuses[spec.Slug]; dup {
			return nil, fmt.Errorf("pose: two specs claim the slug %s; resolve it before planning", spec.Slug)
		}
		statuses[spec.Slug] = spec.Status
	}
	return statuses, nil
}

func sameStatuses(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for slug, status := range a {
		if b[slug] != status {
			return false
		}
	}
	return true
}

// ReviewBatchParallelGroups resolves review.batch_parallel_groups, 1 when
// unreadable, with why a stored value was set aside (spec
// pose-review-batch-runs-groups-in-parallel R1).
//
// groups is the number of groups the batch holds: the value groups resolves
// to it (at least one).
func ReviewBatchParallelGroups(root string, groups int) (n int, problem string) {
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		return 1, "the settings file cannot be read: " + err.Error()
	}
	value, err := settings.Resolve(settingapi.SettingReviewBatchParallelGroups)
	if err != nil {
		return 1, err.Error()
	}
	if strings.TrimSpace(value.Value) == settingapi.ReviewBatchParallelPerGroup {
		return max(groups, 1), ""
	}
	n, err = strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return 1, settingapi.SettingReviewBatchParallelGroups + " is not a positive integer"
	}
	return n, ""
}

type specDependencyReader struct {
	project        string
	writeProjectID func() (string, error)
	spec           func(string) (*Spec, error)
	list           func(string, string) ([]Spec, error)
}

func specDependencyReaderFor(s Store) specDependencyReader {
	return specDependencyReader{
		project:        s.FederatedProjectID,
		writeProjectID: s.WriteProjectID,
		spec:           Specs(s).Get,
		list:           Specs(s).List,
	}
}
