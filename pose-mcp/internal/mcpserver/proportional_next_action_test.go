package mcpserver

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProportionalNextActionMCP(t *testing.T) {
	root, _, v := actionResolveFixture(t, `{"schema_version":1,"roles":{"maintainer":["human:maintainer"]}}`)
	ts := httptest.NewServer(NewWithRoots(pose.NewRoots(pose.RootsConfig{DefaultRoot: root, DefaultProjectID: v.Request.Project, Explicit: map[string]string{v.Request.Project: root}})).Handler("", ""))
	defer ts.Close()
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_obligations","arguments":{"holder":"human:maintainer","kind":"actor-action"}}}`)
	data, _ := json.Marshal(out.Result["structuredContent"])
	var r struct{ Attention pose.Attention }
	if json.Unmarshal(data, &r) != nil || len(r.Attention.ForActor) != 1 || len(r.Attention.Steps) != 1 || r.Attention.Steps[0].Interrupt || r.Attention.Steps[0].Handoff.Digest != v.Request.RequestDigest || len(r.Attention.Timings) != 1 {
		t.Fatal(out)
	}
}

func TestProportionalNextActionInputAndOperation(t *testing.T) {
	root, _, v := actionResolveFixture(t, `{"schema_version":1,"roles":{"maintainer":["human:maintainer"]}}`)
	ts := httptest.NewServer(NewWithRoots(pose.NewRoots(pose.RootsConfig{DefaultRoot: root, DefaultProjectID: v.Request.Project, Explicit: map[string]string{v.Request.Project: root}})).Handler("", ""))
	defer ts.Close()
	s := pose.Store{Root: root}
	for _, kind := range []string{pose.ActionInput, pose.ActionExternalOperation} {
		r := pose.ActionRequest{Kind: kind, Question: kind + "?", Origin: "spec:storage", Targets: []pose.NodeRef{{Artifact: "self"}}, Effects: []pose.ObligationEffect{{Phase: pose.PhaseReview, Mode: pose.EffectBlock}}, Recipient: pose.ObligationActor{Role: "maintainer"}, RequestedBy: pose.ActionPrincipal{Principal: "agent:impl"}}
		opened, e := pose.ActionWrites(s).OpenActionRequest(r, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		res := pose.ActionResolution{Type: pose.ActionEventAnswered, Actor: "human:maintainer", RequestID: opened.Request.ID, RequestDigest: opened.Request.RequestDigest, ExpectedRevision: 1, Answer: "private-value", IdempotencyKey: "abc"}
		if kind == pose.ActionExternalOperation {
			res.Answer = "done"
			res.Evidence = []string{"report.md"}
		}
		if _, e := pose.ActionWrites(s).ResolveActionRequest(res, time.Now()); e != nil {
			t.Fatal(e)
		}
	}
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_obligations","arguments":{"holder":"human:maintainer","kind":"actor-action"}}}`)
	data, _ := json.Marshal(out.Result["structuredContent"])
	var r pose.ObligationReport
	if json.Unmarshal(data, &r) != nil || strings.Contains(string(data), "private-value") {
		t.Fatal("invalid or exposed handoff")
	}
	seen := 0
	for _, o := range r.Obligations {
		h := o.Handoff
		if h == nil || h.ID == v.Request.ID {
			continue
		}
		if h.Revision != 2 || o.NextStep != nil || h.Kind == pose.ActionExternalOperation && len(h.EvidenceRefs) != 1 || h.Kind == pose.ActionInput && h.Outcome != "input-recorded" {
			t.Fatal(h)
		}
		seen++
	}
	if seen != 2 {
		t.Fatal(seen)
	}
}
