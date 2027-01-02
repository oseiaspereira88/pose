package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Spec pose-delegate-resume-overrides-a-stale-reset: a recorded reset belongs
// to the account that hit the limit, so resuming before it stays available
// next to waiting (R2), and a resume before it says so (R1).
func TestAResumeBeforeTheRecordedResetStaysAvailable(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	later := time.Now().Add(48 * time.Hour).Format("Jan 2, 2006 3:04 PM")
	// The first dispatch hits the limit after naming its session; the resume
	// (which passes the session) goes through.
	agent := strings.ReplaceAll(roundsAgent("rounder", "other", false), `echo \"session: rounds-sess-01\";`, `echo \"session: rounds-sess-01\"; [ -n \"$1\" ] || { echo 'usage limit reached; try again at `+later+`.'; exit 75; };`)
	agent = strings.Replace(agent, `"session": {"pattern"`, `"limit": {"exit_codes": [75]}, "session": {"pattern"`, 1)
	if !strings.Contains(agent, "exit 75") {
		t.Fatal("the limited agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--label", "stale", "--reason", "limit", "spec:alpha")
	code, out, errOut := runPoseSplit(t, root, "delegate", "ls", "--json")
	if code != 0 {
		t.Fatalf("ls: %d %s %s", code, out, errOut)
	}
	var doc any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("ls json: %v %s", err, out)
	}
	text := fmt.Sprint(doc)
	if !strings.Contains(text, "action:wait") || !strings.Contains(text, "action:resume available:true") || !strings.Contains(text, "resume now only if it is available again") {
		t.Fatalf("R2: resume is not offered next to waiting: %s", out)
	}
	code, out, errOut = runPoseSplit(t, root, "delegate", "resume", "stale")
	if !strings.Contains(errOut, "resuming before the recorded reset") {
		t.Fatalf("R1: the resume did not say it ran before the reset: %d %s %s", code, out, errOut)
	}
	// Batch round 14, F2: under --json the notice still reaches stderr, and
	// stdout stays one document.
	runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--label", "stale-json", "--reason", "limit", "spec:beta")
	code, out, errOut = runPoseSplit(t, root, "delegate", "resume", "stale-json", "--json")
	if !strings.Contains(errOut, "resuming before the recorded reset") {
		t.Fatalf("F2: the JSON resume did not say it ran before the reset: %d %s %s", code, out, errOut)
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("F2: stdout is not one document: %v %s", err, out)
	}
}
