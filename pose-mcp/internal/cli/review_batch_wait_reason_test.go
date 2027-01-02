package cli

import (
	"strings"
	"testing"
)

// Batch round 26: a wait reason is a judgement of the follow-up itself. One
// reason shared by two follow-ups, or one that only restates why it does not
// block, is refused; a reason of its own is recorded.
func TestAWaitReasonJudgesItsFollowUp(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f2 := `{"id":"F2","severity":"low","disposition":"follow-up","summary":"bound the read","action":"bound it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1, f2)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if code, _, out := runBatch(t, root, "run", "--agent", "approver"); code != 0 {
		t.Fatalf("run: %s", out)
	}
	if code, doc, _ := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "low: it neither breaks a requirement nor a contract (convergence rule)"); code == 0 || !strings.Contains(doc.Error, "restates why it does not block") {
		t.Fatalf("a classification-only reason was recorded: %d %s", code, doc.Error)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "a rename across packages is its own change"); code != 0 {
		t.Fatalf("a reason of its own was refused: %s", out)
	}
	if code, doc, _ := runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "A rename across  packages is its own change"); code == 0 || !strings.Contains(doc.Error, "the one given to beta F1") {
		t.Fatalf("a reason shared with another follow-up was recorded: %d %s", code, doc.Error)
	}
	// Batch round 28, Triage10Reason: a reason that names a concrete
	// dependency is recorded even when it also says it does not block.
	if code, _, out := runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "not a blocker; it depends on pose-instance-layout-switch, which moves the reader first"); code != 0 {
		t.Fatalf("Triage10Reason: a reason naming its dependency was refused: %s", out)
	}
}

// Batch round 30, Wait12: a policy name is no dependency, and a scheduled
// external event is a cause a wait can rest on.
func TestAWaitReasonNamesARealCause(t *testing.T) {
	t.Parallel()
	for reason, concrete := range map[string]bool{
		"not a blocker under pose-policy":                                 false,
		"not a blocker, the vendor ships the patch Friday":                true,
		"not a blocker; it depends on pose-instance-layout-switch":        true,
		"not a blocker; the upstream fix is planned for the next release": true,
		"low: it neither breaks a requirement nor a contract":             false,
		// Batch round 34, Wait16: doubled spacing hides nothing.
		"NOT \t a    blocker":          false,
		"convergence    rule":          false,
		"not  a blocker":               false,
		"it  is\ta low; nothing  else": false,
	} {
		refused := waitRestatesOnly(reason)
		if refused == concrete {
			t.Errorf("Wait12: %q refused=%v, want %v", reason, refused, !concrete)
		}
	}
}
