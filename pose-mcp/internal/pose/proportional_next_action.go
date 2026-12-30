package pose

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// ActionHandoff carries references, never an authorization token.
type ActionHandoff struct {
	ID            string   `json:"request_id"`
	Digest        string   `json:"request_digest"`
	Revision      int      `json:"revision"`
	Origin        string   `json:"origin"`
	Kind          string   `json:"kind"`
	State         string   `json:"state"`
	Authority     string   `json:"authority_observation"`
	Assurance     string   `json:"recorded_assurance,omitempty"`
	Actor         string   `json:"answered_by,omitempty"`
	Outcome       string   `json:"outcome,omitempty"`
	SubjectDigest string   `json:"subject_digest,omitempty"`
	EvidenceRefs  []string `json:"evidence_refs,omitempty"`
	Capability    string   `json:"review_capability,omitempty"`
	HolderMatch   bool     `json:"holder_match,omitempty"`
	Limit         string   `json:"limit,omitempty"`
}

type ProportionalStep struct {
	Satisfaction string             `json:"satisfaction"`
	Knowledge    string             `json:"knowledge"`
	ID           string             `json:"obligation_id"`
	Class        string             `json:"class"`
	Phase        string             `json:"first_restricted_phase,omitempty"`
	Interrupt    bool               `json:"interrupt_now"`
	Source       ObligationSource   `json:"source"`
	Targets      []NodeRef          `json:"targets"`
	Effects      []ObligationEffect `json:"effects"`
	Responsible  ObligationActor    `json:"recipient"`
	Condition    string             `json:"condition"`
	Reason       string             `json:"reason_code"`
	Step         *ActionNextStep    `json:"next_step,omitempty"`
	Handoff      *ActionHandoff     `json:"handoff,omitempty"`
	Limit        string             `json:"limit,omitempty"`
}

func (s actionProjection) reviewCapability(r ActionRequest, now time.Time) string {
	if r.Review == nil {
		return "unknown-material"
	}
	policy, _, found, err := s.policy()
	if err != nil || !found {
		return "unconfigured-or-unreadable"
	}
	if r.Review.PolicyDigest != delegatedReviewPolicyDigest(s.root) {
		return "stale-policy"
	}
	availability := s.availability(policy, now, false)
	for name, a := range availability {
		if len(r.Review.Agents) > 0 && !slices.Contains(r.Review.Agents, name) {
			continue
		}
		adapter, ok := policy.agentAdapter(name, r.Review.Purpose)
		if ok && len(adapter.Command) > 0 && a.State == DelegationAgentAvailable && r.RequestedBy.Principal != "agent:"+name {
			return "candidate-recheck-independence-and-run-proof"
		}
	}
	return "no-available-agent"
}

func (s actionProjection) actionHandoff(v ActionRequestView, holder string, now time.Time) *ActionHandoff {
	r := v.Request
	h := &ActionHandoff{ID: r.ID, Digest: r.RequestDigest, Revision: v.Revision, Origin: r.Origin, Kind: r.Kind, State: v.State, Authority: "not-observed", Assurance: v.Assurance, Actor: v.AnsweredBy}
	if r.Subject != nil {
		h.SubjectDigest = r.Subject.Digest
	}
	if r.Kind == ActionInput && v.Answer != "" {
		h.Outcome = "input-recorded"
	} else {
		h.Outcome = v.Answer
	}
	for _, e := range v.Events {
		if e.Type == ActionEventAnswered && len(e.Evidence) > 0 {
			h.EvidenceRefs = append(h.EvidenceRefs, fmt.Sprintf("%s#event-%d", r.ID, e.Seq))
		}
		if e.Fulfillment != nil && e.Seq == v.FulfilledSeq {
			h.EvidenceRefs = append(h.EvidenceRefs, e.Fulfillment.RunID, e.Fulfillment.ProofID)
		}
	}
	if v.SubjectUnknown || v.State == ActionStateInvalidated || v.Satisfaction == SatisfactionInvalidated {
		h.Limit = "subject missing or changed, revalidate material before resuming"
	}
	if r.Kind == ActionDelegatedReview {
		if v.Satisfaction == SatisfactionSatisfied {
			h.Authority = "verified-fulfillment"
			return h
		}
		h.Capability = s.reviewCapability(r, now)
		if !strings.HasPrefix(h.Capability, "candidate-") {
			h.Limit = "review capability unavailable or stale, verify configuration and current bundle"
		}
		return h
	}
	policy, err := LoadActionPolicyIn(s.files, s.root)
	if err != nil || r.Recipient.Unassigned || r.Recipient.Role != "" && len(policy.Roles[r.Recipient.Role]) == 0 {
		h.Authority = "unknown"
		h.Limit = "recipient unassigned or action role unavailable"
		return h
	}
	if holder != "" {
		_, err = authorizeActionActor(policy, r, holder, "")
		h.HolderMatch = err == nil
	}
	if v.State == ActionStateAnswered && len(v.Events) > 1 {
		e := v.Events[len(v.Events)-1]
		res := resolutionFromEvent(e, e.Seq-1)
		res.RequestID = r.ID
		_, _, pending, err := s.checkResolution(v, res, now, false)
		if err != nil || pending || v.SubjectUnknown || e.Type != ActionEventAnswered {
			h.Authority = "unknown"
			h.Limit = "current authority or material unconfirmed, revalidate before reuse"
		} else {
			h.Authority = "admitted-under-current-policy"
		}
	}
	return h
}

func proportionalStep(o Obligation, phase string) ProportionalStep {
	p := ProportionalStep{Satisfaction: o.Satisfaction, Knowledge: o.Knowledge, ID: o.ID, Class: "gate", Source: o.Source, Targets: o.Targets, Effects: o.Effects, Responsible: o.Recipient, Condition: o.Condition, Reason: o.ReasonCode, Step: o.NextStep, Handoff: o.Handoff}
	for _, f := range o.Effects {
		if f.Mode == EffectBlock && (p.Phase == "" || phaseOrder[f.Phase] < phaseOrder[p.Phase]) {
			p.Phase = f.Phase
		}
		if f.Mode == EffectBlock && (phase != "" && f.Phase == phase || phase == "" && (f.Phase == PhaseStart || f.Phase == PhaseExecution)) {
			p.Interrupt = true
		}
	}
	kind := ""
	if o.Handoff != nil {
		kind = o.Handoff.Kind
		p.Limit = o.Handoff.Limit
	}
	switch {
	case o.Observation.Coverage == CoverageLegacyOpaque:
		p.Class = "legacy-diagnostic"
		p.Limit = "inspect the producer, no approval or actor inferred"
	case kind == ActionDelegatedReview || o.Category == ObligationJudgment && !strings.HasPrefix(o.Recipient.Principal, "human:"):
		p.Class = "agent-review"
		if p.Handoff != nil && p.Handoff.Limit != "" && p.Step != nil && p.Step.Kind == "fulfil" {
			p.Step = &ActionNextStep{Kind: "check-review-capability", RequestID: p.Handoff.ID, Reason: p.Handoff.Limit, Required: []string{"current-bundle", "eligible-independent-agent"}}
		}
		if o.Handoff == nil {
			p.Limit = "verify reviewer competence and independence, no delegation assumed"
		}
	case kind == ActionInput:
		p.Class = "input"
	case kind == ActionExternalOperation || o.Waiting == WaitingExternal:
		p.Class = "external-operation"
	case strings.HasPrefix(o.Recipient.Principal, "human:"):
		p.Class = "person"
	case strings.HasPrefix(o.Recipient.Principal, "agent:"):
		p.Class = "agent"
	case o.Recipient.Role != "":
		p.Class = "role"
	case o.Waiting == WaitingActor:
		p.Class = "unassigned"
	}
	if p.Phase == "" {
		p.Class = "advisory"
	}
	return p
}

// Projection has no journal writer. A handoff only previews a resolution.
type actionProjection struct {
	root            string
	files           Files
	list            func() ([]ActionRequestView, error)
	destinations    func(string, NodeRef) ([]NodeRef, error)
	policy          func() (DelegationPolicy, string, bool, error)
	availability    func(DelegationPolicy, time.Time, bool) map[string]DelegationAvailability
	checkResolution actionResolutionCheck
}

func actionProjectionFor(s ProjectRead) actionProjection {
	return actionProjectionInWalk(s, proofWalk{})
}

func actionProjectionInWalk(s ProjectRead, walk proofWalk) actionProjection {
	return actionProjection{root: s.Root, files: FilesOrNative(s.FS), list: actionHistoryInWalk(s, walk).ListActionRequests,
		destinations: actionMaterialsFor(s).actionDestinations, policy: (DelegationSettings{Root: s.Root}).LoadDelegationPolicy,
		availability: Delegations(s).DelegationAvailabilityOf, checkResolution: actionResolutionPolicyFor(s.Root, s.FS, s.Federation).prepareActionResolutionAgainst}
}
