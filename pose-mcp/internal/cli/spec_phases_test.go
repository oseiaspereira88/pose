package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestSpecPhasesArgs(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	root := t.TempDir()
	if cmdStats(root, []string{"phases", "--invalid"}, &output, &output) != 2 {
		t.Fatal(output.String())
	}
	if cmdActivity(root, []string{"mark-ready", "foo", "junk"}, &output, &output) != 2 {
		t.Fatal(output.String())
	}
	output.Reset()
	if cmdStats(root, []string{"phases", "spec:../bad", "--json"}, &output, &output) == 0 || !strings.Contains(output.String(), "invalid") {
		t.Fatal(output.String())
	}
}
