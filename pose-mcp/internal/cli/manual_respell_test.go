package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Decision of 2026-12-16 (spec pose-instance-layout-switch R5): in a layout-2
// instance, the manual merge spells the .pose/ paths of the instance's own
// sections in layout 2 and changes nothing else; a layout-1 instance keeps
// its text.
func TestTheManualMergeRespellsTheInstanceSectionsInTheLayout(t *testing.T) {
	t.Parallel()
	local := "## 11) Feedback\n<!-- pose:instance-owned -->\n" +
		"Reports go to `.pose/feedback/`. Fill .pose/indexes/module-metadata.json.\n" +
		"Specs (.pose/specs/YYYY-MM-DD-<slug>.md) and `.pose/knowledge/notes.md` stay;\n" +
		"so does `locales/pt-BR/.pose/workflows/review.md`.\n"
	want := "## 11) Feedback\n<!-- pose:instance-owned -->\n" +
		"Reports go to `.pose/knowledge/feedback/`. Fill .pose/governance/module-metadata.json.\n" +
		"Specs (.pose/project/specs/YYYY-MM-DD-<slug>.md) and `.pose/knowledge/notes.md` stay;\n" +
		"so does `locales/pt-BR/.pose/workflows/review.md`.\n"
	v2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(v2, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	defer posemodel.ForgetInstanceLayoutVersion(v2)
	got, n := respellManualInLayout(v2, local)
	if got != want || n != 3 {
		t.Fatalf("layout 2: respelled %d:\n%s", n, got)
	}
	if again, m := respellManualInLayout(v2, got); again != got || m != 0 {
		t.Fatalf("a second respelling changed %d path(s)", m)
	}
	if got, n := respellManualInLayout(t.TempDir(), local); got != local || n != 0 {
		t.Fatalf("a layout-1 instance was respelled (%d):\n%s", n, got)
	}
}

// The update and an install over the instance run the respelling on the
// manuals they merge.
func TestUpdateAndReinstallRespellTheInstanceSections(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errB bytes.Buffer
	if code := Main([]string{"install", repo, "--skip-mcp"}, &out, &errB); code != 0 {
		t.Fatalf("install exit=%d\n%s\n%s", code, out.String(), errB.String())
	}
	manual := filepath.Join(repo, "POSE.md")
	note := "<!-- pose:instance-owned -->\nOur notes live in `.pose/feedback/`.\n"
	for _, verb := range []string{"update", "install"} {
		raw, err := os.ReadFile(manual)
		if err != nil {
			t.Fatal(err)
		}
		at := strings.LastIndex(string(raw), "<!-- pose:instance-owned -->\n")
		if at < 0 {
			t.Fatal("the manual has no instance-owned section")
		}
		edited := string(raw[:at]) + note + string(raw[at+len("<!-- pose:instance-owned -->\n"):])
		if err := os.WriteFile(manual, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errB.Reset()
		code := 0
		if verb == "update" {
			code = invocationIn(repo).Main([]string{"update", "--no-self"}, &out, &errB)
		} else {
			code = Main([]string{"install", repo, "--skip-mcp"}, &out, &errB)
		}
		if code != 0 {
			t.Fatalf("%s exit=%d\n%s\n%s", verb, code, out.String(), errB.String())
		}
		got, _ := os.ReadFile(manual)
		if strings.Contains(string(got), "`.pose/feedback/`") || !strings.Contains(string(got), "Our notes live in `.pose/knowledge/feedback/`.") {
			t.Fatalf("%s did not respell the instance's section:\n%s", verb, got)
		}
		if !strings.Contains(out.String()+errB.String(), "POSE.md: 1 .pose/ path(s) in the instance's sections now spelled in layout 2") {
			t.Errorf("%s did not report the respelling:\n%s\n%s", verb, out.String(), errB.String())
		}
	}
}
