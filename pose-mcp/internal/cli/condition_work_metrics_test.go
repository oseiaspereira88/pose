package cli

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"testing"
)

func TestConditionMetricsCLI(t *testing.T) {
	t.Parallel()
	root := actionCLIFixture(t)
	if code, out := runPose(t, root, append(openArgs, "--apply")...); code != 0 {
		t.Fatal(out)
	}
	code, out := runPose(t, root, "stats", "governance", "--waits", "--json")
	var r struct{ Waits pose.GovernanceWaitReport }
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Waits.SchemaVersion != 2 || len(r.Waits.Conditions) != 1 || r.Waits.Conditions[0].Response != nil || r.Waits.Conditions[0].Pending == nil {
		t.Fatal(out)
	}
}
