package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 33, N2 and N4: the next action asks to recheck a named
// blocker before fixing it and to judge every follow-up on its merit; it
// cites the convergence rule only where the project adopted one, and a
// verdict without a blocker is called inconsistent with a rule only then.
func TestTheNextActionRechecksBlockersByTheAdoptedRule(t *testing.T) {
	root, _ := installedInstance(t)
	doc := readInstanceReviewPolicy(t, root)
	delete(doc, "convergence")
	write := func() {
		raw, _ := json.MarshalIndent(doc, "", "  ")
		if err := os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write()
	b := &reviewBatch{State: "open", Worktree: root, Origin: "main",
		Groups: []reviewBatchGroup{{Name: "g", Members: []string{"alpha", "beta"}, Done: true}},
		Scopes: []reviewBatchScope{{Slug: "alpha", State: batchChangesRequested, Run: "r1", Blockers: []string{"N1 medium — something"}}, {Slug: "beta", State: batchChangesRequested, Run: "r2"}}}
	action := batchNextAction(b)
	if !strings.Contains(action, "recheck each named blocker") || !strings.Contains(action, "judge every follow-up on its merit") {
		t.Fatalf("N2: the next action does not ask to recheck the blocker: %s", action)
	}
	if strings.Contains(action, "convergence rule") {
		t.Fatalf("N4: a rule the project never adopted is cited: %s", action)
	}
	doc["convergence"] = map[string]any{"blocks": "high-or-contract"}
	doc["accepted_risk_severities"] = []string{"low", "medium"}
	write()
	action = batchNextAction(b)
	if !strings.Contains(action, "convergence rule") || !strings.Contains(action, "inconsistent with the review policy's convergence rule") {
		t.Fatalf("N2/N4: the adopted rule is not cited: %s", action)
	}
}

// Batch round 34, convergence NTriage and NStatus: while a follow-up waits
// for its decision, the triage advice cites the rule only where it is
// adopted, and there a verdict that named no blocker is said too.
func TestTheTriageAdviceFollowsTheAdoption(t *testing.T) {
	root, _ := installedInstance(t)
	doc := readInstanceReviewPolicy(t, root)
	write := func() {
		raw, _ := json.MarshalIndent(doc, "", "  ")
		if err := os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	delete(doc, "convergence")
	write()
	b := &reviewBatch{State: "open", Worktree: root, Origin: "main",
		Groups: []reviewBatchGroup{{Name: "g", Members: []string{"alpha", "beta"}, Done: true}},
		Scopes: []reviewBatchScope{{Slug: "alpha", State: batchChangesRequested, Run: "r1", Triage: []batchFollowUp{{ID: "L1", Severity: "low", Text: "x"}}}, {Slug: "beta", State: batchApproved, Run: "r2", Approved: true, Triage: []batchFollowUp{{ID: "F1", Severity: "low", Text: "y"}}}}}
	if action := batchNextAction(b); strings.Contains(action, "convergence rule") {
		t.Fatalf("NTriage: a rule the project never adopted is cited: %s", action)
	}
	doc["convergence"] = map[string]any{"blocks": "high-or-contract"}
	doc["accepted_risk_severities"] = []string{"low", "medium"}
	write()
	action := batchNextAction(b)
	if !strings.Contains(action, "against the review policy's convergence rule") || !strings.Contains(action, "the review of alpha asked for changes and named no blocker, against the convergence rule") {
		t.Fatalf("NStatus: the adopted rule's inconsistency is not said while the triage is pending: %s", action)
	}
}

// Batch round 34, convergence NParity and NManual: one table of rule cases,
// confirmation included, is checked against the engine and against what
// each locale's manuals and skills say: the severities each case needs, the
// condition on which a medium blocks, and the merit guidance for the rest.
func TestTheRuleCasesHoldInTheEngineAndInEveryLocale(t *testing.T) {
	type ruleCase struct {
		blocks       string
		confirmation int
		need         []string
	}
	cases := []ruleCase{
		{"high-or-contract", 0, []string{"low", "medium"}},
		{"high", 0, []string{"low", "medium"}},
		{"any", 0, []string{"low"}},
		{"any", 10, []string{"low", "medium"}},
		{"high", 10, []string{"low", "medium"}},
	}
	for _, c := range cases {
		p := posemodel.ReviewPolicy{Convergence: &posemodel.ReviewConvergence{Blocks: c.blocks, ConfirmationAfterRound: c.confirmation}, AcceptedRiskSeverities: c.need}
		if msg := posemodel.ReviewConvergenceContradiction(p); msg != "" {
			t.Errorf("NParity: %+v is refused with what it needs: %s", c, msg)
		}
		for i := range c.need {
			p.AcceptedRiskSeverities = append(append([]string{}, c.need[:i]...), c.need[i+1:]...)
			if posemodel.ReviewConvergenceContradiction(p) == "" {
				t.Errorf("NParity: %+v passes without %s", c, c.need[i])
			}
		}
	}
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(raw)), " ")
	}
	type locale struct {
		manuals, skills []string
		phrases         []string
	}
	for name, l := range map[string]locale{
		"en": {
			manuals: []string{"../../../POSE.md", "../scaffold/dist/POSE.md"},
			skills:  []string{"../../../.agents/skills/pose-review/SKILL.md", "../scaffold/dist/.agents/skills/pose-review/SKILL.md"},
			phrases: []string{
				"refuses `high-or-contract` or `high` unless `accepted_risk_severities` holds `low` and `medium`",
				"and `any` unless it holds `low`",
				"with it set, `pose check` refuses every rule, `any` included, unless `accepted_risk_severities` holds `low` and `medium`",
			},
		},
		"pt-BR": {
			manuals: []string{"../../../locales/pt-BR/POSE.md", "../scaffold/dist/locales/pt-BR/POSE.md"},
			skills:  []string{"../../../locales/pt-BR/.agents/skills/pose-review/SKILL.md", "../scaffold/dist/locales/pt-BR/.agents/skills/pose-review/SKILL.md"},
			phrases: []string{
				"recusa `high-or-contract` ou `high` se `accepted_risk_severities` não tiver `low` e `medium`",
				"e `any` se não tiver `low`",
				"com ele definido, `pose check` recusa toda regra, `any` incluída, se `accepted_risk_severities` não tiver `low` e `medium`",
			},
		},
	} {
		for _, path := range l.manuals {
			text := read(path)
			for _, phrase := range l.phrases {
				if !strings.Contains(text, phrase) {
					t.Errorf("NManual (%s): %s does not say %q", name, path, phrase)
				}
			}
		}
		for _, path := range l.skills {
			text := read(path)
			medium, merit := "a medium one that breaks a stated requirement or a public contract with a concrete scenario", "judged on its merit"
			if name == "pt-BR" {
				medium, merit = "um medium que quebra um requisito declarado ou um contrato público com cenário concreto", "julgado pelo mérito"
			}
			if !strings.Contains(text, medium) || !strings.Contains(text, merit) {
				t.Errorf("NParity (%s): %s loses the medium condition or the merit guidance", name, path)
			}
		}
	}
}
