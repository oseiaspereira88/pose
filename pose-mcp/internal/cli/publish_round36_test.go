package cli

import (
	"runtime"
	"strings"
	"testing"
)

// Batch round 36, operator Tail9: a step whose kept tail starts just after
// a URL's scheme shows no credentials.
func TestATailCutAfterASchemeShowsNoCredentials(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	pad := strings.Repeat("x", publishTailBytes-len("user:secret@host/repo")-1)
	_, out := publishRunner(t.TempDir(), nil, "sh", "-c", `printf 'https://user:secret@host/repo %s\n' "$0"`, pad)
	if text := publishFailureText("build", 1, out); strings.Contains(text, "secret") {
		t.Fatalf("Tail9: a cut URL kept its credentials: %q", text[:200])
	}
}
