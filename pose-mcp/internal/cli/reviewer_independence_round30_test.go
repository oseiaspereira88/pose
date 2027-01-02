package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 30, N706: a --independence weaker than the default is a usage
// error even where no reviewer adapter is configured: never a missing agent
// that would open a maintainer request.
func TestAWeakerIndependenceIsRefusedBeforeAvailability(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	os.MkdirAll(instPath(root, "policy"), 0o755)
	_, _, _, code, err := routeDelegateAgent(context.Background(), posemodel.ProjectRead{Root: root}, "review", "spec:x", "", delegateFlags{independence: settingapi.ReviewerLevelSession}, time.Now())
	if code != 2 || err == nil || !strings.Contains(err.Error(), "weaker than the project's default") || errors.Is(err, posemodel.ErrNoReviewerAdapter) {
		t.Fatalf("N706: a weaker override was not refused first: %d %v", code, err)
	}
}

// Batch round 30, N702: retiring delegated review removes a declared
// reviewer_floor, which the policy refuses without delegated review.
func TestRetiringDelegatedReviewRemovesTheFloor(t *testing.T) {
	delegationInitInput(t, "yes\n", true, true)
	root, _ := installedInstance(t)
	var out, errOut bytes.Buffer
	if code := initDelegation(root, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	path := instPath(root, "policy/review.json")
	raw, _ := os.ReadFile(path)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["delegated_review"] = true
	doc["reviewer_floor"] = map[string]any{"spec": "model"}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	os.WriteFile(path, raw, 0o644)
	if code, got := runPose(t, root, "adopt", "delegated-review", "--off", "--apply"); code != 0 || !strings.Contains(got, "remove reviewer_floor") {
		t.Fatalf("N702: retiring delegated review with a floor: %d %s", code, got)
	}
	if _, err := (posemodel.ReviewSettings{Root: root}).GetReviewPolicy(); err != nil {
		t.Fatalf("N702: the retired policy does not read: %v", err)
	}
}

func TestCanceledRoutingSkipsPolicyAndProbes(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, code, err := routeDelegateAgent(ctx, posemodel.ProjectRead{Root: t.TempDir()}, "review", "spec:a", "", delegateFlags{}, time.Now())
	if code != 130 || !errors.Is(err, context.Canceled) {
		t.Fatalf("%d %v", code, err)
	}
}
