package pose

import (
	"strings"
	"testing"
)

// Batch round 26, R4Reason: a reason that fits the budget is listed whole
// whatever the head's length, and one that does not fit is not listed as
// judged.
func TestAJudgedReasonIsListedWholeOrNotAtAll(t *testing.T) {
	reason := "waits because " + strings.Repeat("the decisive tail ", 54) + "END"
	body := "## 7. Final Report\n\n### Follow-ups\n- [open] " + strings.Repeat("description ", 40) + "— " + reason + "\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || !strings.HasSuffix(got[0].Text, reason) || len(got[0].Text) > judgedFollowUpMaxText {
		t.Fatalf("R4Reason: the reason was not listed whole: %+v", got)
	}
	long := "waits because " + strings.Repeat("x ", judgedFollowUpMaxText)
	if got := ParseJudgedFollowUps("## 7. Final Report\n\n### Follow-ups\n- [open] head: " + long + "\n"); len(got) != 0 {
		t.Fatalf("R4Reason: a reason cut short was listed as judged: %d bytes", len(got[0].Text))
	}
}
