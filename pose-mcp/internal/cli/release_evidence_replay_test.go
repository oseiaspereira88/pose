package cli

import (
	"strings"
	"testing"
)

func TestReleaseEvidenceReplayCLI(t *testing.T) {
	t.Parallel()
	root := cliReleaseRepo(t)
	writeReleaseFixture(t, root, "VERSION", "1.1.0\n")
	if doc := checkDoc(t, root); doc["valid"] == true {
		t.Fatal("stale candidate")
	}
	relGitCLI(t, root, "tag", "v1.0.0")
	if doc := checkDoc(t, root); doc["valid"] != true {
		t.Fatal(doc)
	}
	writeReleaseFixture(t, root, ".pose/releases/v1.0.0/events.jsonl", `{"state":"verified","evidence_digest":"old"}`+"\n")
	if code, out := runPose(t, root, "release", "open-next", "--version", "v1.2.0"); code == 0 || !strings.Contains(out, "not verified") {
		t.Fatal(code, out)
	}
}
