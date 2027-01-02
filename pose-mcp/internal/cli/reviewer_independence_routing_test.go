package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Spec pose-reviewer-independence-levels R2: the default level comes from
// pose settings, --independence only raises it, and routing descends from
// it one level at a time to the floor.
func TestIndependenceDefaultAndOptIn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(instPath(root, "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelModel, Independence: "different-actor"}
	start, floor, err := reviewRoutingBounds(root, plan, "")
	if err != nil || start != settingapi.ReviewerLevelVendor || floor != settingapi.ReviewerLevelModel {
		t.Fatalf("default bounds: %s %s %v", start, floor, err)
	}
	if _, _, err := reviewRoutingBounds(root, posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelSession}, settingapi.ReviewerLevelModel); err == nil {
		t.Fatal("an opt-in weaker than the default vendor was accepted")
	}
	if start, floor, err := reviewRoutingBounds(root, plan, settingapi.ReviewerLevelVendor); err != nil || start != settingapi.ReviewerLevelVendor || floor != settingapi.ReviewerLevelVendor {
		t.Fatalf("the opt-in did not raise the dispatch's floor: %s %s %v", start, floor, err)
	}
	if got := posemodel.ReviewerRoutingLevels(settingapi.ReviewerLevelSession, settingapi.ReviewerLevelModel); len(got) != 1 || got[0] != settingapi.ReviewerLevelModel {
		t.Fatalf("a start below the floor was not raised to it: %v", got)
	}

	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"codex":  {Vendor: "openai", Model: "gpt"},
		"sonnet": {Vendor: "anthropic", Model: "sonnet"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", Source: posemodel.ImplementationDetected}
	eligible := []string{"codex", "sonnet"}
	both := map[string]posemodel.DelegationAvailability{"codex": {State: posemodel.DelegationAgentAvailable}, "sonnet": {State: posemodel.DelegationAgentAvailable}}
	// The default level goes first: another vendor while it is available.
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, both, time.Now(), settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelModel); err != nil || agent != "codex" {
		t.Fatalf("the default level was not tried first: %s %v", agent, err)
	}
	// Another vendor limited: one level down, another model.
	limited := map[string]posemodel.DelegationAvailability{"codex": {State: posemodel.DelegationAgentLimited}, "sonnet": {State: posemodel.DelegationAgentAvailable}}
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, limited, time.Now(), settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelModel); err != nil || agent != "sonnet" {
		t.Fatalf("routing did not descend to the model level: %s %v", agent, err)
	}
	// With the floor at vendor, it never descends.
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, limited, time.Now(), settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelVendor); err == nil {
		t.Fatalf("routing went below the floor: %s", agent)
	}
}

// R2: pose settings refuses a default below a floor review.json declares.
func TestTheIndependenceDefaultIsRefusedBelowTheFloor(t *testing.T) {
	root, _ := installFreshInstance(t)
	path := posemodel.InstancePath(root, "policy/review.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["reviewer_floor"] = map[string]string{"spec": settingapi.ReviewerLevelModel}
	// A floor applies to a delegated review only (batch round 27, N403).
	doc["delegated_review"] = true
	doc["authority_audience"] = "fixture-audience"
	doc["authority_project"] = "proj.fixture"
	t.Setenv("POSE_ISSUER_HOME", filepath.Join(t.TempDir(), "issuers"))
	key, err := posemodel.CreateIssuerKey("", "floor-fixture", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	doc["trusted_attestation_issuers"] = []string{key.Pin()}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runPose(t, root, "settings", "set", settingapi.SettingReviewIndependence, settingapi.ReviewerLevelSession); code == 0 || !strings.Contains(out, "floor") || strings.Contains(out, "cannot be read") {
		t.Fatalf("a default below the floor was not refused for the floor: %s", out)
	}
	if code, out := runPose(t, root, "settings", "set", settingapi.SettingReviewIndependence, settingapi.ReviewerLevelModel); code != 0 {
		t.Fatalf("a default at the floor was refused: %d %s", code, out)
	}
}

// Spec pose-reviewer-independence-levels R6: pose delegate agents --json
// states the levels, the default and the level each agent reaches.
func TestAgentsShowTheLevels(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(`"other": {"vendor": "openai", "model": "gpt", "cli": "sh", "commands": {"read": ["sh"]}}`,
		`"sibling": {"vendor": "anthropic", "model": "sonnet", "cli": "sh", "commands": {"read": ["sh"]}}`))
	code, out, _ := runPoseSplit(t, root, "delegate", "agents", "--json", "--lead", "anthropic/opus")
	var doc struct {
		Agents         []delegateAgentRow `json:"agents"`
		ReviewerLevels struct {
			Levels  []string `json:"levels"`
			Default string   `json:"default"`
		} `json:"reviewer_levels"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &doc) != nil {
		t.Fatalf("agents: %d %s", code, out)
	}
	if doc.ReviewerLevels.Default != settingapi.ReviewerLevelVendor || strings.Join(doc.ReviewerLevels.Levels, ",") != "vendor,model,session" {
		t.Fatalf("R6: the levels are not stated: %s", out)
	}
	byName := map[string]string{}
	for _, row := range doc.Agents {
		byName[row.Name] = row.ReviewerLevel
	}
	if byName["other"] != settingapi.ReviewerLevelVendor || byName["sibling"] != settingapi.ReviewerLevelModel {
		t.Fatalf("R6: the level each agent reaches: %v", byName)
	}
	// The bundle's explanation states the floor, the default and the levels.
	code, out = runPose(t, root, "review", "bundle", "spec:alpha", "--explain")
	if code != 0 && !strings.Contains(out, "review_bundle.id=") {
		t.Fatalf("bundle --explain: %d %s", code, out)
	}
	if !strings.Contains(out, "review_bundle.reviewer_levels=floor:") || !strings.Contains(out, "default:vendor levels:vendor,model,session") || !strings.Contains(out, "another vendor is preferred, not required") {
		t.Fatalf("R6: bundle --explain does not state the levels:\n%s", out)
	}
}

// Batch round 24, F4: a wait at the stronger level does not stop routing from
// descending to a weaker permitted level with an agent available now.
func TestAWaitDoesNotHideAnAvailableWeakerLevel(t *testing.T) {
	t.Parallel()
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelModel, Independence: "different-actor"}
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"codex":  {Vendor: "openai", Model: "gpt"},
		"sonnet": {Vendor: "anthropic", Model: "sonnet"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", Source: posemodel.ImplementationDetected}
	now := time.Now()
	avail := map[string]posemodel.DelegationAvailability{
		"codex":  {State: posemodel.DelegationAgentLimited, LimitedUntil: now.Add(time.Minute).UTC().Format(time.RFC3339Nano)},
		"sonnet": {State: posemodel.DelegationAgentAvailable},
	}
	agent, record, err := routeByIndependence(plan, impl, policy, []string{"codex", "sonnet"}, posemodel.ImplementationFromBundle, avail, now, settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelModel)
	if err != nil || agent != "sonnet" || record.Step == posemodel.DelegationStepWait {
		t.Fatalf("routing waited instead of descending: %s %+v %v", agent, record, err)
	}
	// At a vendor floor the wait stays the answer.
	agent, record, err = routeByIndependence(plan, impl, policy, []string{"codex", "sonnet"}, posemodel.ImplementationFromBundle, avail, now, settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelVendor)
	if err != nil || agent != "codex" || record.Step != posemodel.DelegationStepWait {
		t.Fatalf("a vendor floor did not wait for the vendor agent: %s %+v %v", agent, record, err)
	}
}

// Batch round 24, F3: an agent named with --agent is held to the floor and
// the opt-in as a routed one is.
func TestANamedAgentIsHeldToTheFloor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(instPath(root, "policy"), 0o755)
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"codex":  {Vendor: "openai", Model: "gpt"},
		"sonnet": {Vendor: "anthropic", Model: "sonnet"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", Source: posemodel.ImplementationDetected}
	model := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelModel, Independence: "different-actor"}
	if err := namedAgentReachesFloor(root, model, "", impl, policy, "sonnet"); err != nil {
		t.Fatalf("another model was refused at a model floor: %v", err)
	}
	if err := namedAgentReachesFloor(root, model, settingapi.ReviewerLevelVendor, impl, policy, "sonnet"); err == nil {
		t.Fatal("a vendor opt-in admitted a same-vendor agent")
	}
	vendor := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelVendor, Independence: "different-actor"}
	if err := namedAgentReachesFloor(root, vendor, "", impl, policy, "sonnet"); err == nil {
		t.Fatal("a vendor floor admitted a same-vendor agent")
	}
	if err := namedAgentReachesFloor(root, vendor, "", impl, policy, "codex"); err != nil {
		t.Fatalf("another vendor was refused: %v", err)
	}
}

// Batch round 24, F7: agents reports the effective floor, legacy
// independence included, and bundle --explain the level each agent reaches.
func TestTheLevelsReportTheEffectiveFloorAndEachAgent(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"},"review_bundles":true,"review_bundles_adopted_at":"2026-08-14","delegated_review":true,"authority_project":"proj.levels","authority_audience":"levels-audience","trusted_attestation_issuers":["levels-issuer#sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"],"reviewer_independence":{"spec":"same-actor-separate-execution"}}`)
	doc, err := reviewerLevelsDoc(posemodel.ReviewSettingsFor(root, nil))
	if err != nil {
		t.Fatal(err)
	}
	if floors, _ := doc["floor"].(map[string]string); floors["spec"] != settingapi.ReviewerLevelSession {
		t.Fatalf("the legacy floor is not reported: %v", doc["floor"])
	}
	writeDelegation(t, root, delegationPolicy(`"other": {"vendor": "openai", "model": "gpt", "cli": "sh", "commands": {"read": ["sh"]}}`))
	code, out := runPose(t, root, "review", "bundle", "spec:alpha", "--explain")
	if !strings.Contains(out, "review_bundle.reviewer_level.other=") {
		t.Fatalf("bundle --explain omits the level each agent reaches: %d\n%s", code, out)
	}
	// Batch round 31, N801: once the content is sealed with its
	// implementation, a read-only explain reports the level each agent
	// actually reaches against it, not unknown.
	if code, out := runPose(t, root, "review", "bundle", "spec:alpha", "--seal", "--lead", "anthropic/opus"); code != 0 {
		t.Fatalf("seal: %d\n%s", code, out)
	}
	code, out = runPose(t, root, "review", "bundle", "spec:alpha", "--explain")
	if !strings.Contains(out, "review_bundle.reviewer_level.other=vendor") {
		t.Fatalf("N801: a known seal's level is not reported: %d\n%s", code, out)
	}
}

// Batch round 26, N37: an explicit --independence binds a dispatch where
// delegated proof is not required too.
func TestAnExplicitIndependenceIsEnforcedWithoutDelegatedProof(t *testing.T) {
	// Sealed by no known session.
	t.Setenv("CODEX_THREAD_ID", "")
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(siblingAgent))
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "sibling", "--lead", "test/s-9", "--independence", "vendor")
	if code == 0 || !strings.Contains(out+errOut, "cannot reach the independence level vendor") {
		t.Fatalf("N37: an explicit vendor opt-in was not enforced: %d %s %s", code, out, errOut)
	}
}

// Batch round 26, N31: at the session level an agent of the same model
// available now is routed before a wait for another agent's reset.
func TestTheSessionTierRoutesAnAvailableAgentBeforeWaiting(t *testing.T) {
	t.Parallel()
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelSession}
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"codex": {Vendor: "openai", Model: "gpt"},
		"twin":  {Vendor: "anthropic", Model: "opus", Session: &posemodel.ReviewerSession{}},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", ExecutionDigest: "sha256:" + strings.Repeat("a", 64), Source: posemodel.ImplementationDetected}
	now := time.Now()
	avail := map[string]posemodel.DelegationAvailability{
		"codex": {State: posemodel.DelegationAgentLimited, LimitedUntil: now.Add(10 * time.Minute).Format(time.RFC3339Nano)},
		"twin":  {State: posemodel.DelegationAgentAvailable},
	}
	agent, record, err := routeByIndependence(plan, impl, policy, []string{"codex", "twin"}, posemodel.ImplementationFromBundle, avail, now, settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelSession)
	if err != nil || agent != "twin" || record.Step == posemodel.DelegationStepWait {
		t.Fatalf("N31: an available same-model agent was hidden behind a wait: %s %+v %v", agent, record, err)
	}
	// Batch round 30, N704 and N708: the session level is selected only
	// where it can be proved: a seal with its execution digest and an agent
	// that captures its session.
	unsealed := impl
	unsealed.ExecutionDigest = ""
	if agent, record, err := routeByIndependence(plan, unsealed, policy, []string{"codex", "twin"}, posemodel.ImplementationFromBundle, avail, now, settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelSession); err == nil && agent == "twin" && record.Step != posemodel.DelegationStepWait {
		t.Fatal("N704: a same-model agent was routed for a seal with no execution digest")
	}
	uncaptured := policy
	uncaptured.Agents = map[string]posemodel.DelegationAgent{"codex": policy.Agents["codex"], "twin": {Vendor: "anthropic", Model: "opus"}}
	if agent, record, err := routeByIndependence(plan, impl, uncaptured, []string{"codex", "twin"}, posemodel.ImplementationFromBundle, avail, now, settingapi.ReviewerLevelVendor, settingapi.ReviewerLevelSession); err == nil && agent == "twin" && record.Step != posemodel.DelegationStepWait {
		t.Fatal("N708: a same-model agent that captures no session was routed")
	}
	if err := namedAgentReachesFloor(t.TempDir(), plan, "", unsealed, policy, "twin"); err == nil {
		t.Fatal("N708: a named same-model agent passed for an unprovable session level")
	}
}

// Batch round 28, N507: a handoff keeps the predecessor's accepted opt-in
// as its floor even after the project default rose above it; the default
// still leads the preference.
func TestAHandoffKeepsThePredecessorsAcceptedFloor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(instPath(root, "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelSession}
	if _, _, err := reviewRoutingBounds(root, plan, settingapi.ReviewerLevelModel); err == nil {
		t.Fatal("control: a fresh dispatch accepted an opt-in below the default")
	}
	start, floor, err := handoffRoutingBounds(root, plan, settingapi.ReviewerLevelModel)
	if err != nil || start != settingapi.ReviewerLevelVendor || floor != settingapi.ReviewerLevelModel {
		t.Fatalf("N507: the handoff bounds: %s %s %v", start, floor, err)
	}
}

// Batch round 28, N508: a legacy different-actor plan is routed by level
// without adopted delegated proof or an opt-in, so the legacy fallback
// cannot take a same-model agent.
func TestALegacyDifferentActorPlanIsRoutedByLevel(t *testing.T) {
	t.Parallel()
	if !routingEnforced(false, "", posemodel.ReviewBundlePlan{Independence: "different-actor"}) {
		t.Fatal("N508: a different-actor plan bypassed level routing")
	}
	if routingEnforced(false, "", posemodel.ReviewBundlePlan{}) {
		t.Fatal("a plan with no floor above session was routed by level")
	}
}

// Batch round 31, N802: without --lead, every agents --json row carries
// reviewer_level, reached against the detected session, or an explicit
// unknown with the flag that resolves it.
func TestEveryAgentRowCarriesAReviewerLevel(t *testing.T) {
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(`"other": {"vendor": "openai", "model": "gpt", "cli": "sh", "commands": {"read": ["sh"]}}`))
	for _, name := range []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "CODEX_SANDBOX", "CODEX_CI"} {
		t.Setenv(name, "")
	}
	_, out := runPose(t, root, "delegate", "agents", "--json")
	if !strings.Contains(out, `"reviewer_level": "unknown: no implementing session is detected; pass --lead`) {
		t.Fatalf("N802: an unresolved session left the level out: %s", out)
	}
	t.Setenv("CLAUDECODE", "1")
	_, out = runPose(t, root, "delegate", "agents", "--json")
	if !strings.Contains(out, `"reviewer_level": "vendor"`) {
		t.Fatalf("N802: the detected session's level is not reported: %s", out)
	}
}

// Batch round 32, N903: a bare --lead vendor takes routing.lead_models, as
// sealing does, so another model of that vendor is shown at model level.
func TestABareLeadVendorTakesItsConfiguredModel(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, `{"schema_version": 2, "agents": {"other": {"vendor": "claude", "model": "sonnet", "cli": "sh", "commands": {"read": ["sh"]}}}, "purposes": {"review": {"max_runs_per_bundle": 5}}, "routing": {"lead_models": {"claude": "opus"}}}`)
	_, out := runPose(t, root, "delegate", "agents", "--json", "--lead", "claude")
	if !strings.Contains(out, `"reviewer_level": "model"`) {
		t.Fatalf("N903: the configured lead model is not used: %s", out)
	}
}

// Batch round 34, N1104: a review policy that cannot be read is said by
// agents --json, which fails, rather than leaving the levels out.
func TestAgentsSayLevelsThatCannotBeRead(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(`"other": {"vendor": "openai", "model": "gpt", "cli": "sh", "commands": {"read": ["sh"]}}`))
	if err := os.WriteFile(instPath(root, "policy/review.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runPoseSplit(t, root, "delegate", "agents", "--json", "--lead", "anthropic/opus")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) != nil {
		t.Fatalf("agents --json: %d %s", code, out)
	}
	if code == 0 || doc["reviewer_levels_error"] == nil {
		t.Fatalf("N1104: the levels were left out silently: %d %s", code, out)
	}
}
