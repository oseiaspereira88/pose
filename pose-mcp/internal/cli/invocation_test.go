package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureInvocation(dir string) Invocation {
	return Invocation{Dir: dir, Getenv: func(string) string { return "" }, Environ: func() []string { return nil }}
}

func TestInvocationIsolatesRootsAndRouting(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"left", "right"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := newGitRepo(t)
			dir := filepath.Join(root, "sub")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			inv := fixtureInvocation(dir)
			env := map[string]string{}
			if name == "right" {
				env["POSE_NO_RUNTIME"] = "1"
				env["POSE_USAGE_SUPPRESS_CLI"] = "1"
			}
			inv.Getenv = func(key string) string { return env[key] }
			got, err := inv.projectRoot()
			if err != nil || got != root {
				t.Fatal(got, err)
			}
			if _, standalone := inv.checkRoutingOptions([]string{"check"}); standalone != (name == "right") {
				t.Fatal("runtime routing")
			}
			if inv.shouldRecordCLIUsage("check", 0) != (name == "left") {
				t.Fatal("usage")
			}
			var out, errs bytes.Buffer
			if code := inv.Main([]string{"version", ".."}, &out, &errs); code != 0 || !strings.Contains(out.String(), "pose ") {
				t.Fatal(code, out.String(), errs.String())
			}
		})
	}
}

func TestInvocationRejectsUnregisteredChild(t *testing.T) {
	t.Parallel()
	inv := fixtureInvocation(t.TempDir())
	inv.Environ = func() []string { return []string{batchChildGateEnv + "="} }
	var out, errs bytes.Buffer
	if code := inv.Main([]string{"version"}, &out, &errs); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "before registering") {
		t.Fatal(code, out.String(), errs.String())
	}
}
