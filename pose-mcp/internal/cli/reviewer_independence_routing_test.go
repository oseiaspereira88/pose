package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-reviewer-independence-levels R2: the default level comes from
// pose settings, --independence only raises it, and routing descends from
// it one level at a time to the floor.
func TestIndependenceDefaultAndOptIn(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: posemodel.ReviewerLevelModel, Independence: "different-actor"}
	start, floor, err := reviewRoutingBounds(root, plan, "")
	if err != nil || start != posemodel.ReviewerLevelVendor || floor != posemodel.ReviewerLevelModel {
		t.Fatalf("default bounds: %s %s %v", start, floor, err)
	}
	if _, _, err := reviewRoutingBounds(root, posemodel.ReviewBundlePlan{ReviewerFloor: posemodel.ReviewerLevelSession}, posemodel.ReviewerLevelModel); err == nil {
		t.Fatal("an opt-in weaker than the default vendor was accepted")
	}
	if start, floor, err := reviewRoutingBounds(root, plan, posemodel.ReviewerLevelVendor); err != nil || start != posemodel.ReviewerLevelVendor || floor != posemodel.ReviewerLevelVendor {
		t.Fatalf("the opt-in did not raise the dispatch's floor: %s %s %v", start, floor, err)
	}
	if got := posemodel.ReviewerRoutingLevels(posemodel.ReviewerLevelSession, posemodel.ReviewerLevelModel); len(got) != 1 || got[0] != posemodel.ReviewerLevelModel {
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
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, both, time.Now(), posemodel.ReviewerLevelVendor, posemodel.ReviewerLevelModel); err != nil || agent != "codex" {
		t.Fatalf("the default level was not tried first: %s %v", agent, err)
	}
	// Another vendor limited: one level down, another model.
	limited := map[string]posemodel.DelegationAvailability{"codex": {State: posemodel.DelegationAgentLimited}, "sonnet": {State: posemodel.DelegationAgentAvailable}}
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, limited, time.Now(), posemodel.ReviewerLevelVendor, posemodel.ReviewerLevelModel); err != nil || agent != "sonnet" {
		t.Fatalf("routing did not descend to the model level: %s %v", agent, err)
	}
	// With the floor at vendor, it never descends.
	if agent, _, err := routeByIndependence(plan, impl, policy, eligible, posemodel.ImplementationFromBundle, limited, time.Now(), posemodel.ReviewerLevelVendor, posemodel.ReviewerLevelVendor); err == nil {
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
	doc["reviewer_floor"] = map[string]string{"spec": posemodel.ReviewerLevelModel}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runPose(t, root, "settings", "set", posemodel.SettingReviewIndependence, posemodel.ReviewerLevelSession); code == 0 {
		t.Fatalf("a default below the floor was accepted: %s", out)
	}
	if code, out := runPose(t, root, "settings", "set", posemodel.SettingReviewIndependence, posemodel.ReviewerLevelModel); code != 0 {
		t.Fatalf("a default at the floor was refused: %d %s", code, out)
	}
}

// Spec pose-reviewer-independence-levels R6: pose delegate agents --json
// states the levels, the default and the level each agent reaches.
func TestAgentsShowTheLevels(t *testing.T) {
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
	if doc.ReviewerLevels.Default != posemodel.ReviewerLevelVendor || strings.Join(doc.ReviewerLevels.Levels, ",") != "vendor,model,session" {
		t.Fatalf("R6: the levels are not stated: %s", out)
	}
	byName := map[string]string{}
	for _, row := range doc.Agents {
		byName[row.Name] = row.ReviewerLevel
	}
	if byName["other"] != posemodel.ReviewerLevelVendor || byName["sibling"] != posemodel.ReviewerLevelModel {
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
