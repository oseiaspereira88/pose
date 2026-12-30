package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProportionalNextAction(t *testing.T) {
	s := actionFixture(t)
	now := time.Now()
	const actor = "human:maintainer"
	report := ObligationReport{Snapshot: ObligationSnapshot{Coherent: true}, Query: ObligationQuery{Holder: actor}}
	for i, kind := range []string{ActionApproval, ActionInput, ActionExternalOperation, ActionDecision} {
		r := decisionRequest()
		r.Kind = kind
		r.Question = kind + "?"
		if kind != ActionDecision {
			r.Recommend = ""
			r.Options = nil
		}
		r.Effects = []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}}
		if i == 0 {
			r.Recipient = ObligationActor{Principal: actor}
			r.Subject = &ActionSubject{Node: r.Targets[0]}
		}
		if i == 3 {
			r.Effects[0].Mode = EffectAdvisory
		}
		v, err := ActionWrites(s).OpenActionRequest(r, now)
		if err != nil {
			t.Fatal(err)
		}
		o := actionObligation(v.Request.Project, v)
		o.Handoff = actionProjectionFor(s).actionHandoff(v, actor, now)
		report.Obligations = append(report.Obligations, o)
		p := proportionalStep(o, "")
		if p.Interrupt || p.Class != []string{"person", "input", "external-operation", "advisory"}[i] || !o.Handoff.HolderMatch {
			t.Fatal(p)
		}
		if i == 3 {
			if g := PresentActionRequests([]ActionRequestView{v}, ""); g.Groups[0].EarliestPhase != EffectAdvisory || g.InterruptNow != 0 {
				t.Fatal(g)
			}
			continue
		}
		res := answer(v, actor, []string{"decline", "private input", "done"}[i], "k1")
		if i == 2 {
			if _, err = ActionWrites(s).ResolveActionRequest(res, now); err == nil {
				t.Fatal("external operation needs evidence")
			}
			res.Evidence = []string{"proof.md"}
		}
		after, err := ActionWrites(s).ResolveActionRequest(res, now)
		if err != nil {
			t.Fatal(err)
		}
		h := actionProjectionFor(s).actionHandoff(after, actor, now)
		b, _ := json.Marshal(h)
		if strings.Contains(string(b), "private input") || h.Authority != "admitted-under-current-policy" || h.Revision != 2 || h.Digest != v.Request.RequestDigest {
			t.Fatal(h)
		}
		if i == 0 {
			if h.Outcome != "decline" || nextActionStep(after).Kind != "remediate-or-waive" {
				t.Fatal(h)
			}
		} else if nextActionStep(after) != nil {
			t.Fatal("asked again")
		}
		if i == 2 && len(h.EvidenceRefs) != 1 {
			t.Fatal(h)
		}
	}
	a := BuildAttention(report, "")
	if len(a.ForActor) != 3 || len(a.Advisory) != 1 || len(a.Gates) != 0 || len(a.Batches) != 2 {
		t.Fatal(a)
	}
	report.Query.Holder = ""
	if a := BuildAttention(report, actor); len(a.ForActor) != 1 || len(a.Blocking[PhaseCloseout]) != 3 {
		t.Fatal(a)
	}
	if _, e := ObligationsFor(s).ProjectObligations(ObligationQuery{Holder: "human:*"}); e == nil {
		t.Fatal("wildcard holder")
	}
	if p := proportionalStep(Obligation{Observation: ObligationObservation{Coverage: CoverageLegacyOpaque}, Effects: []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}}}, ""); p.Class != "legacy-diagnostic" || p.Limit == "" {
		t.Fatal(p)
	}
}

func TestProportionalNextActionReplay(t *testing.T) {
	s := actionFixture(t)
	now := time.Now()
	r := decisionRequest()
	r.Subject = &ActionSubject{Path: "file.md"}
	path := filepath.Join(s.Root, "file.md")
	os.WriteFile(path, []byte("v1"), 0644)
	v, e := ActionWrites(s).OpenActionRequest(r, now)
	if e != nil {
		t.Fatal(e)
	}
	const actor = "human:maintainer"
	res := answer(v, actor, "preserve-v1", "k1")
	for range 2 {
		after, e := ActionWrites(s).ResolveActionRequest(res, now)
		if e != nil || after.Revision != 2 || nextActionStep(after) != nil {
			t.Fatal(after, e)
		}
	}
	os.WriteFile(path, []byte("v2"), 0644)
	stale, e := ActionHistoryFor(s).LoadActionRequest(v.Request.ID)
	if e != nil || actionProjectionFor(s).actionHandoff(stale, actor, now).Limit == "" || nextActionStep(stale).Kind != "replace-request" {
		t.Fatal(stale, e)
	}
	writeActionPolicy(t, s, map[string]any{"schema_version": 1, "roles": map[string][]string{}})
	if h := actionProjectionFor(s).actionHandoff(v, actor, now); h.HolderMatch || h.Authority != "unknown" {
		t.Fatal(h)
	}
}

func TestProportionalNextActionReview(t *testing.T) {
	s := actionFixture(t)
	r := decisionRequest()
	r.Kind = ActionDelegatedReview
	r.Recipient = ObligationActor{Unassigned: true}
	r.Review = &ActionReviewRequest{Purpose: DelegationPurposeReview}
	v := ActionRequestView{Request: r, State: ActionStateOpen, Satisfaction: SatisfactionPending}
	o := actionObligation("proj.test", v)
	o.Handoff = actionProjectionFor(s).actionHandoff(v, "human:maintainer", time.Now())
	p := proportionalStep(o, "")
	if p.Class != "agent-review" || p.Limit == "" || p.Handoff.HolderMatch {
		t.Fatal(p)
	}
}
