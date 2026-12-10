package pose

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Spec pose-reviewer-independence-levels R1: the policy's floor sets what a
// delegated review approves at; without one, another vendor or model.
func TestReviewIndependenceFloor(t *testing.T) {
	for _, tc := range []struct {
		floor, independence string
	}{
		{"", "different-actor"},
		{ReviewerLevelSession, "same-actor-separate-execution"},
		{ReviewerLevelModel, "different-actor"},
		{ReviewerLevelVendor, "different-actor"},
	} {
		store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
		policy, _, err := store.loadReviewPolicy()
		if err != nil {
			t.Fatal(err)
		}
		useIssuerHome(t)
		key, err := CreateIssuerKey(store.Root, "levels-executor", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if tc.floor != "" {
			policy.ReviewerFloor = map[string]string{"spec": tc.floor}
		}
		raw, _ := json.Marshal(policy)
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc)
		doc["delegated_review"], doc["authority_project"], doc["authority_audience"], doc["trusted_attestation_issuers"] = true, "proj.levels", "levels-audience", []string{key.Pin()}
		raw, _ = json.Marshal(doc)
		writeReviewFixture(t, store.Root, ".pose/policy/review.json", string(raw))
		plan, err := store.ReviewPlan("spec:backend")
		if err != nil {
			t.Fatalf("floor %q: %v", tc.floor, err)
		}
		if plan.Independence != tc.independence || plan.ReviewerFloor != tc.floor {
			t.Fatalf("floor %q: independence %s floor %q", tc.floor, plan.Independence, plan.ReviewerFloor)
		}
	}
	store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
	policy, _, _ := store.loadReviewPolicy()
	policy.ReviewerFloor = map[string]string{"spec": "other-vendor"}
	raw, _ := json.Marshal(policy)
	writeReviewFixture(t, store.Root, ".pose/policy/review.json", string(raw))
	if _, err := store.ReviewPlan("spec:backend"); err == nil || !strings.Contains(err.Error(), "reviewer floor") {
		t.Fatalf("R1: an unknown floor was accepted: %v", err)
	}
}

// Spec pose-reviewer-independence-levels R4: the session level is proved
// against the sealing session only; vendor and model floors are not met by
// a weaker run.
func TestSessionLevelIsProvedAgainstTheSeal(t *testing.T) {
	bundle := func(floor, sealing string) ReviewBundle {
		var b ReviewBundle
		b.Payload.Plan.ReviewerFloor = floor
		b.Payload.Implementation = &ReviewBundleImplementation{Vendor: "anthropic", Model: "m", ExecutionDigest: sealing}
		return b
	}
	same := ReviewRunAssurance{}
	other := ReviewRunAssurance{ModelDifference: true}
	for _, tc := range []struct {
		name      string
		floor     string
		sealing   string
		session   string
		assurance ReviewRunAssurance
		ok        bool
	}{
		{"another session", ReviewerLevelSession, "sha256:a", "sha256:b", same, true},
		{"the sealing session", ReviewerLevelSession, "sha256:a", "sha256:a", same, false},
		{"no sealing session", ReviewerLevelSession, "", "sha256:b", same, false},
		{"no reviewer session", ReviewerLevelSession, "sha256:a", "", same, false},
		{"another model at a session floor", ReviewerLevelSession, "sha256:a", "sha256:a", other, true},
		{"another model at a model floor", ReviewerLevelModel, "", "", other, true},
		{"another session at a model floor", ReviewerLevelModel, "sha256:a", "sha256:b", same, false},
		{"another model at a vendor floor", ReviewerLevelVendor, "", "", other, false},
		{"no floor", "", "", "", same, true},
	} {
		why := reviewerLevelShortfall(bundle(tc.floor, tc.sealing), ReviewRun{SessionDigest: tc.session}, tc.assurance)
		if (why == "") != tc.ok {
			t.Fatalf("%s: shortfall %q", tc.name, why)
		}
	}
}

// Spec pose-reviewer-independence-levels R3: an agent that cannot reach the
// floor is never a routing candidate; without a floor, a different-actor plan
// needs another vendor or model.
func TestRoutingStopsAtTheFloor(t *testing.T) {
	plan := func(floor, independence string) ReviewBundlePlan {
		return ReviewBundlePlan{ReviewerFloor: floor, Independence: independence}
	}
	for _, tc := range []struct {
		name          string
		plan          ReviewBundlePlan
		vendor, model string
		ok            bool
	}{
		{"vendor floor, other vendor", plan(ReviewerLevelVendor, "different-actor"), "openai", "gpt", true},
		{"vendor floor, other model", plan(ReviewerLevelVendor, "different-actor"), "anthropic", "sonnet", false},
		{"model floor, other model", plan(ReviewerLevelModel, "different-actor"), "anthropic", "sonnet", true},
		{"model floor, same model", plan(ReviewerLevelModel, "different-actor"), "anthropic", "opus", false},
		{"session floor, same model", plan(ReviewerLevelSession, "same-actor-separate-execution"), "anthropic", "opus", true},
		{"legacy different-actor, same model", plan("", "different-actor"), "anthropic", "opus", false},
		{"legacy different-actor, other model", plan("", "different-actor"), "anthropic", "sonnet", true},
	} {
		if got := AgentCanReachFloor(tc.plan, "anthropic", "opus", tc.vendor, tc.model); got != tc.ok {
			t.Fatalf("%s: %t", tc.name, got)
		}
	}
}

// Spec pose-reviewer-independence-levels R5: the assurance states the level
// the run reached.
func TestAchievedLevelIsDisclosed(t *testing.T) {
	for _, c := range []struct {
		run  ReviewRunAssurance
		want string
	}{
		{ReviewRunAssurance{VendorDifference: true, ModelDifference: true}, "; reviewer level vendor"},
		{ReviewRunAssurance{ModelDifference: true}, "; reviewer level model"},
		{ReviewRunAssurance{}, "; reviewer level session (proved"},
	} {
		run := c.run
		if text := RenderReviewAssurance(ReviewAssurance{Run: &run}); !strings.Contains(text, c.want) {
			t.Fatalf("R5: %q does not state %q", text, c.want)
		}
	}
}
