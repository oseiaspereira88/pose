package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
