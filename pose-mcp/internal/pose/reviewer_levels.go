package pose

import (
	cfg "github.com/harne8/pose-mcp/internal/settings"
	"sort"
	"strings"
)

// Reviewer independence levels (spec pose-reviewer-independence-levels;
// ADR 2026-12-10-reviewer-independence-levels), strongest first.
const (
	ReviewerLevelVendor  = cfg.ReviewerLevelVendor
	ReviewerLevelModel   = cfg.ReviewerLevelModel
	ReviewerLevelSession = cfg.ReviewerLevelSession
)

// ReviewerLevels lists the levels, strongest first. Docs are checked against
// it (R7).
var ReviewerLevels = []string{ReviewerLevelVendor, ReviewerLevelModel, ReviewerLevelSession}

// ValidReviewerLevel reports whether level is one of ReviewerLevels.
func ValidReviewerLevel(level string) bool {
	return reviewerLevelRank(level) > 0
}

func reviewerLevelRank(level string) int {
	switch level {
	case ReviewerLevelVendor:
		return 3
	case ReviewerLevelModel:
		return 2
	case ReviewerLevelSession:
		return 1
	}
	return 0
}

// AchievedReviewerLevel is the level a run reached against the
// implementation: another vendor, another model, or another session of the
// same model when the reviewer's session is known and differs from the
// sealing session; "" when none is proved.
func AchievedReviewerLevel(vendorDiffers, modelDiffers bool, reviewerSession, sealingSession string) string {
	switch {
	case vendorDiffers:
		return ReviewerLevelVendor
	case modelDiffers:
		return ReviewerLevelModel
	case reviewerSession != "" && sealingSession != "" && reviewerSession != sealingSession:
		return ReviewerLevelSession
	}
	return ""
}

// RunReviewerLevel is the independence level a verified run states, derived
// from what its assurance records (spec pose-reviewer-independence-levels
// R5): the level its verification proved; otherwise vendor or model from
// the identities; otherwise unproved.
//
// Only a verified level is named: the session level is disclosed when the
// verification against the reviewed bundle proved it, never inferred from
// the absence of a vendor or model difference (batch round 24, F6).
func RunReviewerLevel(run ReviewRunAssurance) string {
	switch {
	case run.ReviewerLevel != "":
		return run.ReviewerLevel
	case run.VendorDifference:
		return ReviewerLevelVendor
	case run.ModelDifference:
		return ReviewerLevelModel
	}
	return "unproved"
}

// delegatedRunProofApplies says whether an agent reviewer must be proved
// from a signed run rather than its prefix. Every reviewer level, the
// session one included, is proved from a signed run; the approval and its
// assurance read the same predicate (batch round 24, F1/F2).
//
// delegatedReview is the live policy's delegated_review, read at the call
// site so the live read stays visible there.
func delegatedRunProofApplies(delegatedReview bool, plan ReviewBundlePlan, reviewer string) bool {
	if !strings.HasPrefix(reviewer, "agent:") {
		return false
	}
	return plan.DelegatedRunProofRequired || (delegatedReview && (plan.Independence == "different-actor" || plan.ReviewerFloor != ""))
}

// EffectiveReviewerFloor is the floor a delegated review of kind approves
// at: the declared reviewer_floor; otherwise the legacy independence mapped
// as the ADR says (same-actor-separate-execution is the session level it
// declared, different-actor the model level); "" when neither is declared
// (batch round 24, F2).
func (p ReviewPolicy) EffectiveReviewerFloor(kind string) string {
	// Only a declared independence maps: an absent key is no declaration,
	// so adopted delegation's model floor applies (batch round 26, N34).
	implied := ""
	switch p.ReviewerIndependence[kind] {
	case "same-actor-separate-execution":
		implied = ReviewerLevelSession
	case "different-actor":
		implied = ReviewerLevelModel
	}
	floor := p.ReviewerFloor[kind]
	if floor == "" {
		return implied
	}
	// A declared floor weaker than what the kind's independence requires
	// does not lower it: settings and agents report the floor planning
	// enforces (batch round 27, N402).
	if implied != "" {
		return StrongerReviewerLevel(floor, implied)
	}
	return floor
}

// PlannedReviewerFloor is the floor a plan of kind gets, as planning
// resolves it: without delegated review the effective floor; with it, that
// floor or, when none is declared, the model level adopted delegation
// requires (batch round 26, N33 and N34).
func (p ReviewPolicy) PlannedReviewerFloor(kind string) string {
	floor := p.EffectiveReviewerFloor(kind)
	if p.DelegatedReview && floor == "" {
		return ReviewerLevelModel
	}
	return floor
}

// GovernedReviewKinds are the scope kinds the policy governs: those with a
// profile, a declared floor or a declared independence.
func (p ReviewPolicy) GovernedReviewKinds() []string {
	seen := map[string]bool{}
	kinds := []string{}
	for _, m := range []map[string]string{p.Profiles, p.ReviewerFloor, p.ReviewerIndependence} {
		for kind := range m {
			if !seen[kind] {
				seen[kind] = true
				kinds = append(kinds, kind)
			}
		}
	}
	sort.Strings(kinds)
	return kinds
}

// StrongestPlannedReviewerFloor is the strongest floor any governed kind
// plans: a mapped legacy independence and adopted delegation's implicit
// model floor count too (batch round 26, N33).
func (p ReviewPolicy) StrongestPlannedReviewerFloor() string {
	strongest := ""
	for _, kind := range p.GovernedReviewKinds() {
		if level := p.PlannedReviewerFloor(kind); ValidReviewerLevel(level) {
			strongest = StrongerReviewerLevel(strongest, level)
		}
	}
	return strongest
}

// ReachableReviewerLevel is the level an agent of vendor/model reaches
// against an implementation of implVendor/implModel before it runs: vendor,
// model, or session (another session of the same model, proved by the run).
func ReachableReviewerLevel(implVendor, implModel, vendor, model string) string {
	switch AchievedIndependence(implVendor, implModel, vendor, model) {
	case IndependenceDifferentVendor:
		return ReviewerLevelVendor
	case IndependenceDifferentModel:
		return ReviewerLevelModel
	}
	return ReviewerLevelSession
}

// reviewerLevelShortfall says why a run does not reach the plan's floor, or
// "" when it does or the plan declares none (R1, R4).
func reviewerLevelShortfall(bundle ReviewBundle, run ReviewRun, assurance ReviewRunAssurance) string {
	floor := bundle.Payload.Plan.ReviewerFloor
	if floor == "" {
		return ""
	}
	sealing := ""
	if impl := bundle.Payload.Implementation; impl != nil {
		sealing = impl.ExecutionDigest
	}
	achieved := AchievedReviewerLevel(assurance.VendorDifference, assurance.ModelDifference, run.SessionDigest, sealing)
	if reviewerLevelRank(achieved) >= reviewerLevelRank(floor) {
		return ""
	}
	if achieved == "" && floor == ReviewerLevelSession {
		if sealing == "" {
			return "the session level is not proved: the bundle records no sealing session"
		}
		if run.SessionDigest == "" {
			return "the session level is not proved: the run recorded no reviewer session"
		}
		return "the reviewer ran in the session that sealed the bundle"
	}
	if achieved == "" {
		achieved = "none"
	}
	return "the review reached independence level " + achieved + ", below the policy floor " + floor
}

// AgentCanReachFloor reports whether an agent of vendor/model can reach the
// plan's floor against the implementation before it runs: vendor needs
// another vendor, model another vendor or model; session is reachable by any
// agent, its proof being the run's session. A plan without a floor that
// requires a different actor needs another vendor or model (spec
// pose-reviewer-independence-levels R3).
func AgentCanReachFloor(plan ReviewBundlePlan, implVendor, implModel, vendor, model string) bool {
	return AgentReachesLevel(PlanReviewerFloor(plan), implVendor, implModel, vendor, model)
}

// PlanReviewerFloor is the plan's effective floor, the stricter of its
// declared floor and what its independence requires: a plan requiring a
// different actor needs at least model, even when a declared floor says
// session, as verification reads it (batch round 26, N35).
func PlanReviewerFloor(plan ReviewBundlePlan) string {
	floor := plan.ReviewerFloor
	if floor == "" {
		floor = ReviewerLevelSession
	}
	if plan.Independence == "different-actor" {
		floor = StrongerReviewerLevel(floor, ReviewerLevelModel)
	}
	return floor
}

// AgentReachesLevel reports whether an agent of vendor/model can reach level
// against the implementation before it runs; the session level is reachable
// by any agent, its proof being the run's session.
func AgentReachesLevel(level, implVendor, implModel, vendor, model string) bool {
	achieved := AchievedIndependence(implVendor, implModel, vendor, model)
	switch level {
	case ReviewerLevelVendor:
		return achieved == IndependenceDifferentVendor
	case ReviewerLevelModel:
		return achieved == IndependenceDifferentVendor || achieved == IndependenceDifferentModel
	}
	return true
}

// StrongerReviewerLevel is the stronger of two levels; an unknown level
// counts as none.
func StrongerReviewerLevel(a, b string) string {
	if reviewerLevelRank(a) >= reviewerLevelRank(b) {
		return a
	}
	return b
}

// ReviewerLevelBelow reports whether level is weaker than other.
func ReviewerLevelBelow(level, other string) bool {
	return reviewerLevelRank(level) < reviewerLevelRank(other)
}

// ReviewerRoutingLevels are the levels routing tries, strongest first: from
// start down to floor, one level at a time, never below the floor (R2, R3).
// A start below the floor starts at the floor.
func ReviewerRoutingLevels(start, floor string) []string {
	start = StrongerReviewerLevel(start, floor)
	out := []string{}
	for _, level := range ReviewerLevels {
		if reviewerLevelRank(level) <= reviewerLevelRank(start) && reviewerLevelRank(level) >= reviewerLevelRank(floor) {
			out = append(out, level)
		}
	}
	return out
}

// ReviewerIndependenceDefault is the project's review.independence_default.
func ReviewerIndependenceDefault(root string) (string, error) {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return "", err
	}
	value, err := settings.Resolve(SettingReviewIndependence)
	if err != nil {
		return "", err
	}
	return value.Value, nil
}

// StrongestDeclaredReviewerFloor is the strongest floor review.json declares
// for any scope kind, "" when it declares none: the default may not be below
// it (R2).
func (s Store) StrongestDeclaredReviewerFloor() (string, error) {
	policy, err := s.GetReviewPolicy()
	if err != nil {
		return "", err
	}
	return policy.StrongestPlannedReviewerFloor(), nil
}
