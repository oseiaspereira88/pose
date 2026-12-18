package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

func TestStorageRetentionCLI(t *testing.T) {
	root := t.TempDir()
	runStateGit(t, root, "init", "-q")
	usage := t.TempDir()
	t.Setenv("POSE_USAGE_DIR", usage)
	t.Setenv("POSE_USAGE_DISABLED", "")
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	t.Setenv("HARNE8_PROJECTS_DIR", "")
	writeSpecsFixture(t, root, ".pose/specs/old.md", "---\nslug: old\nstatus: done\ncompleted_at: 2010-01-01\n---\n## 7. Final Report\n### Follow-ups\n- [open] sensitive-note\n")
	writeSpecsFixture(t, root, ".pose/policy/storage-retention.json", `{"schema_version":1,"holds":["spec:old"]}`)
	writeSpecsFixture(t, root, ".pose/review-private/private-name", "private-value")
	inDir(t, root, func() {
		for _, input := range []string{"--profile unknown", "--scope", "--apply", "--profile audit --profile essential", "--json --json"} {
			var out, diag bytes.Buffer
			if code := Main(strings.Fields("storage retention "+input), &out, &diag); code != 2 || out.Len() != 0 {
				t.Errorf("%s: %d %s", input, code, out.String())
			}
		}
		for _, input := range []string{"--scope spec:old --profile essential --json", "--scope spec:old"} {
			var out, diag bytes.Buffer
			code := Main(strings.Fields("storage retention "+input), &out, &diag)
			if code != 1 {
				t.Errorf("without a Git commit: %d", code)
			}
			for _, secret := range []string{"sensitive-note", "private-name", "private-value", root} {
				if strings.Contains(out.String()+diag.String(), secret) {
					t.Errorf("unexpected private data")
				}
			}
			for _, required := range []string{"explicit-hold", "open-followup", "eligible_files"} {
				if !strings.Contains(out.String(), required) {
					t.Fatalf("missing %s: %s %s", required, out.String(), diag.String())
				}
			}
			if strings.HasSuffix(input, "--json") {
				var r pose.RetentionReport
				if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Complete || !r.Simulation || r.Eligible != 0 || r.Source != "existing-contracts+shared-protections" || len(r.Profiles) != 1 || r.Profiles[0].Evidence.Reached != 1 {
					t.Fatalf("%v %s", err, out.String())
				}
			}
		}
	})
	files, err := os.ReadDir(usage)
	if err != nil || len(files) != 0 {
		t.Fatal("telemetry written", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".pose"))
	if err != nil || len(entries) != 3 {
		t.Fatal("storage changed", err)
	}
}
