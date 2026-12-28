package cli

import (
	"bytes"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"os"
	"strings"
	"testing"
)

func TestSetupOffersOptionalDependencies(t *testing.T) {
	isolateHome(t)
	root := freshInstall(t)
	plan := setupJSON(t, root)
	if len(plan.Dependencies) != 2 {
		t.Fatal(plan.Dependencies)
	}
	code, out := runPose(t, root, "setup", "--no-input")
	if code != 0 {
		t.Fatal(out)
	}
	for _, d := range plan.Dependencies {
		if d.Effect == "" || d.Install == "" || !strings.Contains(out, d.Install) || !strings.Contains(out, d.Decision) {
			t.Fatalf("%+v: %s", d, out)
		}
	}
	for platform, hint := range map[string]string{"linux": "sudo apt install bubblewrap socat", "darwin": "built-in", "windows": "WSL 2"} {
		deps := setupDependencies(platform)
		if !strings.Contains(deps[0].Install, hint) || !strings.Contains(deps[1].Install, "pose runtime start") {
			t.Fatal(deps)
		}
	}
}

func TestSetupOptionalDecisionsSurviveReload(t *testing.T) {
	root := olderInstance(t)
	plan := setupJSON(t, root)
	answers := []string{"-", "n"}
	for _, state := range plan.New {
		switch state.ID {
		case "claude-sandbox":
			answers = append(answers, "d", "not used")
		case "worktree-runtime":
			answers = append(answers, "l", "later")
		default:
			answers = append(answers, "s")
		}
	}
	withSetupAnswers(t, strings.Join(answers, "\n")+"\n")
	if code, out := runPose(t, root, "setup"); code != 0 {
		t.Fatal(out)
	}
	doc, err := posemodel.ReadAdoptionDecisions(root)
	if err != nil || doc.Decisions["claude-sandbox"].Decision != "declined" || doc.Decisions["worktree-runtime"].Decision != "deferred" {
		t.Fatal(doc, err)
	}
	path := posemodel.InstancePath(root, "policy/review.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"claude-sandbox", "worktree-runtime"} {
		if code, _, errb := runAdopt(t, root, id, "--date", "2026-11-10", "--apply"); code != 0 {
			t.Fatal(errb)
		}
		doc, err := posemodel.ReadAdoptionDecisions(root)
		if err != nil || doc.OptionalTools[id] != "2026-11-10" || doc.Decisions[id].Decision != "" {
			t.Fatal(doc, err)
		}
		if !strings.Contains(strings.Join(setupJSON(t, root).InForce, ","), id) {
			t.Fatal(id)
		}
		if code, _, errb := runAdopt(t, root, id, "--off", "--apply"); code != 0 {
			t.Fatal(errb)
		}
		if strings.Contains(strings.Join(setupJSON(t, root).InForce, ","), id) {
			t.Fatal(id)
		}
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("optional tools changed review policy")
	}
}

func TestDoctorWarnsForAdoptedOptionalDependencies(t *testing.T) {
	root := olderInstance(t)
	t.Setenv("POSE_RUNTIME_DIR", t.TempDir()+"/absent")
	check := func(platform string, missing bool) map[string]string {
		warnings := map[string]string{}
		doctorOptionalDependencies(root, localeEN, platform, func(name string) (string, error) {
			if missing && name == "socat" {
				return "", os.ErrNotExist
			}
			return name, nil
		}, func(key, level, msg, hint string) {
			if level != "warn" {
				t.Error(level)
			}
			warnings[key] = msg + " " + hint
		})
		return warnings
	}
	if got := check("linux", true); len(got) != 0 {
		t.Fatalf("unadopted: %v", got)
	}
	for _, id := range []string{"worktree-runtime", "claude-sandbox"} {
		if code, _, errb := runAdopt(t, root, id, "--apply"); code != 0 {
			t.Fatal(errb)
		}
	}
	got := check("linux", true)
	if len(got) != 2 || !strings.Contains(got["setup.claude-sandbox"], "socat") || !strings.Contains(got["setup.claude-sandbox"], "apt install") || !strings.Contains(got["setup.worktree-runtime"], "pose runtime start") {
		t.Fatal(got)
	}
	if len(check("linux", false)) != 1 || len(check("darwin", true)) != 1 {
		t.Fatal("spurious sandbox warning")
	}
	if f, ok := findDoctorFinding(runDoctorJSON(t, root), "setup.worktree-runtime"); !ok || f.Level != "warn" {
		t.Fatal(f)
	}
	if _, err := os.Stat(os.Getenv("POSE_RUNTIME_DIR")); !os.IsNotExist(err) {
		t.Fatal("doctor prepared an endpoint")
	}
}
