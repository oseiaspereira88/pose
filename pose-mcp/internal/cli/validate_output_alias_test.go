package cli

import (
	"bytes"
	"strings"
	"testing"
)

// Batch review round 3 of pose-instance-path-resolver,
// validation-output-alias-collision: two outputs that name one file are
// refused before validation runs.
func TestValidateRefusesTwoOutputsOfOneFile(t *testing.T) {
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
