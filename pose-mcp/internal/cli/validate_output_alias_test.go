package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch review round 3 of pose-instance-path-resolver,
// validation-output-alias-collision: two outputs that name one file are
// refused before validation runs.
func TestValidateRefusesTwoOutputsOfOneFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var out, errOut bytes.Buffer
	code := cmdValidate(root, []string{"--json-out", "results.json", "--sarif", "./results.json"}, &out, &errOut)
	if code != 2 || !strings.Contains(out.String()+errOut.String(), "same file") {
		t.Fatalf("two outputs of one file: %d %s %s", code, out.String(), errOut.String())
	}
}

// Batch round 39, path-resolver Order22: the refusal names the flags in
// one order, and the same spelling, every time.
func TestTheOutputClashIsSaidTheSameWayEveryTime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		var out, errOut bytes.Buffer
		cmdValidate(root, []string{"--json-out", "results.json", "--sarif", "./results.json", "--junit", "results.json"}, &out, &errOut)
		seen[out.String()+errOut.String()] = true
	}
	if len(seen) != 1 {
		t.Fatalf("Order22: the clash was said %d ways: %v", len(seen), seen)
	}
	for said := range seen {
		if !strings.Contains(said, "--json-out and --junit") {
			t.Fatalf("Order22: the clash is not said in the flags' order: %s", said)
		}
	}
}

func TestValidateKeepsDiagnosticsOffCanonicalResult(t *testing.T) {
	t.Parallel()
	root := resultFixture(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/results/v.json", "original")
	target := filepath.Join(root, ".pose", "results", "v.json")
	if err := os.Link(target, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ flag, name string }{
		{"--emit-plan", ".pose/results/./v.json"}, {"--junit", ".pose/results/v.json"},
		{"--sarif", ".pose/results/v.json"}, {"--json-out", "alias"}, {"--emit-plan", "alias"},
	} {
		var out, errOut bytes.Buffer
		code := cmdValidate(root, []string{tc.flag, tc.name}, &out, &errOut)
		if code != 2 || !strings.Contains(out.String()+errOut.String(), "results_path") {
			t.Errorf("%s: %d %s %s", tc.flag, code, out.String(), errOut.String())
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
			t.Fatal("diagnostic replaced canonical result", err)
		}
	}
}
