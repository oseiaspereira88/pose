package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// R1: pose check refuses a convergence rule whose follow-ups the accepted
// risk severities would keep from closing.
func TestCheckRefusesAContradictoryConvergenceRule(t *testing.T) {
	root, _ := installedInstance(t)
	doc := readInstanceReviewPolicy(t, root)
	doc["convergence"] = map[string]any{"blocks": "high-or-contract"}
	doc["accepted_risk_severities"] = []string{"low"}
	raw, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out := runPose(t, root, "check"); !strings.Contains(out, "accepted_risk_severities does not accept medium") {
		t.Fatalf("R1: the contradiction was not reported: %s", out)
	}
	// Batch round 33, N5: pose settings refuses it too.
	if code, out := runPose(t, root, "settings"); code == 0 || !strings.Contains(out, "accepted_risk_severities does not accept medium") {
		t.Fatalf("N5: pose settings accepted the contradiction: %d %s", code, out)
	}
	doc["accepted_risk_severities"] = []string{"low", "medium"}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644)
	if _, out := runPose(t, root, "check"); strings.Contains(out, "accepted_risk_severities does not accept") {
		t.Fatalf("R1: an agreeing policy was reported: %s", out)
	}
	if code, out := runPose(t, root, "settings"); code != 0 {
		t.Fatalf("pose settings refused an agreeing policy: %d %s", code, out)
	}
	// Batch round 32, Flow6: a convergence rule of the wrong type does not
	// decode, and check says so instead of passing silently.
	doc["convergence"] = map[string]any{"blocks": 3}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644)
	if _, out := runPose(t, root, "check"); !strings.Contains(out, "review policy:") {
		t.Fatalf("Flow6: an undecodable convergence rule was not reported: %s", out)
	}
}

// Spec pose-review-convergence-rule-in-the-flow R3: a conclusion that asked
// for changes with no blocker is named in the status; one with a blocker,
// one the triage sent back from an approval, and one whose follow-ups could
// not be read are not.
func TestAChangesRequestedWithoutBlockerIsNamed(t *testing.T) {
	b := &reviewBatch{Scopes: []reviewBatchScope{
		{Slug: "odd", State: batchChangesRequested, Run: "rrn-1"},
		{Slug: "blocked", State: batchChangesRequested, Run: "rrn-2", Blockers: []string{"N1 high — x"}},
		{Slug: "sentback", State: batchChangesRequested, Run: "rrn-3", Approved: true},
		{Slug: "unread", State: batchChangesRequested, Run: "rrn-4", FollowUpsUnknown: true},
	}}
	if got := batchVerdictsWithoutBlocker(b); len(got) != 1 || got[0] != "odd" {
		t.Fatalf("R3: %v", got)
	}
	var out, errOut bytes.Buffer
	reportBatch(&out, &errOut, "status", b, nil, false)
	if !strings.Contains(out.String(), "review_batch.verdict_without_blocker.odd") {
		t.Fatalf("R3: the status does not name it: %s", out.String())
	}
	out.Reset()
	reportBatch(&out, &errOut, "status", b, nil, true)
	if !strings.Contains(out.String(), `"verdicts_without_blocker"`) {
		t.Fatalf("R3: the JSON status does not name it: %s", out.String())
	}
	// Batch round 32, Flow1: with every group done and nothing to triage,
	// the next action names the inconsistent verdict as one to recheck
	// against the rule, not as unspecified changes to fix.
	b.State = "open"
	b.Scopes = b.Scopes[:3] // no unreadable member, whose recovery comes first
	next := batchNextAction(b)
	// With no convergence rule adopted (the fixture has no worktree) the
	// verdict is named and its findings are to be read; the adopted wording
	// is covered by TestTheNextActionRechecksBlockersByTheAdoptedRule (batch
	// round 33, convergence N2).
	if !strings.Contains(next, "odd (no blocker named: read its findings") || strings.Contains(next, "the requested changes") || strings.Contains(next, "convergence rule") {
		t.Fatalf("Flow1: the next action: %s", next)
	}
	// An approved member with a follow-up to decide is told to recheck the
	// dispositions, not only to judge merit; with no rule adopted, none is
	// cited (batch round 34, convergence NTriage).
	b.Scopes = append(b.Scopes, reviewBatchScope{Slug: "ok", State: batchApproved, Run: "rrn-5", Approved: true, Triage: []batchFollowUp{{ID: "F1", Severity: "low", Text: "x"}}})
	if next := batchNextAction(b); !strings.Contains(next, "recheck the reviewer's dispositions against their severity and impact") || strings.Contains(next, "convergence rule") {
		t.Fatalf("Flow1: the triage advice: %s", next)
	}
}

// R4: the four manuals state the rule, each copy as its source does.
func TestTheManualsStateTheConvergenceRule(t *testing.T) {
	paragraph := func(path, heading string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		i := strings.Index(text, heading)
		if i < 0 {
			t.Fatalf("R4: %s lacks %s", path, heading)
		}
		end := strings.Index(text[i:], "\n")
		return text[i : i+end]
	}
	for _, pair := range [][3]string{
		{"../../../POSE.md", "../scaffold/dist/POSE.md", "**Convergence rule.**"},
		{"../../../locales/pt-BR/POSE.md", "../scaffold/dist/locales/pt-BR/POSE.md", "**Regra de convergência.**"},
	} {
		root, scaffold := paragraph(pair[0], pair[2]), paragraph(pair[1], pair[2])
		if root != scaffold {
			t.Fatalf("R4: %s and %s state the rule differently", pair[0], pair[1])
		}
		for _, term := range []string{"convergence.blocks", "accepted_risk_severities", "`wait`", "pose review batch status"} {
			if !strings.Contains(root, term) {
				t.Fatalf("R4: %s does not name %s", pair[0], term)
			}
		}
	}
	// The review workflow, in every copy, says the rule decides what blocks.
	for _, path := range []string{"../../../.pose/workflows/review.md", "../../../locales/pt-BR/.pose/workflows/review.md", "../scaffold/dist/.pose/workflows/review.md", "../scaffold/dist/locales/pt-BR/.pose/workflows/review.md"} {
		raw, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(raw), "(`convergence.blocks`;") {
			t.Fatalf("R4: %s does not state the convergence rule: %v", path, err)
		}
		// Batch round 33, N3: as an opt-in, with the concrete scenario a
		// medium needs to block, as the skills and the brief say.
		text := string(raw)
		if !(strings.Contains(text, "when the project declares it") || strings.Contains(text, "quando o projeto a declara")) || !(strings.Contains(text, "with a concrete scenario") || strings.Contains(text, "com cenário concreto")) {
			t.Fatalf("N3: %s states the rule without its opt-in or its concrete scenario", path)
		}
	}
}

// Batch round 32, Flow2, Flow3 and Flow5: the review skills state the rule
// in every copy, and what the manuals say pose check requires is what the
// engine checks, rule by rule, in both languages.
func TestTheSkillsAndManualsFollowTheCheckedRule(t *testing.T) {
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for _, pair := range [][2]string{
		{"../../../.agents/skills/pose-review/SKILL.md", "../scaffold/dist/.agents/skills/pose-review/SKILL.md"},
		{"../../../locales/pt-BR/.agents/skills/pose-review/SKILL.md", "../scaffold/dist/locales/pt-BR/.agents/skills/pose-review/SKILL.md"},
	} {
		a, b := read(pair[0]), read(pair[1])
		if a != b {
			t.Errorf("Flow2: %s and %s differ", pair[0], pair[1])
		}
		if !strings.Contains(a, "(`convergence.blocks`;") {
			t.Errorf("Flow2: %s does not state the convergence rule", pair[0])
		}
	}
	// The requirements the manuals state, checked against the engine.
	needs := map[string][]string{"high-or-contract": {"low", "medium"}, "high": {"low", "medium"}, "any": {"low"}}
	for rule, need := range needs {
		p := posemodel.ReviewPolicy{Convergence: &posemodel.ReviewConvergence{Blocks: rule}, AcceptedRiskSeverities: need}
		if msg := posemodel.ReviewConvergenceContradiction(p); msg != "" {
			t.Errorf("Flow3: %s with %v is refused: %s", rule, need, msg)
		}
		p.AcceptedRiskSeverities = need[1:]
		msg := posemodel.ReviewConvergenceContradiction(p)
		if msg == "" {
			t.Errorf("Flow3: %s without %s passes", rule, need[0])
		}
		if !slices.Contains(p.AcceptedRiskSeverities, "low") && strings.Contains(msg, "set convergence.blocks to any") {
			t.Errorf("Flow3: %s recommends any, which still needs low: %s", rule, msg)
		}
	}
	for path, want := range map[string][]string{
		"../../../POSE.md":                       {"unless `accepted_risk_severities` holds `low` and `medium`, and `any` unless it holds `low`", "opts into the rule by declaring `convergence`", "concrete scenario"},
		"../../../locales/pt-BR/POSE.md":         {"se `accepted_risk_severities` não tiver `low` e `medium`, e `any` se não tiver `low`", "adota a regra declarando `convergence`", "cenário concreto"},
		"../scaffold/dist/POSE.md":               {"and `any` unless it holds `low`", "opts into the rule"},
		"../scaffold/dist/locales/pt-BR/POSE.md": {"e `any` se não tiver `low`", "adota a regra"},
	} {
		text := read(path)
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("Flow3/Flow5: %s does not say %q", path, w)
			}
		}
	}
}
