package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ReleaseCondition struct {
	Source    string `json:"source"`
	Phase     string `json:"phase"`
	Cause     string `json:"cause"`
	Condition string `json:"condition"`
	State     string `json:"state"`
}

type ReleasePlan struct {
	Residuals      []ResidualDimensions `json:"residuals,omitempty"`
	Scope          string               `json:"scope"`
	Outside        []string             `json:"outside_cut,omitempty"`
	Version        string               `json:"version"`
	Previous       string               `json:"previous_version"`
	Count          int                  `json:"fragment_count"`
	Specs          []string             `json:"specs"`
	Breaking       bool                 `json:"breaking"`
	Recommendation string               `json:"recommendation"`
	Digest         string               `json:"release_input_digest"`
	Binding        string               `json:"plan_digest"`
	DryRun         bool                 `json:"dry_run"`
	Complete       bool                 `json:"complete"`
	Conditions     []ReleaseCondition   `json:"conditions"`
	Blockers       []string             `json:"blockers"`
	Sources        map[string]string    `json:"sources"`
	Fragments      []ReleaseFragment    `json:"fragments"`
	Policy         ReleasePolicy        `json:"-"`
	Evidence       map[string]string    `json:"version_evidence"`
}

func (p *ReleasePlan) add(source, code, state, reason string) {
	p.Conditions = append(p.Conditions, ReleaseCondition{source, PhaseRelease, code, reason, state})
	if state == "unknown" {
		p.Complete = false
	}
	if state == "unknown" || state == "unmet" {
		p.Blockers = append(p.Blockers, source+" "+code+": "+reason)
	}
}

func (s ReleasePlanner) PlanRelease(version string, allowMoved bool) (ReleasePlan, error) {
	return s.PlanReleaseScope(version, allowMoved, "queue")
}

func (s Store) evaluateCut(version string, fragments []ReleaseFragment, previous string, policy ReleasePolicy, evidence map[string]string, allowMoved bool) (ReleasePlan, error) {
	cl, err := LoadChangelogPolicyStrictIn(s.fsys(), s.Root)
	if err != nil {
		return ReleasePlan{}, err
	}
	m := NewReleaseManifest(version, previous, "", fragments, policy, cl, evidence)
	p := ReleasePlan{Version: version, Previous: previous, Specs: m.Specs, Count: len(fragments), Fragments: fragments, Digest: m.ReleaseInputDigest, Breaking: m.Breaking, Recommendation: "patch", Policy: policy, Evidence: evidence, DryRun: true, Complete: true, Blockers: []string{}, Sources: map[string]string{"changelog": ReleaseDigest(cl), "release-policy": m.PolicyDigest}}
	for _, f := range fragments {
		if f.Category == "added" {
			p.Recommendation = "minor"
		}
	}
	if p.Breaking {
		p.Recommendation = "major"
	}
	if review, e := ReviewSettingsFor(s).GetReviewPolicy(); e != nil {
		p.add("review", "policy", "unknown", e.Error())
	} else {
		p.Sources["review-policy"] = ReleaseDigest(review)
	}
	if ap, e := LoadActionPolicyIn(s.fsys(), s.Root); e != nil {
		p.add("actions", "policy", "unknown", e.Error())
	} else {
		p.Sources["action-policy"] = ReleaseDigest(ap)
	}
	selected := map[string]bool{}
	var specs []Spec
	var targets []DeliveryTarget
	for _, slug := range m.Specs {
		ref := "spec:" + slug
		selected[slug] = true
		sp, e := Specs(s).Get(slug)
		if e != nil {
			p.add(ref, "source", "unknown", e.Error())
			continue
		}
		specs = append(specs, *sp)
		p.Sources[ref] = ReleaseDigest([]string{sp.Status, sp.Body})
		if sp.Status != "done" {
			p.add(ref, "lifecycle", "unmet", "selected spec is not done")
		} else if state, e := s.GetCloseoutState(ref); e != nil {
			p.add(ref, "closeout", "unknown", e.Error())
		} else if !state.Terminal {
			p.add(ref, "closeout", "unmet", strings.Join(state.Blockers, ", "))
		} else {
			p.add(ref, "closeout", "met", "terminal at observation")
		}
		parsed, _, e := ParseDeliveryTargets(*sp)
		if e != nil {
			p.add(ref, "delivery", "unknown", e.Error())
		}
		targets = append(targets, parsed...)
		for _, req := range ParseRequirementTrace(sp.Body).Requirements {
			if req.Entry != nil && req.Entry.Disposition == "deferred-integration" {
				p.add(ref, "deferred-integration", "unmet", fmt.Sprintf("portion %s %v deferred to %s, no delivery proof", req.ID, req.Entry.Refs, req.Entry.Reason))
			}
		}
	}
	cutResiduals(s.Root, s.fsys(), releaseRequestsFor(s).releaseApproval, &p, selected)
	ds, e := ReleasePlans(s).ReleaseGovernedRefusal(p.Specs)
	if e != nil {
		p.add("actions", "coverage", "unknown", e.Error())
	}
	for _, d := range ds {
		p.add("actions", d.Code, "unmet", d.Message+" "+d.Condition)
	}
	foreign, e := s.ForeignFragmentClaims(fragments)
	if e != nil {
		p.add("claims", "coverage", "unknown", e.Error())
	}
	for _, claim := range foreign {
		if allowMoved {
			p.add("claims", "moved-claim", "waived", claim)
		} else {
			p.add("claims", "moved-claim", "unmet", claim+" (resolve or pass --allow-moved-claims)")
		}
	}
	roadmaps, e := Roadmaps(s).List()
	if e != nil {
		p.add("roadmaps", "coverage", "unknown", e.Error())
	}
	var relevant []Roadmap
	for _, rm := range roadmaps {
		full, e := Roadmaps(s).Get(rm.Slug)
		if e != nil {
			p.add("roadmap:"+rm.Slug, "coverage", "unknown", e.Error())
			continue
		}
		linked := false
		for _, ms := range full.Milestones {
			for _, member := range ms.Specs {
				slug, external, why := s.CloseoutMemberTarget(member)
				if why != "" {
					p.add("roadmap:"+rm.Slug, "member", "unknown", why)
				}
				if !external && selected[slug] {
					linked = true
				}
			}
		}
		if !linked {
			continue
		}
		ref := "roadmap:" + rm.Slug
		p.Sources[ref] = ReleaseDigest(full.Body)
		criteria, errs := ParseRoadmapCriteria(*full)
		for _, msg := range errs {
			p.add(ref, "criteria", "unknown", msg)
		}
		if len(criteria) == 0 && len(errs) == 0 {
			p.add(ref, "criteria", "not-applicable", "no cut criteria declared")
		}
		if len(criteria) > 0 {
			relevant = append(relevant, *full)
		}
	}
	if len(targets) > 0 || len(relevant) > 0 {
		s.evaluateCutEvidence(&p, specs, targets, relevant)
	}

	return p, nil
}

func (s Store) evaluateCutEvidence(p *ReleasePlan, specs []Spec, targets []DeliveryTarget, roadmaps []Roadmap) {
	graph := DeliveryIntegrityGraph{}
	var matrix struct {
		Profiles map[string]DeliveryProfile `json:"deliveryProfiles"`
	}
	needsGraph := len(targets) > 0
	for _, rm := range roadmaps {
		cs, _ := ParseRoadmapCriteria(rm)
		for _, c := range cs {
			for _, ref := range c.Refs {
				if !strings.HasPrefix(ref, "manual-review:") {
					needsGraph = true
				}
			}
		}
	}
	if needsGraph {
		s = s.PinIndexes()
		var err error
		graph, err = s.GetDeliveryIntegrity("")
		if err != nil {
			p.add("delivery", "index", "unknown", err.Error())
		}
		for _, slug := range p.Specs {
			facts, e := s.DeriveSpecFacts(slug)
			if e != nil || facts.Freshness.Status != SpecFactsFresh {
				p.add("spec:"+slug, "provenance", "unknown", "current bound delivery index required: "+facts.Freshness.Reason)
			}
		}
		p.Sources["delivery"] = graph.InputDigest
		if len(targets) > 0 {
			raw, e := s.fsys().ReadFile(InstancePath(s.Root, "indexes/validation-matrix.json"))
			if e != nil || json.Unmarshal(raw, &matrix) != nil {
				p.add("delivery", "profiles", "unknown", "validation matrix unavailable")
			}
			p.Sources["profiles"] = ReleaseDigest(matrix.Profiles)
			if e := ValidateDeliveryTargetsIn(s.fsys(), s.Root, targets, matrix.Profiles); e != nil {
				p.add("delivery", "target", "unmet", e.Error())
			}
		}
	}
	// Reuse the surface evaluator with current bindings, without the legacy
	// exemption for results which predate a closed spec's current provenance.
	for i := range specs {
		specs[i].Status = "in-progress"
	}
	results := graph.ValidationResults
	graph.RoadmapCriteria = nil
	graph = BuildDeliverySurface(graph, specs, targets, results, roadmaps, matrix.Profiles, DeliveryPolicy{})
	for _, t := range targets {
		for _, f := range graph.Findings {
			if f.Spec == t.Spec && (f.Path == t.Ref && releaseProofGap(f.Code) || f.Severity == "error" || f.Severity == "critical") {
				p.add(t.Ref, f.Code, "unmet", f.Message)
			}
		}
	}
	for _, c := range graph.RoadmapCriteria {
		ref := "roadmap:" + c.Roadmap
		if !c.Passed {
			p.add(ref, c.ID, "unmet", strings.Join(c.Reasons, ", "))
			continue
		}
		met := true
		for _, r := range c.Refs {
			if path, ok := strings.CutPrefix(r, "manual-review:"); ok {
				digest := releaseRequestsFor(s).releaseApproval(ref, c.ID, path)
				if digest == "" {
					p.add(ref, c.ID, "unknown", "verified approval bound to "+r+" required")
					met = false
				} else {
					p.Sources[ref+"#"+c.ID+"/"+path] = digest
				}
			}
		}
		if met {
			p.add(ref, c.ID, "met", c.Raw)
		}
	}
}

func releaseProofGap(code string) bool {
	switch code {
	case "unconnected-artifact", "surface-without-provenance", "unconsumed-capability", "surface-without-reachability", "stale-evidence":
		return true
	}
	return false
}

// The context is the exact criterion identifier. A file is only a subject.
func (s releaseRequests) releaseApproval(ref, id, path string) string {
	if ValidateArtifactPathIn(s.files, s.root, path, false) != nil {
		return ""
	}
	raw, err := s.files.ReadFile(filepath.Join(s.root, path))
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return ""
	}
	views, e := s.list()
	if e != nil {
		return ""
	}
	project, e := s.actionResolutionProjectID()
	if e != nil {
		return ""
	}
	for _, v := range views {
		r := v.Request
		origin, e := ParseArtifactRef(r.Origin)
		if e != nil || r.Project != project || origin.Project != "" && origin.Project != project || r.Recipient.Role != "maintainer" && r.Recipient.Role != "reviewer" || v.State != ActionStateAnswered || v.SubjectUnknown || origin.Kind+":"+origin.Slug != ref || r.Context != ref+"#"+id || r.Kind != ActionApproval || r.Subject == nil || r.Subject.Path != path || r.Subject.Digest != digestBytes(raw) || v.Answer != "approve" || v.Assurance != ReviewIdentityAssuranceVerified || v.Satisfaction != SatisfactionSatisfied || len(v.Events) < 2 {
			continue
		}
		event := v.Events[len(v.Events)-1]
		res := resolutionFromEvent(event, event.Seq-1)
		res.RequestID = r.ID
		if _, verified, pending, err := s.prepareActionResolutionAgainst(v, res, engineEffects().Now(), false); err == nil && !pending && verified.Assurance == ReviewIdentityAssuranceVerified {
			return ReleaseDigest(event)
		}
	}
	return ""
}
func (s ReleasePlanner) ReleaseInputs(target string) (ReleasePolicy, []ReleaseFragment, string, map[string]string, error) {
	return releaseInputs(s.root, target, false)
}
func releaseInputs(projectRoot string, target string, resume bool) (ReleasePolicy, []ReleaseFragment, string, map[string]string, error) {
	root := projectRoot
	if err := ValidateReleaseVersion(target); err != nil {
		return ReleasePolicy{}, nil, "", nil, err
	}
	policy, err := LoadReleasePolicy(root)
	if err != nil {
		return policy, nil, "", nil, err
	}
	if policy.AdoptedAt == "" || policy.Provider == "" || policy.Repository == "" {
		return policy, nil, "", nil, fmt.Errorf("release policy is not adopted: set adopted_at, provider and repository in .pose/policy/release.json")
	}
	fragments, err := LoadReleaseFragments(InstancePath(root, "changelogs/unreleased"), LoadChangelogPolicy(root))
	if err != nil {
		return policy, nil, "", nil, err
	}
	if len(fragments) == 0 && !resume && !policy.AllowEmpty {
		return policy, nil, "", nil, fmt.Errorf("empty release is forbidden by policy")
	}
	previous := ""
	releasesDir := InstancePath(root, "releases")
	entries, err := os.ReadDir(releasesDir)
	if err != nil {
		// Only a directory proven not to be there is a project with no earlier release.
		if absent, absentErr := ProvenAbsent(releasesDir); absentErr != nil {
			return policy, nil, "", nil, fmt.Errorf("the release directory could not be read: %w", absentErr)
		} else if !absent {
			return policy, nil, "", nil, fmt.Errorf("the release directory could not be read: %w", err)
		}
	}
	for _, entry := range entries {
		if entry.IsDir() && ValidateReleaseVersion(entry.Name()) == nil && entry.Name() != target {
			if previous == "" || CompareReleasePrecedence(previous, entry.Name()) < 0 {
				previous = entry.Name()
			}
		}
	}
	raw, gitErr := ListReleaseTags(root)
	switch {
	case gitErr == nil:
		for _, tag := range strings.Fields(string(raw)) {
			if ValidateReleaseVersion(tag) == nil && tag != target && (previous == "" || CompareReleasePrecedence(previous, tag) < 0) {
				previous = tag
			}
		}
	case !GitNotARepository(root):
		// A repository whose tags cannot be listed has releases this cut cannot see.
		return policy, nil, "", nil, fmt.Errorf("the release tags could not be listed: %w", gitErr)
	}
	evidence, err := ReleaseVersionEvidence(root, policy)
	if err != nil {
		return policy, nil, "", nil, err
	}
	if evidence["value"] != target {
		return policy, nil, "", nil, fmt.Errorf("target %s differs from authoritative version evidence %s", target, evidence["value"])
	}
	if previous != "" && CompareReleasePrecedence(previous, target) >= 0 {
		return policy, nil, "", nil, fmt.Errorf("target %s must be newer than %s", target, previous)
	}
	return policy, fragments, previous, evidence, nil
}

type releaseRequests struct {
	actionResolutionPolicy
	list func() ([]ActionRequestView, error)
}

func releaseRequestsFor(s Store) releaseRequests {
	return releaseRequests{actionResolutionPolicy: actionResolutionPolicyFor(s), list: ActionHistoryFor(s).ListActionRequests}
}
