package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	doc["accepted_risk_severities"] = []string{"low", "medium"}
	raw, _ = json.MarshalIndent(doc, "", "  ")
	os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), raw, 0o644)
	if _, out := runPose(t, root, "check"); strings.Contains(out, "accepted_risk_severities does not accept") {
		t.Fatalf("R1: an agreeing policy was reported: %s", out)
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
	}
}
