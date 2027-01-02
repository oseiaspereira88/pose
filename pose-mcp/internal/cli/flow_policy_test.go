package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestFlowPolicyQueue(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(root+"/.pose/specs", 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(root+"/.pose/specs/"+name+".md", []byte("---\nslug: "+name+"\nstatus: in-progress\ncreated_at: 2026-01-01\n---\n# Spec\n## 4. Tasks\n- [x] implemented\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, kv := range [][2]string{{"flow.policy", "continuous"}, {"flow.review_wip", "1"}} {
		if code, out := runSettings(t, root, "set", kv[0], kv[1], "--apply"); code != 0 {
			t.Fatal(out)
		}
	}
	for _, args := range [][]string{nil, {"--json"}} {
		if code, out := runSettings(t, root, args...); code != 0 || !strings.Contains(out, "oldest_days") || !strings.Contains(out, "review_wip") || !strings.Contains(out, "two") {
			t.Fatal(out)
		}
	}
	var out bytes.Buffer
	checker := &nativeChecker{root: root, stdout: &out}
	checker.checkSettings()
	if checker.errors != 0 || checker.warnings != 1 || !strings.Contains(out.String(), "flow.review_wip") {
		t.Fatal(out.String())
	}
}
