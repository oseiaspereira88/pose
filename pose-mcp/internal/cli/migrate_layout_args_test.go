package cli

import (
	"bytes"
	"testing"
)

// Batch round 16 of pose-instance-layout-migrator, N10: a digest on a
// preview, a repeated digest and JSON on an apply are usage errors, refused
// before the instance is read.
func TestMigrateLayoutRefusesAmbiguousArguments(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"--dry-run", "--plan-digest", "sha256:a"},
		{"--apply", "--plan-digest", "sha256:a", "--plan-digest", "sha256:b"},
		{"--apply", "--json", "--plan-digest", "sha256:a"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cmdMigrateLayout(root, args, &stdout, &stderr, "usage"); code != 2 {
			t.Fatalf("N10: %v was not a usage error: %d %s%s", args, code, stdout.String(), stderr.String())
		}
	}
}
