package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func TestPatch10LegacyFanout(t *testing.T) {
	root := t.TempDir()
	groupGit(t, root, "init", "-q")
	withCommitIdentity(t, root)
	var order []posemodel.SpecTrailerLogEntry
	for i, specs := range [][]string{{"alpha", "beta", "ignored"}, {"alpha"}, {"beta", "beta", "alpha"}, {"ignored"}} {
		name := specs[0] + string(rune('a'+i))
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.Repeat("a long patch spanning multiple writes\n", 4500)), 0600); err != nil {
			t.Fatal(err)
		}
		groupGit(t, root, "add", name)
		groupGit(t, root, "commit", "-qm", name)
		order = append(order, posemodel.SpecTrailerLogEntry{SHA: strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD")), Specs: specs})
	}
	recorded := map[string]recordedPatch{}
	for _, spec := range []string{"alpha", "beta", "ignored"} {
		digest, err := legacyTrailerPatchDigest(nil, root, order, spec)
		if err != nil {
			t.Fatal(err)
		}
		recorded[spec] = recordedPatch{digest: digest, rendering: patchRenderingLegacy}
	}
	trace := filepath.Join(t.TempDir(), "git.trace")
	t.Setenv("GIT_TRACE", trace)
	var op patchRead
	got, versions, pending := op.recordedPatchDecisions(nil, root, order, recorded, map[string]bool{"alpha": true, "beta": true}, true, true)
	if drift := op.warnings(); len(drift) != 0 || len(pending) != 0 || len(got) != 2 {
		t.Fatalf("unexpected drift %v, pending %v, digests %v", drift, pending, got)
	}
	for _, spec := range []string{"alpha", "beta"} {
		if !bytes.Equal(got[spec], recorded[spec].digest) || versions[spec] != patchRenderingLegacy {
			t.Fatalf("changed identity for %s", spec)
		}
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for i, entry := range order {
		reads := strings.Count(string(raw), " "+entry.SHA+" --")
		want := 1
		if i == 3 {
			want = 0
		}
		if reads != want {
			t.Errorf("commit %d: %d Git reads, want %d", i, reads, want)
		}
	}
}

// Force two children to share the last 256 bytes of a chunk. The second
// would fit by itself, but must fall back once the first is retained.
func TestISB10Memory(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	patches := map[string][]byte{"previous": make([]byte, batchedReadMaxBytes-256)}
	var wasted int64
	stream := func(limit int, sink io.Writer, args ...string) error {
		if args[len(args)-3] == a {
			return posemodel.ErrStreamReadLimit
		}
		frame := batchedCommitMarker + args[len(args)-2] + "\x00\n\n" + strings.Repeat("p", 160)
		if len(frame) > limit {
			return posemodel.ErrStreamReadLimit
		}
		_, err := io.WriteString(sink, frame)
		return err
	}
	readBatchedPatches(stream, []string{a, b}, patches, &wasted)
	if len(patches[a]) != 160 || patches[b] != nil {
		t.Fatalf("retained children %d + %d with only 256 bytes available", len(patches[a]), len(patches[b]))
	}
}

// Two operations finish their reads before either reports warnings.
func TestISB10DriftScope(t *testing.T) {
	run := func(spec string) patchRead {
		var op patchRead
		recorded := map[string]recordedPatch{spec: {digest: make([]byte, 32), rendering: patchRenderingLegacy}}
		op.recordedPatchDecisions(nil, "", nil, recorded, map[string]bool{spec: true}, false, true)
		return op
	}
	a, b := run("first"), run("second")
	first, second := a.warnings(), b.warnings()
	if strings.Join(first, ",") != "first" || strings.Join(second, ",") != "second" {
		t.Fatalf("crossed operation warnings: %q and %q", first, second)
	}
}
