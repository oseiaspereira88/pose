package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 31, N804: a named handoff to a same-model agent is refused
// when the session level cannot be proved, as a named dispatch is.
func TestAHandoffRefusesAnUnprovableSessionLevel(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: settingapi.ReviewerLevelSession}
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"twin":  {Vendor: "anthropic", Model: "opus", Session: &posemodel.ReviewerSession{}},
		"blind": {Vendor: "anthropic", Model: "opus"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", ExecutionDigest: "sha256:" + strings.Repeat("a", 64)}
	if err := handoffAgentCheck(root, plan, impl, policy, settingapi.ReviewerLevelSession, "twin"); err != nil {
		t.Fatalf("control: a provable session handoff was refused: %v", err)
	}
	if err := handoffAgentCheck(root, plan, impl, policy, settingapi.ReviewerLevelSession, "blind"); err == nil {
		t.Fatal("N804: a handoff to an agent that captures no session passed")
	}
	unsealed := impl
	unsealed.ExecutionDigest = ""
	if err := handoffAgentCheck(root, plan, unsealed, policy, settingapi.ReviewerLevelSession, "twin"); err == nil {
		t.Fatal("N804: a handoff for a seal with no execution digest passed")
	}
}

// Batch round 31, N803: a legacy same-actor-separate-execution plan with
// prefer any still takes an available other vendor before a listed twin.
func TestALegacyPlanTakesAnotherVendorFirst(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{Independence: "same-actor-separate-execution"}
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Routing: &posemodel.DelegationRouting{Prefer: posemodel.DelegationPreferAny}, Agents: map[string]posemodel.DelegationAgent{
		"a-twin":  {Vendor: "anthropic", Model: "opus", Session: &posemodel.ReviewerSession{}},
		"z-codex": {Vendor: "openai", Model: "gpt"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", ExecutionDigest: "sha256:" + strings.Repeat("a", 64), Source: posemodel.ImplementationDetected}
	avail := map[string]posemodel.DelegationAvailability{"a-twin": {State: posemodel.DelegationAgentAvailable}, "z-codex": {State: posemodel.DelegationAgentAvailable}}
	agent, _, err, berr := routeReviewByLevel(root, plan, "", impl, policy, []string{"a-twin", "z-codex"}, posemodel.ImplementationFromBundle, avail, time.Now())
	if berr != nil || err != nil || agent != "z-codex" {
		t.Fatalf("N803: the legacy plan routed %q (%v %v)", agent, err, berr)
	}
}
