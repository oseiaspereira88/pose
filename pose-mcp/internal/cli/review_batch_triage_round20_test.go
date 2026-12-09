package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 20, BT203: a committed triage record settles a follow-up only
// when it is this scope's and run's, with a decision of the triage's own
// vocabulary and a reason.
func TestOnlyAValidCommittedTriageIsAdopted(t *testing.T) {
	wt := t.TempDir()
	write := func(doc map[string]any) {
		raw, _ := json.Marshal(doc)
		path := filepath.Join(wt, filepath.FromSlash(triageRecordRel(wt, "s", "rrn-1")))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fresh := func() *reviewBatchScope {
		return &reviewBatchScope{Slug: "s", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1"}}}
	}
	for name, doc := range map[string]map[string]any{
		"another run":     {"scope": "spec:s", "run": "rrn-2", "follow_ups": []batchFollowUp{{ID: "F1", Disposition: triageWait, Reason: "r"}}},
		"another scope":   {"scope": "spec:t", "run": "rrn-1", "follow_ups": []batchFollowUp{{ID: "F1", Disposition: triageWait, Reason: "r"}}},
		"unknown verdict": {"scope": "spec:s", "run": "rrn-1", "follow_ups": []batchFollowUp{{ID: "F1", Disposition: "maybe", Reason: "r"}}},
		"no reason":       {"scope": "spec:s", "run": "rrn-1", "follow_ups": []batchFollowUp{{ID: "F1", Disposition: triageWait}}},
	} {
		write(doc)
		s := fresh()
		adoptCommittedTriage(wt, s)
		if s.Triage[0].Disposition != "" {
			t.Fatalf("BT203 (%s): an invalid record settled a follow-up", name)
		}
	}
	write(map[string]any{"scope": "spec:s", "run": "rrn-1", "follow_ups": []batchFollowUp{{ID: "F1", Disposition: triageWait, Reason: "r"}}})
	s := fresh()
	adoptCommittedTriage(wt, s)
	if s.Triage[0].Disposition != triageWait {
		t.Fatal("a valid record was not adopted")
	}
}

// Batch round 20, BT204: follow-ups that cannot be read are said in the
// conclusion's document, never shown as none.
func TestUnreadFollowUpsAreSaid(t *testing.T) {
	if _, err := reviewRunFollowUpsChecked(posemodel.Store{Root: t.TempDir()}, "rbn-missing", "rrn-missing"); err == nil {
		t.Fatal("BT204: the follow-ups of an unreadable run read as none")
	}
	var out, errOut bytes.Buffer
	printReviewConclusion(&out, &errOut, true, posemodel.ReviewConclusion{State: posemodel.ReviewConclusionRecorded}, true, nil, "the runs could not be read")
	if !strings.Contains(out.String(), `"follow_ups_unread"`) {
		t.Fatalf("BT204: the document hides that the follow-ups were not read: %s", out.String())
	}
}
