package cli

import "testing"

// Batch round 38, operator Remote11: an empty remote name is no remote.
func TestAnEmptyRemoteIsNoRemote(t *testing.T) {
	root := newGitRepo(t)
	if err := requireConfiguredRemote(root, ""); err == nil {
		t.Fatal("Remote11: an empty remote name was accepted")
	}
}
