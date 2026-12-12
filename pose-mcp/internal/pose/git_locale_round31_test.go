package pose

import (
	"strings"
	"testing"
)

// Batch round 31, Locale: every engine Git call runs in the C locale,
// whatever the caller's, so the messages the engine reads are untranslated.
func TestEngineGitCallsSpeakTheCLocale(t *testing.T) {
	t.Setenv("LC_ALL", "pt_BR.UTF-8")
	t.Setenv("LANGUAGE", "pt_BR")
	for _, cmd := range [][]string{RawGit("status").Env, RawHistoryGit(t.TempDir(), "rev-parse", "HEAD").Env} {
		last := map[string]string{}
		for _, kv := range cmd {
			k, v, _ := strings.Cut(kv, "=")
			last[k] = v
		}
		if last["LC_ALL"] != "C" || last["LANGUAGE"] != "C" {
			t.Fatalf("Locale: LC_ALL=%q LANGUAGE=%q", last["LC_ALL"], last["LANGUAGE"])
		}
	}
	// The message itself: an unknown revision in a fresh repository.
	root := t.TempDir()
	if err := RawGit("-C", root, "init", "-q").Run(); err != nil {
		t.Skip("git init failed")
	}
	out, _ := RawGit("-C", root, "rev-parse", "--verify", "no-such-revision").CombinedOutput()
	if !strings.Contains(string(out), "Needed a single revision") {
		t.Fatalf("Locale: the message is not Git's C text: %s", out)
	}
}
