package delegation

import (
	"errors"
	"strings"
	"testing"
)

// R1: an attempt joins its runs, a marker takes precedence over the last
// record, an orphan reservation is listed only when nothing else names it, and
// what could not be read is reported.
func TestGroupAttemptsJoinsRunsMarkersAndReservations(t *testing.T) {
	runs := []ReviewRun{
		{RunID: "r1", AttemptID: "a1", StartedAt: "2027-01-01T00:00:01Z", Status: ReviewRunInterrupted, SessionDigest: "s", Interruption: &ReviewInterruption{Cause: "usage-limit"}},
		{RunID: "r2", AttemptID: "a1", StartedAt: "2027-01-01T00:00:03Z", Status: ReviewRunCompleted, Resumes: "r1"},
		{RunID: "r3", StartedAt: "2027-01-01T00:00:02Z", Status: ReviewRunFailed, Failure: "no"},
	}
	got, lost := GroupAttempts(AttemptSources{
		Runs: runs, Lost: []string{"first"}, ActiveErr: errors.New("markers"),
		Active:  []DelegationActiveRun{{AttemptID: "a2", StartedAt: "2027-01-01T00:00:00Z", Agent: "worker"}, {AttemptID: "r3", StalledAt: "2027-01-01T00:00:09Z"}},
		Session: func(string) (string, error) { return "session-one", nil },
		Events: func(run ReviewRun) ([]DelegationEvent, error) {
			if run.RunID == "r3" {
				return nil, errors.New("unreadable")
			}
			return []DelegationEvent{{Kind: DelegationEventTurn}}, nil
		},
		HookFailure: func(string) string { return "" },
		Live:        func(string) ([]DelegationEvent, error) { return nil, nil },
		Orphans: func() ([]Orphan, []string, error) {
			return []Orphan{{AttemptID: "a1"}, {AttemptID: "a3", ReservedAt: "2027-01-01T00:00:04Z"}}, []string{"last"}, nil
		},
	})
	rows := []string{}
	for _, a := range got {
		rows = append(rows, a.AttemptID+":"+a.State)
	}
	if s := strings.Join(rows, ","); s != "a2:running,a1:completed,r3:stalled,a3:stalled" {
		t.Fatalf("rows: %s", s)
	}
	if got[1].Turns != 2 || len(got[1].Runs) != 2 || got[1].LatestRun != "r2" {
		t.Fatalf("attempt: %+v", got[1])
	}
	if len(lost) != 4 || lost[0] != "first" || lost[3] != "last" {
		t.Fatalf("losses: %v", lost)
	}
	if a, err := ResolveDelegationRef(got, "sessio"); err != nil || a.AttemptID != "a1" {
		t.Fatalf("session prefix: %+v %v", a, err)
	}
}
