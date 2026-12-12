package pose

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// Batch round 28, GL16-N7: a tree record whose blob size is unavailable is
// the typed error the walk gives the local-object remedy.
func TestAnUnavailableBlobSizeIsTyped(t *testing.T) {
	record := []byte("100644 blob 0123456789012345678901234567890123456789       -\tlib/a.go")
	if _, _, _, err := reviewGitlinkRecord(record); !errors.Is(err, errGitlinkBlobSizeUnavailable) {
		t.Fatalf("GL16-N7: %v", err)
	}
}

// Batch round 28, GL16-N8: the remedy's command is one shell word whatever
// the path holds.
func TestTheRemedyCommandIsOneShellWord(t *testing.T) {
	path := `mods/it's $(touch x) "q"`
	remedy := gitlinkLocalObjectRemedy(path)
	start := strings.Index(remedy, "git -C ") + len("git -C ")
	end := strings.Index(remedy, " fetch`")
	word := remedy[start:end]
	out, err := exec.Command("sh", "-c", `printf %s `+word).Output()
	if err != nil || string(out) != path {
		t.Fatalf("GL16-N8: the shell reads %q from %s: %v", out, word, err)
	}
	if got := gitlinkShellArg("a\x1bb"); !strings.Contains(got, `\x1b`) {
		t.Fatalf("GL16-N8: a control character was shown raw: %q", got)
	}
}
