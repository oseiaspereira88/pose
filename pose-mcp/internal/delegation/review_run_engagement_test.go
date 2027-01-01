package delegation

import "testing"

// Batch round 24, Nudge-R2-History: the nudge is read from the session's
// record: a session resumed for a usage limit is still owed it, and one
// nudged earlier in its chain is not nudged again.
func TestASessionIsNudgedOnce(t *testing.T) {
	runs := []ReviewRun{
		{RunID: "a"},
		{RunID: "b", Resumes: "a"},               // resumed for a usage limit
		{RunID: "c", Resumes: "b", Nudged: true}, // the nudge
		{RunID: "d", Resumes: "c"},               // a later resume of the same session
	}
	if ReviewSessionNudged(runs, runs[1]) {
		t.Fatal("a session resumed only for a usage limit counted as nudged")
	}
	if !ReviewSessionNudged(runs, runs[3]) {
		t.Fatal("a session nudged earlier in its chain was owed another nudge")
	}
}
