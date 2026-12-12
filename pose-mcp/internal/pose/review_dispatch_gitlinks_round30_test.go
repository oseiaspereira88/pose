package pose

import (
	"strings"
	"testing"
)

// Batch round 30, G18F7: a path with a control character is not put inside
// the remedy's command, which would not be valid shell.
func TestAControlCharacterPathStaysOutOfTheCommand(t *testing.T) {
	remedy := gitlinkLocalObjectRemedy("mods/a\x1bb")
	if strings.Contains(remedy, "git -C") || !strings.Contains(remedy, `\x1b`) || !strings.Contains(remedy, "`git fetch`") {
		t.Fatalf("G18F7: %s", remedy)
	}
}
