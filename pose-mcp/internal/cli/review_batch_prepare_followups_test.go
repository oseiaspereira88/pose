package cli

import (
	"strings"
	"testing"
)

// Batch round 26, N804: a seal without the implementing execution refuses
// the preparation before any review.
func TestABatchSealedOutsideTheImplementingSessionIsRefused(t *testing.T) {
	root := batchInstance(t, "")
	t.Setenv("CODEX_THREAD_ID", "")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code == 0 || !strings.Contains(doc.Error, "the seals would name no implementation execution") {
		t.Fatalf("R5: a seal without the implementing execution was prepared: %d %s", code, out)
	}
	// Spec pose-engine-diagnoses-operating-pitfalls R1: nothing was
	// validated or opened first.
	if strings.Contains(out, "validate") || doc.Batch.ID != "" {
		t.Fatalf("the preparation started before the refusal: %s", out)
	}
	if b, err := loadOpenBatch(root); err != nil || b != nil {
		t.Fatalf("a batch was opened: %v %v", b, err)
	}
}

// Batch round 26, N805: an option of another verb is refused, not ignored.
func TestABatchVerbRefusesAnotherVerbsOption(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{
		{"review", "batch", "prepare", "--trailer", "x", "--lead", "a/b", "--abandon"},
		{"review", "batch", "finish", "--supersede-interrupted"},
		{"review", "batch", "status", "--now"},
	} {
		if code, _, errOut := runPoseSplit(t, root, args...); code == 0 || !strings.Contains(errOut, "is not an option of") {
			t.Fatalf("%v was accepted: %d %s", args, code, errOut)
		}
	}
}

// Batch round 26, N803: a groups proposal that cannot be read says why every
// scope is reviewed alone.
func TestAnUnreadableGroupsProposalIsExplained(t *testing.T) {
	t.Parallel()
	if g, note := proposedBatchGroups(2, "", "boom"); g != nil || !strings.Contains(note, "exited 2 (boom)") {
		t.Fatalf("a failed groups command was not explained: %v %q", g, note)
	}
	if g, note := proposedBatchGroups(0, "{", ""); g != nil || !strings.Contains(note, "no readable proposal") {
		t.Fatalf("an undecodable proposal was not explained: %v %q", g, note)
	}
	if g, note := proposedBatchGroups(0, `{"groups":[{"name":"g","members":["a"]}]}`, ""); len(g) != 1 || note != "" {
		t.Fatalf("a proposal was not read: %v %q", g, note)
	}
	// Batch round 31, Fit44: with --json the problems of an exit 1 are on
	// stdout, beside the proposal the command still made.
	withProblems := `{"groups":[{"name":"g","members":["a","b"]}],"problems":["the group member cap: bad; the default 4 is used"]}`
	if g, note := proposedBatchGroups(1, withProblems, ""); len(g) != 1 || !strings.Contains(note, "the default 4 is used") || strings.Contains(note, "()") {
		t.Fatalf("Fit44: the proposal or its problems were lost: %v %q", g, note)
	}
	// Batch round 32, Fit53: a fatal failure's reason is the document's
	// error, and an exit with no reason at all says so.
	if g, note := proposedBatchGroups(1, `{"schema":"pose.review.groups/v1","groups":[],"error":"the project identity cannot be resolved"}`, ""); g != nil || !strings.Contains(note, "(the project identity cannot be resolved)") {
		t.Fatalf("Fit53: the fatal reason was lost: %v %q", g, note)
	}
	if _, note := proposedBatchGroups(1, "", ""); strings.Contains(note, "()") {
		t.Fatalf("Fit53: an exit without a reason printed empty parentheses: %q", note)
	}
}
