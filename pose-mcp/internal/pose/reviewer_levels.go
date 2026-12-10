package pose

// Reviewer independence levels (spec pose-reviewer-independence-levels;
// ADR 2026-12-10-reviewer-independence-levels), strongest first.
const (
	ReviewerLevelVendor  = "vendor"
	ReviewerLevelModel   = "model"
	ReviewerLevelSession = "session"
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
	floor := plan.ReviewerFloor
	if floor == "" && plan.Independence == "different-actor" {
		floor = ReviewerLevelModel
	}
	achieved := AchievedIndependence(implVendor, implModel, vendor, model)
	switch floor {
	case ReviewerLevelVendor:
		return achieved == IndependenceDifferentVendor
	case ReviewerLevelModel:
		return achieved == IndependenceDifferentVendor || achieved == IndependenceDifferentModel
	}
	return true
}
