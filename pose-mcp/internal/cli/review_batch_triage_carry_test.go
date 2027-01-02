package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, Triage10Carry: a batch that decided F1 and was abandoned
// with F2 undecided carries both into the next batch, F1 with its decision,
// and the record the next decision rewrites keeps F1's.
func TestAPartialTriageSurvivesAnAbandonedBatch(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "",
		`{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`,
		`{"id":"F2","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":2,"summary":"document the helper","action":"add a doc comment","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("fixture: beta was not approved with its follow-ups pending: %s", out)
	}
	const reason = "waits because the rename is cosmetic and the name is documented"
	if code, _, out := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "wait", "--reason", reason); code != 0 {
		t.Fatalf("triage F1: %s", out)
	}
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil {
		t.Fatalf("prepare again: %s", out)
	}
	if beta.State != batchApproved || len(beta.Triage) != 2 {
		// The carry is the behavior under test: losing it fails, it is not a
		// precondition to skip on (batch round 29, Skip11).
		t.Fatalf("Triage10Carry: the abandoned batch's triage did not reach the next prepare (state %s, %d follow-ups)", beta.State, len(beta.Triage))
	}
	byID := map[string]batchFollowUp{}
	for _, f := range beta.Triage {
		byID[f.ID] = f
	}
	if byID["F1"].Disposition != triageWait || byID["F1"].Reason != reason || byID["F2"].Disposition != "" {
		t.Fatalf("Triage10Carry: the carried inventory lost F1's decision: %+v", beta.Triage)
	}
	if code, _, out := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F2", "wait", "--reason", "waits because the helper is internal and its name says what it does"); code != 0 {
		t.Fatalf("triage F2: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(doc.Batch.Worktree, filepath.FromSlash(triageRecordRel(doc.Batch.Worktree, "beta", beta.Run))))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		FollowUps []batchFollowUp `json:"follow_ups"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, f := range record.FollowUps {
		if f.ID == "F1" && f.Disposition == triageWait && f.Reason == reason && f.DecidedAt != "" {
			kept = true
		}
	}
	if !kept || len(record.FollowUps) != 2 {
		t.Fatalf("Triage10Carry: the rewritten record dropped F1's decision: %s", strings.TrimSpace(string(raw)))
	}
}

// Batch round 28, Triage10ReadLimit: a record the reader would refuse is
// never published.
func TestATriageRecordOverTheReadBoundIsNotWritten(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	s := &reviewBatchScope{Slug: "beta", Run: "rrn-0123456789abcdef", Triage: []batchFollowUp{{ID: "F1", Text: "x", Disposition: triageWait, Reason: strings.Repeat("r", triageRecordMaxBytes)}}}
	if _, err := writeTriageRecord(wt, &reviewBatch{ID: "b"}, s); err == nil || !strings.Contains(err.Error(), "would exceed") {
		t.Fatalf("Triage10ReadLimit: an oversized record was written: %v", err)
	}
	s.Triage[0].Reason = "waits"
	rel, err := writeTriageRecord(wt, &reviewBatch{ID: "b"}, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readTriageRecord(wt, rel); err != nil {
		t.Fatalf("a written record cannot be read back: %v", err)
	}
}

// Batch round 28, F09 and F10: a follow-up decided twice is refused, and
// the triage file is admitted only within the record bound.
func TestATriageFileIsBoundedAndDecidesEachFollowUpOnce(t *testing.T) {
	t.Parallel()
	if err := uniqueTriageDecisions([]triageDecision{{"a", "F1", triageFix, "x"}, {"a", "F1", triageWait, "y"}}); err == nil {
		t.Fatal("F09: a follow-up decided twice was admitted")
	}
	if err := uniqueTriageDecisions([]triageDecision{{"a", "F1", triageFix, "x"}, {"b", "F1", triageWait, "y"}}); err != nil {
		t.Fatalf("two scopes' F1 are different follow-ups: %v", err)
	}
	path := filepath.Join(t.TempDir(), "triage.tsv")
	os.WriteFile(path, []byte("a\tF1\tfix\t"+strings.Repeat("r", triageRecordMaxBytes)+"\n"), 0o644)
	if _, err := readTriageFile(path); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("F10: an oversized triage file was read: %v", err)
	}
}

// Batch round 30, Result12: a triage refused because its record would
// exceed the reader's bound reports the durable state, with the follow-up
// still undecided, not the refused decision.
func TestARefusedTriageReportsTheDurableState(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "",
		`{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("fixture: beta was not approved with its follow-up pending: %s", out)
	}
	reason := "waits because " + strings.Repeat("&", triageRecordMaxBytes/5)
	code, out, errOut := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "wait", "--reason", reason, "--json")
	if code == 0 {
		t.Fatalf("an oversized record was accepted: %s", errOut)
	}
	var doc batchDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("no JSON result: %v\n%s\n%s", err, out, errOut)
	}
	for _, f := range doc.Batch.scope("beta").Triage {
		if f.ID == "F1" && (f.Disposition != "" || f.Reason != "") {
			t.Fatalf("Result12: the refused decision is reported as current: %+v", f)
		}
	}
}

// Batch round 30, Carry12: a fix decided in an abandoned batch keeps its
// reason and time when the next batch carries the approval and rewrites the
// record for another decision.
func TestACarriedFixKeepsItsReasonAndTime(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "",
		`{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`,
		`{"id":"F2","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":2,"summary":"document the helper","action":"add a doc comment","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("fixture: beta was not approved with its follow-ups pending: %s", out)
	}
	const reason = "fixed now because the rename is one line inside the scope"
	if code, _, out := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "fix", "--reason", reason); code != 0 {
		t.Fatalf("triage F1: %s", out)
	}
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || len(beta.Triage) != 2 {
		t.Fatalf("Carry12: the approval with a fix and an undecided follow-up was not carried: %s", out)
	}
	if code, _, out := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F2", "wait", "--reason", "waits because the helper is internal and its name says what it does"); code != 0 {
		t.Fatalf("triage F2: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(doc.Batch.Worktree, filepath.FromSlash(triageRecordRel(doc.Batch.Worktree, "beta", beta.Run))))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		FollowUps []batchFollowUp `json:"follow_ups"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	for _, f := range record.FollowUps {
		if f.ID == "F1" {
			if f.Disposition != triageFix || f.Reason != reason || f.DecidedAt == "" {
				t.Fatalf("Carry12: the rewritten record lost F1's fix: %+v", f)
			}
			return
		}
	}
	t.Fatalf("Carry12: F1 is missing from the rewritten record: %s", raw)
}
