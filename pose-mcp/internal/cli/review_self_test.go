package cli

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-implementer-self-review R2, R9: the command shows the guide or
// the comparison, in both forms, and leaves the project as it found it.
func TestReviewSelfReadsAndWritesNothing(t *testing.T) {
	root := dispatchInstance(t)
	before, _ := hashTree(root, true)
	for _, ref := range []string{"spec:alpha", "alpha"} {
		if code, out := runPose(t, root, "review", "self", ref); code != 0 || !strings.Contains(out, "review_self.requirement.R1=works") || !strings.Contains(out, "review_self.criterion.correctness=") || !strings.Contains(out, "review_self.file=pose-mcp/lib.go") || !strings.Contains(out, "review_self.record=- self-review: at=") {
			t.Fatalf("%s: %d %s", ref, code, out)
		}
	}
	code, out := runPose(t, root, "review", "self", "spec:alpha", "--json")
	var guide posemodel.SelfReviewGuide
	if err := json.Unmarshal([]byte(out), &guide); code != 0 || err != nil || guide.Schema != posemodel.SelfReviewGuideSchema {
		t.Fatalf("json: %d %v %s", code, err, out)
	}
	code, out = runPose(t, root, "review", "self", "--report", "--json")
	var report posemodel.SelfReviewReport
	if err := json.Unmarshal([]byte(out), &report); code != 0 || err != nil || report.Schema != posemodel.SelfReviewReportSchema || len(report.Groups) != 7 {
		t.Fatalf("report: %d %v %s", code, err, out)
	}
	if code, out = runPose(t, root, "review", "self", "--report"); code != 0 || !strings.Contains(out, "review_self.report.same=specs=0") || !strings.Contains(out, "rounds_to_approval_median=none") {
		t.Fatalf("report text: %d %s", code, out)
	}
	if after, _ := hashTree(root, true); !reflect.DeepEqual(after, before) {
		t.Fatal("pose review self wrote to the project")
	}
	for _, args := range [][]string{{}, {"spec:alpha", "--report"}, {"spec:alpha", "spec:beta"}, {"spec:alpha", "--apply"}} {
		if code, out := runPose(t, root, append([]string{"review", "self"}, args...)...); code != 2 {
			t.Errorf("%v: %d %s", args, code, out)
		}
	}
	if code, _ := runPose(t, root, "review", "self", "roadmap:x"); code != 1 {
		t.Errorf("a roadmap has a guide: %d", code)
	}
}

// R4: a skipped step says so, and the workflows and skills that ask for the
// pass name the setting that turns it off.
func TestReviewSelfIsNamedByTheFlowThatAsksForIt(t *testing.T) {
	root := dispatchInstance(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"review.self_review":"off"}}`)
	if code, out := runPose(t, root, "review", "self", "spec:alpha"); code != 0 || !strings.Contains(out, "review_self.mode=off") || !strings.Contains(out, "review.self_review") {
		t.Fatalf("off: %d %s", code, out)
	}
	dist := filepath.Join("..", "scaffold", "dist")
	for _, base := range []string{dist, filepath.Join(dist, "locales", "pt-BR")} {
		for _, file := range []string{".pose/workflows/feature.md", ".pose/workflows/bugfix.md", ".pose/workflows/refactor.md", ".agents/skills/pose-feature/SKILL.md", ".agents/skills/pose-bugfix/SKILL.md"} {
			text := string(mustRead(t, filepath.Join(base, file)))
			for _, want := range []string{"pose review self spec:<slug>", "pose settings get review.self_review", "session=same"} {
				if !strings.Contains(text, want) {
					t.Errorf("%s/%s does not say %q", base, file, want)
				}
			}
		}
	}
}
