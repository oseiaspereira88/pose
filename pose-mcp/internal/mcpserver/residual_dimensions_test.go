package mcpserver

import (
	"reflect"
	"testing"
)

func TestResidualDimensionsMCP(t *testing.T) {
	ts := followupParityServer(t, "---\nslug: origin\nstatus: in-progress\n---\n\n```pose-residual\nsubject=spec:origin#cache\nnature=technical-debt\ndecision=cache\ncost=memory\ntrigger=load\n```\n\n## 7. Final Report\n### Follow-ups\n- [open] @id(cache) Cache (owner:@core crit:high review:2026-01-01)\n")
	_, backlog := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_get_followups","arguments":{}}}`)
	_, report := post(t, ts, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"pose_obligations","arguments":{"kind":"residual-debt"}}}`)
	if backlog.Error != nil || report.Error != nil || backlog.Result["isError"] != false || report.Result["isError"] != false {
		t.Fatal(backlog, report)
	}
	items := backlog.Result["structuredContent"].(map[string]any)["items"].([]any)
	data := report.Result["structuredContent"].(map[string]any)
	obs := data["obligations"].([]any)
	att := data["attention"].(map[string]any)
	if len(items) != 1 || len(obs) != 1 || len(att["blocking"].(map[string]any)) != 0 {
		t.Fatal(data, items)
	}
	d := items[0].(map[string]any)["dimensions"].(map[string]any)
	view := obs[0].(map[string]any)["observation"].(map[string]any)["dimensions"]
	groups := att["residual_groups"].(map[string]any)
	if d["nature"] != "technical-debt" || !reflect.DeepEqual(d, view) || groups["open_followups"] != float64(1) || groups["routing_candidates"] != float64(0) {
		t.Fatal(view, d, groups)
	}
}
