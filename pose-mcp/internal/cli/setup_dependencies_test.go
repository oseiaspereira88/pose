package cli

import (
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
