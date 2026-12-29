package pose

import (
	"fmt"
	"regexp"
	"strings"
)

var acceptanceIDRE = regexp.MustCompile(`(?m)^\s*-\s*R\d+\s*[:—-]`)

// hasAcceptanceCriteriaIDs detects stable acceptance-criteria IDs in the spec
// body. Section-level precision lives in pose-lint-spec.py --ready-check; here
// a body-wide match keeps the Go side dependency-free and errs permissive.
func hasAcceptanceCriteriaIDs(body string) bool {
	return acceptanceIDRE.MatchString(body)
}

// milestoneWaitingReason resolves a milestone ref ("<roadmap>/<id>"): empty
// reason = satisfied (every spec of the milestone is done).
func (s Store) milestoneWaitingReason(ref string) string {
	roadmapSlug, milestoneID, ok := strings.Cut(ref, "/")
	if !ok {
		return "malformed milestone ref (want milestone:<roadmap>/<id>)"
	}
	rm, err := Roadmaps(s).Get(roadmapSlug)
	if err != nil {
		return fmt.Sprintf("roadmap %q not found", roadmapSlug)
	}
	for _, ms := range rm.Milestones {
		if ms.ID != milestoneID {
			continue
		}
		var pending []string
		for _, raw := range ms.Specs {
			specSlug, external := closeoutMembersFor(s).canonicalMember(raw)
			if external {
				if !externalMemberDone(s.FederatedResolver, s.FederatedProjectID, raw) {
					pending = append(pending, raw+" (external, unresolved or not done)")
				}
				continue
			}
			dep, depErr := Specs(s).Get(specSlug)
			if depErr != nil {
				pending = append(pending, specSlug+" (not found)")
				continue
			}
			if dep.Status != "done" {
				pending = append(pending, fmt.Sprintf("%s (%s)", specSlug, dep.Status))
			}
		}
		if len(pending) == 0 {
			return ""
		}
		return "milestone specs pending: " + strings.Join(pending, ", ")
	}
	return fmt.Sprintf("milestone %q not found in roadmap %q", milestoneID, roadmapSlug)
}

// roadmapWaitingReason resolves a roadmap ref: empty reason = roadmap done.
func (s closeoutMembers) roadmapWaitingReason(slug string) string {
	rm, err := s.roadmap(slug)
	if err != nil {
		return fmt.Sprintf("roadmap %q not found", slug)
	}
	if rm.Status == "done" {
		return ""
	}
	return fmt.Sprintf("roadmap status is %q (needs done)", rm.Status)
}

// dorApplies reads the adoption cutoff from .pose/policy/dor.json: the DoR
// readiness condition only applies to specs created on/after adopted_at.
// Missing/invalid policy or created_at disables the condition (fail-open here
// by design — the transition gate in pose check is the enforcing layer).
func dorApplies(projectRoot string, sourceFS Files, createdAt string) bool {
	if createdAt == "" {
		return false
	}
	return LoadDoRPolicyIn(sourceFS, projectRoot).AppliesTo(createdAt)
}

// WaitingRef is one unsatisfied dependency of a spec, with the reason it does
// not count as satisfied yet.
type WaitingRef struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
	// Code is the typed cause (spec pose-typed-producer-diagnostics); Reason
	// stays the human rendering.
	Code string `json:"code,omitempty"`
	// Detail is the resolver state or graph reason the code came from.
	Detail string `json:"detail,omitempty"`
}

// Readiness answers "can this spec be worked on / executed now?" from the
// governance point of view (pose-spec-dependencies): the spec must not be in a
// terminal lifecycle status and every depends_on ref must be satisfied.
// Typed refs (milestone:/roadmap:) are fail-closed with an explicit reason
// until roadmaps are projected (pose-roadmap-artifact).
type Readiness struct {
	Slug      string       `json:"slug"`
	Status    string       `json:"status"`
	Ready     bool         `json:"ready"`
	WaitingOn []WaitingRef `json:"waiting_on"`
	Reason    string       `json:"reason,omitempty"`
	// Terminal says whether the status is a lifecycle outcome. `blocked` is
	// not: it is an operational condition the spec can leave (spec
	// pose-blocked-semantics-alignment).
	Terminal bool `json:"terminal"`
	// Cause names why a blocked spec is blocked when the engine can tell:
	// `dependency` when declared prerequisites are unmet, `unknown` when
	// nothing recorded explains it. Empty for every other status.
	Cause string `json:"cause,omitempty"`
}

const (
	ReadinessCauseDependency = "dependency"
	ReadinessCauseUnknown    = "unknown"
)

var terminalStatuses = map[string]bool{
	"done":       true,
	"superseded": true,
	"abandoned":  true,
}

// SpecReadiness resolves the eligibility of one spec. Spec-type refs are
// satisfied when the referenced spec has status done; unknown refs and typed
// refs report an explicit reason and keep the spec not-ready (fail-closed —
// the execution gate may downgrade per policy, never silently here).
func (s Store) SpecReadiness(slug string) (*Readiness, error) {
	resolver, project, err := EnvironmentArtifactResolverIn(s.fsys(), s.Root, "")
	if err != nil {
		return nil, err
	}
	return s.SpecReadinessWithResolver(slug, project, resolver)
}

// SpecReadinessWithResolver lets transports enforce their caller's project policy.
func (s Store) SpecReadinessWithResolver(slug, project string, resolver ArtifactResolver) (*Readiness, error) {
	if view, _ := governanceReadViewFromFiles(s.fsys()); view != nil && view.operation != nil {
		// Producer-created resolvers retain their caller's roots and authority,
		// while sharing the captured operation's dependency traversal budget.
		resolver.governanceDepthLimit = view.operation.resolver.governanceDepthLimit
	}
	sp, err := Specs(s).Get(slug)
	if err != nil {
		return nil, err
	}
	r := &Readiness{Slug: sp.Slug, Status: sp.Status, WaitingOn: []WaitingRef{}}

	if terminalStatuses[sp.Status] {
		r.Terminal = true
		r.Reason = fmt.Sprintf("spec is in terminal status %q", sp.Status)
		return r, nil
	}
	// A blocked spec stays not ready, as it always was, but it is no longer a
	// bare bit: its declared prerequisites are still resolved so the waiting
	// set explains the block when it can, and an unexplained block says so.
	blocked := sp.Status == "blocked"

	// Definition of Ready (pose-definition-of-ready): specs criadas a partir do
	// cutoff de adoção precisam de acceptance criteria com IDs estáveis antes de
	// serem elegíveis. Specs anteriores são legadas (isentas) — o gate de
	// transição do pose check cobre o funil novo.
	if dorApplies(s.Root, s.fsys(), sp.CreatedAt) && !hasAcceptanceCriteriaIDs(sp.Body) {
		r.WaitingOn = append(r.WaitingOn, WaitingRef{
			Ref:    "dor:acceptance-criteria",
			Reason: "Definition of Ready: no acceptance criteria with stable IDs (- R<N>: ...) in Requirements",
			Code:   "dor-acceptance-criteria-missing",
		})
	}

	for _, raw := range sp.DependsOn {
		ref, parseErr := ParseArtifactRef(raw)
		reason, state, graph, status, notDone := "", "", "", "", false
		if parseErr != nil {
			reason, state = "invalid-artifact-reference", "invalid-artifact-reference"
		} else {
			resolved := resolver.Resolve(project, raw)
			if !resolved.Resolved {
				reason, state = resolved.State, resolved.State
			} else if graphReason := resolver.ValidateGraph(project, raw); graphReason != "" {
				reason, graph = graphReason, graphReason
			} else if resolved.Status != "done" {
				notDone = true
				reason = fmt.Sprintf("%s status is %q (needs done)", ref.Kind, resolved.Status)
				if ref.Kind == "spec" {
					// The dependency's own status, for deferred gates (spec
					// pose-settings-and-deferred-gates-mode R6).
					status = resolved.Status
				}
				if ref.Kind == "milestone" && ref.Project == "" {
					reason = s.milestoneWaitingReason(ref.Slug + "/" + ref.Milestone)
				}
			} else if closed, why := s.AggregateDependencyClosed(resolver, project, resolved); !closed {
				notDone, reason = true, why
			}
		}
		if reason != "" {
			r.WaitingOn = append(r.WaitingOn, WaitingRef{Ref: raw, Reason: reason, Code: dependencyWaitingCode(state, graph, notDone), Detail: firstNonempty(state, graph, status)})
		}
	}

	if blocked {
		dependencies := 0
		for _, waiting := range r.WaitingOn {
			if !strings.HasPrefix(waiting.Ref, "dor:") {
				dependencies++
			}
		}
		if dependencies > 0 {
			r.Cause = ReadinessCauseDependency
			r.Reason = fmt.Sprintf("spec is blocked (an operational condition, not a terminal status) and waits on %d unsatisfied dependency(ies)", dependencies)
		} else {
			r.Cause = ReadinessCauseUnknown
			r.Reason = "spec is blocked (an operational condition, not a terminal status) and no recorded cause explains it"
		}
		return r, nil
	}
	r.Ready = len(r.WaitingOn) == 0
	if !r.Ready && r.Reason == "" {
		r.Reason = fmt.Sprintf("%d unsatisfied dependency(ies)", len(r.WaitingOn))
	}
	return r, nil
}
