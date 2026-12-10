package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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
