package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// An amendment must explicitly change the frozen corpus. This test validates
// protocol inputs only. It never substitutes for an operator or a reviewer.
func TestIntegratedPilotRegistration(t *testing.T) {
	t.Parallel()
	root, err := repoRootForTest()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "tests/pilot/integrated-agency-and-runtime-corpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != "536d93742d7fcb388bbc35e4e011cc242b76b76706b7f850b8b49e0cf648d07b" {
		t.Fatal("pilot protocol changed", got)
	}
	type build struct{ Commit, SHA256, Matrix string }
	var c struct {
		Schema                 int
		Baseline, Candidate    build
		Journeys               []struct{ ID, Task, Subject, Positive, Negative, Recovery string }
		Inputs, Fixture        map[string]string
		Tracks, Locales, Modes []string
		Limits                 struct{ Repetitions int }
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.Schema != 1 || len(c.Journeys) != 8 || len(c.Inputs) < 8 || len(c.Fixture) != 6 || c.Baseline.Commit == c.Candidate.Commit {
		t.Fatal("incomplete input set")
	}
	for _, b := range []build{c.Baseline, c.Candidate} {
		for value, size := range map[string]int{b.Commit: 20, b.SHA256: 32, b.Matrix: 32} {
			if decoded, err := hex.DecodeString(value); err != nil || len(decoded) != size {
				t.Fatalf("invalid build input %q", value)
			}
		}
	}
	for i, j := range c.Journeys {
		if j.ID != fmt.Sprintf("J%d", i+1) || j.Task == "" || j.Subject == "" || j.Positive == "" || j.Negative == "" || j.Recovery == "" {
			t.Fatalf("incomplete journey %d", i+1)
		}
	}
	if len(c.Tracks)*len(c.Journeys) != 16 || len(c.Locales)*len(c.Modes)*c.Limits.Repetitions != 36 {
		t.Fatal("changed sample denominator")
	}
}
