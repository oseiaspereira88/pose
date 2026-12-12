package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 31, N804: a named handoff to a same-model agent is refused
// when the session level cannot be proved, as a named dispatch is.
func TestAHandoffRefusesAnUnprovableSessionLevel(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	plan := posemodel.ReviewBundlePlan{ReviewerFloor: posemodel.ReviewerLevelSession}
	policy := posemodel.DelegationPolicy{SchemaVersion: 2, Agents: map[string]posemodel.DelegationAgent{
		"twin":  {Vendor: "anthropic", Model: "opus", Session: &posemodel.ReviewerSession{}},
		"blind": {Vendor: "anthropic", Model: "opus"},
	}}
	impl := posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "opus", ExecutionDigest: "sha256:" + strings.Repeat("a", 64)}
	if err := handoffAgentCheck(root, plan, impl, policy, posemodel.ReviewerLevelSession, "twin"); err != nil {
		t.Fatalf("control: a provable session handoff was refused: %v", err)
	}
	if err := handoffAgentCheck(root, plan, impl, policy, posemodel.ReviewerLevelSession, "blind"); err == nil {
		t.Fatal("N804: a handoff to an agent that captures no session passed")
	}
	unsealed := impl
	unsealed.ExecutionDigest = ""
	if err := handoffAgentCheck(root, plan, unsealed, policy, posemodel.ReviewerLevelSession, "twin"); err == nil {
		t.Fatal("N804: a handoff for a seal with no execution digest passed")
	}
}
