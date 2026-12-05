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
