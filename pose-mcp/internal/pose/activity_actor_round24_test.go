package pose

import (
	"os"
	"testing"
)

// Batch round 24 of pose-activity-events-journal, AJ6Actor: an unrelated
// CODEX_ variable does not name the agent; a Codex session marker does.
func TestAnUnrelatedCodexVariableDoesNotNameTheAgent(t *testing.T) {
	for _, name := range []string{"CLAUDECODE", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "CODEX_SANDBOX", "CODEX_CI"} {
		if v, ok := os.LookupEnv(name); ok {
			t.Cleanup(func() { os.Setenv(name, v) })
			os.Unsetenv(name)
		}
	}
	t.Setenv("CODEX_HOME", "/somewhere")
	if activityCodexSession() {
		t.Fatal("AJ6Actor: CODEX_HOME named a Codex session")
	}
	t.Setenv("CODEX_THREAD_ID", "thread")
	if !activityCodexSession() {
		t.Fatal("a Codex session marker was not read")
	}
}
