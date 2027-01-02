package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

func TestResidualTriageCLI(t *testing.T) {
	t.Parallel()
	root := p01Fixture(t)
	writeCloseoutCLIFile(t, root, ".pose/results/f05.json", `{"schema_version":1,"baseline_commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","inventory":{"open":1},"triage":[{"snapshot_number":1,"spec":"late","source_ref":"spec:late","text":"Confirmed regression","raw_disposition":"open"}]}`)
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "snapshot")
	var out, errs bytes.Buffer
	var preview pose.TriagePreview
	if cmdFollowups(root, []string{"--triage", "f05.json", "--json"}, &out, &errs) != 0 || json.Unmarshal(out.Bytes(), &preview) != nil || preview.Open != 2 || preview.Matches["text-candidate"] != 1 || preview.Revision == "" {
		t.Fatal(errs.String(), out.String())
	}
	for _, args := range [][]string{{"--triage", "f05.json", "--all", "--json"}, {"--triage", "f05.json", "--fail-overdue", "--json"}, {"--triage", "../outside.json", "--json"}} {
		if cmdFollowups(root, args, &out, &errs) == 0 {
			t.Fatal(args)
		}
	}
}
