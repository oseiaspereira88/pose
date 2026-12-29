package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Spec pose-reviewer-independence-levels R1: the policy's floor sets what a
// delegated review approves at; without one, the legacy independence maps
// as the ADR says: the fixture's same-actor-separate-execution is the
// session level (batch round 24, F2).
func TestReviewIndependenceFloor(t *testing.T) {
	for _, tc := range []struct {
		floor, independence string
	}{
		{"", "same-actor-separate-execution"},
		{settingapi.ReviewerLevelSession, "same-actor-separate-execution"},
		{settingapi.ReviewerLevelModel, "different-actor"},
		{settingapi.ReviewerLevelVendor, "different-actor"},
	} {
		store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
		policy, _, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS))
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
		plan, err := ReviewPlans(store).ReviewPlan("spec:backend")
		if err != nil {
			t.Fatalf("floor %q: %v", tc.floor, err)
		}
		wantFloor := tc.floor
		if wantFloor == "" {
			wantFloor = settingapi.ReviewerLevelSession
		}
		if plan.Independence != tc.independence || plan.ReviewerFloor != wantFloor {
			t.Fatalf("floor %q: independence %s floor %q", tc.floor, plan.Independence, plan.ReviewerFloor)
		}
	}
	store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
	policy, _, _ := loadReviewPolicy(store.Root, FilesOrNative(store.FS))
	policy.ReviewerFloor = map[string]string{"spec": "other-vendor"}
	raw, _ := json.Marshal(policy)
	writeReviewFixture(t, store.Root, ".pose/policy/review.json", string(raw))
	if _, err := ReviewPlans(store).ReviewPlan("spec:backend"); err == nil || !strings.Contains(err.Error(), "reviewer floor") {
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
		{"another session", settingapi.ReviewerLevelSession, "sha256:a", "sha256:b", same, true},
		{"the sealing session", settingapi.ReviewerLevelSession, "sha256:a", "sha256:a", same, false},
		{"no sealing session", settingapi.ReviewerLevelSession, "", "sha256:b", same, false},
		{"no reviewer session", settingapi.ReviewerLevelSession, "sha256:a", "", same, false},
		{"another model at a session floor", settingapi.ReviewerLevelSession, "sha256:a", "sha256:a", other, true},
		{"another model at a model floor", settingapi.ReviewerLevelModel, "", "", other, true},
		{"another session at a model floor", settingapi.ReviewerLevelModel, "sha256:a", "sha256:b", same, false},
		{"another model at a vendor floor", settingapi.ReviewerLevelVendor, "", "", other, false},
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
		{"vendor floor, other vendor", plan(settingapi.ReviewerLevelVendor, "different-actor"), "openai", "gpt", true},
		{"vendor floor, other model", plan(settingapi.ReviewerLevelVendor, "different-actor"), "anthropic", "sonnet", false},
		{"model floor, other model", plan(settingapi.ReviewerLevelModel, "different-actor"), "anthropic", "sonnet", true},
		{"model floor, same model", plan(settingapi.ReviewerLevelModel, "different-actor"), "anthropic", "opus", false},
		{"session floor, same model", plan(settingapi.ReviewerLevelSession, "same-actor-separate-execution"), "anthropic", "opus", true},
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
		{ReviewRunAssurance{}, "; reviewer level unproved"},
		{ReviewRunAssurance{ReviewerLevel: settingapi.ReviewerLevelSession}, "; reviewer level session"},
	} {
		run := c.run
		if text := RenderReviewAssurance(ReviewAssurance{Run: &run}); !strings.Contains(text, c.want) {
			t.Fatalf("R5: %q does not state %q", text, c.want)
		}
	}
}

// Spec pose-reviewer-independence-levels R7: no shipped doc calls another
// vendor mandatory, and the levels table is the engine's levels.
func TestDocsDoNotMandateAnotherVendor(t *testing.T) {
	repo, _ := filepath.Abs("../../..")
	mandatory := regexp.MustCompile(`(?i)\b(another|other|different|outro) vendor (is|é) (required|mandatory|obrigat[óo]rio)|\b(must|deve)\b[^.\n]{0,40}\b(another|outro) vendor\b`)
	categorical := regexp.MustCompile(`(?i)\bdelega\w* (is )?on,? (a new|every|each) plan requires a different actor|\bdelegated review (always )?requires a different actor|\badopted capability requires\s+different-actor\s+review|\bcapacidade adotada exige\s+review\s+different-actor|\bonly an explicit disabled decision\s+allows|\bs[óo] uma decis[ãa]o explicitamente desligada\s+permite`)
	// Both languages and every scaffold copy, AGENTS.md included (batch
	// round 31, N805).
	docs := []string{"POSE.md", "AGENTS.md", "locales/pt-BR/POSE.md", "locales/pt-BR/AGENTS.md",
		"pose-mcp/internal/scaffold/dist/POSE.md", "pose-mcp/internal/scaffold/dist/AGENTS.md",
		"pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md", "pose-mcp/internal/scaffold/dist/locales/pt-BR/AGENTS.md"}
	for _, pattern := range []string{"docs-site/docs/*.md", ".agents/skills/*/SKILL.md", "locales/pt-BR/.agents/skills/*/SKILL.md", "pose-mcp/internal/scaffold/dist/.agents/skills/*/SKILL.md", "pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/*/SKILL.md"} {
		matches, _ := filepath.Glob(filepath.Join(repo, pattern))
		for _, m := range matches {
			rel, _ := filepath.Rel(repo, m)
			docs = append(docs, rel)
		}
	}
	read := 0
	for _, doc := range docs {
		raw, err := os.ReadFile(filepath.Join(repo, doc))
		if err != nil {
			continue
		}
		read++
		if m := mandatory.Find(raw); m != nil {
			t.Errorf("R7: %s calls another vendor mandatory: %q", doc, m)
		}
		// A categorical different-actor requirement contradicts the
		// session floor (batch round 24, F8).
		if m := categorical.Find(raw); m != nil {
			t.Errorf("R7: %s states delegation always requires a different actor: %q", doc, m)
		}
	}
	if read < 10 {
		t.Fatalf("R7: only %d docs were read; the check proves nothing", read)
	}
	raw, err := os.ReadFile(filepath.Join(repo, "docs-site/docs/review-and-trust.md"))
	if err != nil {
		t.Fatal(err)
	}
	section := string(raw)
	start := strings.Index(section, "## Reviewer independence levels")
	if start < 0 {
		t.Fatal("R7: review-and-trust.md has no levels section")
	}
	section = section[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	levels := []string{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 3 || strings.HasPrefix(strings.TrimSpace(cells[1]), "---") || strings.TrimSpace(cells[1]) == "Level" {
			continue
		}
		levels = append(levels, strings.TrimSpace(cells[1]))
	}
	if strings.Join(levels, ",") != strings.Join(ReviewerLevels, ",") {
		t.Fatalf("R7: the levels table says %v, the engine %v", levels, ReviewerLevels)
	}
}

// Batch round 24, F1: the protected baseline honours the baseline's reviewer
// floor: a session floor is kept, and a weaker working-tree floor is restored.
func TestTheProtectedBaselineKeepsTheReviewerFloor(t *testing.T) {
	scope := ScopeRef{Kind: "spec"}
	baseline := func(floor string) reviewPolicyBaseline {
		return reviewPolicyBaseline{Policy: ReviewPolicy{Enabled: true, DelegatedReview: true, ReviewerFloor: map[string]string{"spec": floor}}}
	}
	current := ReviewPolicy{Enabled: true, DelegatedReview: true}
	plan := ReviewPlan{Independence: "same-actor-separate-execution", ReviewerFloor: settingapi.ReviewerLevelSession}
	applyProtectedPolicyBaseline(&plan, baseline(settingapi.ReviewerLevelSession), current, scope, reviewPlanContext{})
	if plan.Independence == "different-actor" || plan.ReviewerFloor != settingapi.ReviewerLevelSession {
		t.Fatalf("a baseline session floor was raised: %+v", plan)
	}
	plan = ReviewPlan{Independence: "same-actor-separate-execution", ReviewerFloor: settingapi.ReviewerLevelSession}
	applyProtectedPolicyBaseline(&plan, baseline(settingapi.ReviewerLevelVendor), current, scope, reviewPlanContext{})
	if plan.ReviewerFloor != settingapi.ReviewerLevelVendor || plan.Independence != "different-actor" || !strings.Contains(strings.Join(plan.PolicyBaseline.Weakened, ","), "reviewer_floor:session") {
		t.Fatalf("a weakened floor was not restored to the baseline's vendor: %+v", plan)
	}
}

// Batch round 24, F9: reviewer_floor names only scope kinds the policy
// governs, as the legacy maps do.
func TestAReviewerFloorOfAnUnknownScopeIsRefused(t *testing.T) {
	store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
	policy, _, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS))
	if err != nil {
		t.Fatal(err)
	}
	policy.ReviewerFloor = map[string]string{"specs": settingapi.ReviewerLevelModel}
	policy.DelegatedReview = true
	policy.AuthorityAudience = "fixture-audience"
	policy.AuthorityProject = "proj.fixture"
	t.Setenv("POSE_ISSUER_HOME", filepath.Join(t.TempDir(), "issuers"))
	key, err := CreateIssuerKey("", "floor-fixture", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	policy.TrustedAttestationIssuers = []string{key.Pin()}
	raw, _ := json.Marshal(policy)
	writeReviewFixture(t, store.Root, ".pose/policy/review.json", string(raw))
	if _, _, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS)); err == nil || !strings.Contains(err.Error(), "reviewer_floor") {
		t.Fatalf("an unknown scope kind was accepted: %v", err)
	}
}

// Batch round 27, N402: a declared session floor beside a different-actor
// independence reports the model floor planning enforces; N403: a floor
// without delegated review is refused.
func TestAFloorIsReportedAsPlanningEnforcesIt(t *testing.T) {
	p := ReviewPolicy{DelegatedReview: true, ReviewerFloor: map[string]string{"spec": settingapi.ReviewerLevelSession}, ReviewerIndependence: map[string]string{"spec": "different-actor"}}
	if got := p.PlannedReviewerFloor("spec"); got != settingapi.ReviewerLevelModel {
		t.Fatalf("N402: a session floor beside different-actor reported %q, want model", got)
	}
	p.ReviewerIndependence = nil
	if got := p.PlannedReviewerFloor("spec"); got != settingapi.ReviewerLevelSession {
		t.Fatalf("a session floor alone reported %q", got)
	}
	store := progressiveReviewFixture(t, "low", "internal", "api/server.go")
	policy, _, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS))
	if err != nil {
		t.Fatal(err)
	}
	policy.ReviewerFloor = map[string]string{"spec": settingapi.ReviewerLevelModel}
	policy.DelegatedReview = false
	raw, _ := json.Marshal(policy)
	writeReviewFixture(t, store.Root, ".pose/policy/review.json", string(raw))
	if _, _, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS)); err == nil || !strings.Contains(err.Error(), "needs delegated_review") {
		t.Fatalf("N403: a floor without delegated review was accepted: %v", err)
	}
}

// Batch round 32, N901: the level signed and compared is derived against
// the seal, so a same-model review in another signed session states session.
func TestTheSignedLevelIsDerivedAgainstTheSeal(t *testing.T) {
	var b ReviewBundle
	b.Payload.Implementation = &ReviewBundleImplementation{Vendor: "anthropic", Model: "m", ExecutionDigest: "sha256:a"}
	a := ReviewRunAssurance{}
	a.ReviewerLevel = runLevelAgainstSeal(b, ReviewRun{SessionDigest: "sha256:b"}, a)
	if got := RunReviewerLevel(a); got != settingapi.ReviewerLevelSession {
		t.Fatalf("N901: another session states %q", got)
	}
	a = ReviewRunAssurance{}
	a.ReviewerLevel = runLevelAgainstSeal(b, ReviewRun{SessionDigest: "sha256:a"}, a)
	if got := RunReviewerLevel(a); got != "unproved" {
		t.Fatalf("N901: the sealing session states %q", got)
	}
}
