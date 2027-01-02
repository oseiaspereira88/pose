package delegation

import "testing"

// Batch round 31, N82: a round that continued a nudged run's session
// carries that nudge: the search follows a verified continued thread, and a
// cold round, or a thread whose session differs, starts afresh.
func TestTheNudgeFollowsAContinuedThread(t *testing.T) {
	nudged := ReviewRun{RunID: "r1", Nudged: true, SessionDigest: "sha256:s1"}
	continued := ReviewRun{RunID: "r2", SessionDigest: "sha256:s1", Thread: &ReviewThread{Round: 2, Mode: ReviewThreadContinued, From: "r1"}}
	if !ReviewSessionNudged([]ReviewRun{nudged, continued}, continued) {
		t.Fatal("N82: a round that continued a nudged session reads as never nudged")
	}
	cold := ReviewRun{RunID: "r3", SessionDigest: "sha256:s2", Thread: &ReviewThread{Round: 2, Mode: "new", From: "r1"}}
	if ReviewSessionNudged([]ReviewRun{nudged, cold}, cold) {
		t.Fatal("N82: a cold round inherited the nudge of another session")
	}
	forged := ReviewRun{RunID: "r4", SessionDigest: "sha256:s9", Thread: &ReviewThread{Round: 2, Mode: ReviewThreadContinued, From: "r1"}}
	if ReviewSessionNudged([]ReviewRun{nudged, forged}, forged) {
		t.Fatal("N82: a thread whose session differs was followed")
	}
}
