package mcpserver

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"testing"
)

func TestConditionMetricsMCP(t *testing.T) {
	_, ts, v := actionResolveFixture(t, `{"schema_version":1,"roles":{"maintainer":["human:maintainer"]}}`)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_governance_stats","arguments":{"waits":true}}}`)
	data, _ := json.Marshal(out.Result["structuredContent"])
	var r struct{ Waits pose.GovernanceWaitReport }
	if json.Unmarshal(data, &r) != nil || r.Waits.SchemaVersion != 2 || len(r.Waits.Conditions) != 1 || r.Waits.Conditions[0].ID != v.Request.ID || r.Waits.Conditions[0].Response != nil {
		t.Fatal(out)
	}
}
