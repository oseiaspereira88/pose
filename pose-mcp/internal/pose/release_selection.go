package pose

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// The extension is absent on whole-queue v1 cuts. The digest commits to
// exactly the selected members, their evidence and the preview's boundaries.
type ReleaseSelection struct {
	Residuals  []ResidualDimensions `json:"residuals,omitempty"`
	Schema     int                  `json:"schema_version"`
	Scope      string               `json:"scope"`
	Specs      []string             `json:"specs"`
	Sources    map[string]string    `json:"sources"`
	Conditions []ReleaseCondition   `json:"conditions"`
	Plan       string               `json:"plan_digest"`
}

func selectionDigest(base string, sel *ReleaseSelection) string {
	if sel == nil {
		return base
	}
	return ReleaseDigest(struct {
		Base      string
		Selection *ReleaseSelection
	}{base, sel})
}
func (p ReleasePlan) freezeManifest(at string, cl ChangelogPolicy) ReleaseManifest {
	m := NewReleaseManifest(p.Version, p.Previous, at, p.Fragments, p.Policy, cl, p.Evidence)
	if p.Scope != "queue" {
		m.Selection = &ReleaseSelection{Schema: 1, Scope: p.Scope, Specs: p.Specs, Sources: p.Sources, Conditions: p.Conditions, Plan: p.Binding, Residuals: p.Residuals}
		m.ReleaseInputDigest = selectionDigest(m.ReleaseInputDigest, m.Selection)
	}
	return m
}
func releaseScope(scope string) string {
	if scope == "" {
		return "queue"
	}
	return scope
}

func (s Store) PlanReleaseScope(v string, allow bool, scope string) (ReleasePlan, error) {
	policy, q, prev, ev, err := s.ReleaseInputs(v)
	if err != nil {
		return ReleasePlan{}, err
	}
	return s.selectCut(v, q, prev, policy, ev, allow, releaseScope(scope))
}
func (s Store) selectCut(v string, q []ReleaseFragment, prev string, policy ReleasePolicy, ev map[string]string, allow bool, scope string) (ReleasePlan, error) {
	wanted := map[string]bool{}
	var acceptance *FederatedRoadmapAcceptanceReport
	var boundary string
	project, err := s.WriteProjectID()
	if err != nil {
		return ReleasePlan{}, err
	}
	s.FederatedProjectID = project
	add := func(raw string, local bool) error {
		slug, external, gap := s.CloseoutMemberTarget(strings.TrimSpace(raw))
		if gap != "" || slug == "" && !external || external && local {
			return fmt.Errorf("unresolved member %q: %s", raw, gap)
		}
		if !external {
			if local && wanted[slug] {
				return fmt.Errorf("duplicate selected member %s", slug)
			}
			wanted[slug] = true
		}
		return nil
	}
	switch {
	case scope == "queue":
	case strings.HasPrefix(scope, "spec:"):
		for _, raw := range strings.Split(strings.TrimPrefix(scope, "spec:"), ",") {
			if err := add(raw, true); err != nil {
				return ReleasePlan{}, err
			}
		}
	case strings.HasPrefix(scope, "roadmap:") || strings.HasPrefix(scope, "milestone:"):
		ref, err := ParseArtifactRef(scope)
		if err != nil || ref.Slug == "" || ref.Kind == "milestone" && ref.Milestone == "" {
			return ReleasePlan{}, fmt.Errorf("invalid scope %q", scope)
		}
		rm, err := s.GetRoadmap(ref.Slug)
		if err != nil {
			return ReleasePlan{}, err
		}
		boundary = ReleaseDigest(rm.Body)
		for _, ms := range rm.Milestones {
			if ref.Kind == "milestone" && ms.ID != ref.Milestone {
				continue
			}
			for _, raw := range ms.Specs {
				if err := add(raw, false); err != nil {
					return ReleasePlan{}, err
				}
			}
		}
		resolver, _, err := EnvironmentArtifactResolverIn(s.fsys(), s.Root, "")
		if err != nil {
			return ReleasePlan{}, err
		}
		var report FederatedRoadmapAcceptanceReport
		if ref.Kind == "milestone" {
			report, err = s.FederatedMilestoneAcceptance(project, ref.Slug, ref.Milestone, resolver)
		} else {
			report, err = s.FederatedRoadmapAcceptance(project, ref.Slug, resolver)
		}
		if err != nil {
			return ReleasePlan{}, err
		}
		acceptance = &report
	default:
		return ReleasePlan{}, fmt.Errorf("expected queue, spec:slug[,slug], roadmap:slug or milestone:slug/id")
	}
	selected, excluded := []ReleaseFragment{}, []ReleaseFragment{}
	for _, f := range q {
		if scope == "queue" || wanted[f.Spec] {
			selected = append(selected, f)
			delete(wanted, f.Spec)
		} else {
			excluded = append(excluded, f)
		}
	}
	if scope != "queue" && (len(selected) == 0 || len(wanted) != 0) {
		return ReleasePlan{}, fmt.Errorf("scope requires one pending fragment per selected local member: %v", wanted)
	}
	p, err := s.evaluateCut(v, selected, prev, policy, ev, allow)
	if err != nil {
		return p, err
	}
	p.Scope = scope
	if policy.EvidenceContract != 0 {
		for _, gap := range ReplayRelease(&ReleaseManifest{Version: v}, nil, policy, "").Gaps {
			p.add("policy", "contract", "unmet", gap)
		}
	}

	p.Sources["outside-cut"] = ReleaseDigest(excluded)
	for _, f := range excluded {
		p.Outside = append(p.Outside, f.Spec)
	}
	if acceptance != nil {
		p.Sources[scope] = boundary
		p.Sources["acceptance"] = ReleaseDigest(acceptance)
		if !acceptance.Ready || len(acceptance.Blockers) > 0 {
			p.add(scope, "acceptance", "unmet", strings.Join(acceptance.Blockers, ", "))
		}
	}
	for _, gap := range s.ReleaseAssignmentGaps(policy, v, selected) {
		p.add("assignments", "ownership", "unknown", gap)
	}
	p.Binding = ReleaseDigest(p)
	p.Digest = p.freezeManifest("", LoadChangelogPolicy(s.Root)).ReleaseInputDigest
	return p, nil
}

// ReleaseAssignmentGaps compares pending members with all governed records.
// The same version's archive and manifest attest a single assignment.
// A nil cut checks the entire project. A scoped query ignores conflicts
// demonstrably belonging to other members, never unreadable ownership.
func (s Store) ReleaseAssignmentGaps(policy ReleasePolicy, target string, cut []ReleaseFragment) []string {
	files := s.fsys()
	var gaps []string
	gap := func(src string, err error) {
		gaps = append(gaps, fmt.Sprintf("%s: assignment coverage unknown: %v", src, err))
	}
	if s.FederatedProjectID == "" {
		id, err := s.WriteProjectID()
		if err != nil {
			return []string{err.Error()}
		}
		s.FederatedProjectID = id
	}
	selected, owners := map[string]bool{}, map[string]string{}
	global := target == ""
	if global {
		var err error
		cut, err = LoadReleaseFragmentsIn(files, InstancePath(s.Root, "changelogs/unreleased"), LoadChangelogPolicyIn(files, s.Root))
		if err != nil {
			gap("pending fragments could not be read", err)
		}
	}
	claim := func(v string, fragments []ReleaseFragment) {
		seen := map[string]bool{}
		for _, f := range fragments {
			slug, external, why := s.CloseoutMemberTarget(f.Spec)
			if external || slug == "" || why != "" {
				gap(v, fmt.Errorf("cannot resolve %s: %s", f.Spec, why))
				continue
			}
			if v == "unreleased" {
				selected[slug] = true
			}
			if !global && !selected[slug] {
				continue
			}
			if prev := owners[slug]; seen[slug] || prev != "" && prev != v {
				gaps = append(gaps, "fragment "+slug+" assigned to "+prev+" and "+v)
			}
			seen[slug] = true
			owners[slug] = v
		}
	}
	claim("unreleased", cut)
	governed := func(v string) bool {
		return v != target && ValidateReleaseVersion(v) == nil && (policy.LegacyCutoff == "" || CompareReleasePrecedence(policy.LegacyCutoff, v) < 0)
	}
	for _, kind := range []string{"changelogs", "releases"} {
		base := InstancePath(s.Root, kind)
		entries, err := files.ReadDir(base)
		if err != nil {
			if absent, e := ProvenAbsentIn(files, base); e != nil || !absent {
				gap(base, err)
			}
			continue
		}
		for _, entry := range entries {
			v := entry.Name()
			if kind == "releases" && strings.HasPrefix(v, ".prepare-") && strings.HasSuffix(v, ".json") {
				version := strings.TrimSuffix(strings.TrimPrefix(v, ".prepare-"), ".json")
				if !governed(version) {
					continue
				}
				path := filepath.Join(base, v)
				raw, err := s.releaseRead(path)
				var in releaseIntent
				if err != nil || DecodeStrictJSON(raw, &in) != nil || in.Schema != 1 || in.Manifest.Version != version {
					gap(path, fmt.Errorf("invalid prepare intent"))
					continue
				}
				if _, issues := ValidateReleaseManifestBytes(CanonicalJSON(in.Manifest), version); len(issues) > 0 {
					gap(path, fmt.Errorf("%v", issues))
					continue
				}
				claim(version, in.Manifest.Fragments)
				continue
			}
			if !governed(v) {
				continue
			}
			path := filepath.Join(base, v)
			if !entry.IsDir() {
				gap(path, fmt.Errorf("not a directory"))
				continue
			}
			if kind == "changelogs" {
				f, err := LoadArchivedFragmentIdentitiesIn(files, path)
				if err != nil {
					gap(path, err)
				} else {
					claim(v, f)
				}
			} else {
				m, err := LoadReleaseManifestIn(files, s.Root, v)
				if err != nil {
					gap(path, err)
				} else {
					claim(v, m.Fragments)
				}
			}
		}
	}
	tags, err := ListReleaseTags(s.Root)
	if err != nil && !GitNotARepository(s.Root) {
		gap("tags", err)
	}
	for _, v := range strings.Fields(string(tags)) {
		if !governed(v) {
			continue
		}
		snap, err := ReadReleaseSnapshot(s.Root, v)
		if err != nil || snap.Manifest == nil {
			gap("tag "+v, fmt.Errorf("manifest unavailable: %v", err))
			continue
		}
		claim(v, snap.Manifest.Fragments)
	}
	sort.Strings(gaps)
	return gaps
}

// Residual nature alone creates no gate. A material portion of an explicit
// commitment cannot disappear through a route or editorial omission.
func (s Store) cutResiduals(p *ReleasePlan, selected map[string]bool) {
	read := ReadSpecFollowupsIn(s.fsys(), s.Root)
	for _, loss := range read.Coverage.Losses {
		if loss.Scope == "" || selected[loss.Scope] {
			p.add(loss.Artifact, "residual-coverage", "unknown", loss.Detail)
		}
	}
	for _, f := range read.Items {
		d := f.Dimensions
		if !selected[f.Spec] && !selected[strings.TrimPrefix(strings.SplitN(d.Requirement, "#", 2)[0], "spec:")] {
			continue
		}
		if !f.Unresolved() && f.Route == nil && d.Requirement == "" {
			continue
		}
		p.Residuals = append(p.Residuals, d)
		if strings.Contains(d.Limit, "no unique active requirement") {
			p.add("spec:"+f.Spec, "commitment", "unknown", d.Limit)
			continue
		}
		if d.Requirement == "" {
			continue
		}
		ref := "spec:" + f.Spec
		detail := d.Requirement + " " + d.Portion
		if f.Route != nil {
			detail += " " + f.Route.Reason
			if f.Route.Candidate || f.Route.Incomplete {
				p.add(ref, "commitment", "unmet", detail)
				continue
			}
		}
		if f.RawDisposition == "done" && selected[f.Spec] {
			continue
		}
		if d.Release != "" && d.Release != p.Version && f.TrackedID != "" {
			id := "defer/" + p.Version + "/" + f.TrackedID
			if proof := s.releaseApproval(ref, id, f.Path); proof != "" {
				p.Sources[ref+"#"+id] = proof
				p.add(ref, "authorized-deferral", "waived", detail+" deferred to "+d.Release+", no delivery claimed")
				continue
			}
		}
		p.add(ref, "commitment", "unmet", detail+" lacks delivery or authorized deferral")
	}
}
