package delivery

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

func TestPatch10LegacyFanout(t *testing.T) {
	root := t.TempDir()
	groupGit(t, root, "init", "-q")
	withCommitIdentity(t, root)
	var order []SpecTrailerLogEntry
	for i, specs := range [][]string{{"alpha", "beta", "ignored"}, {"alpha"}, {"beta", "beta", "alpha"}, {"ignored"}} {
		name := specs[0] + string(rune('a'+i))
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.Repeat("a long patch spanning multiple writes\n", 4500)), 0600); err != nil {
			t.Fatal(err)
		}
		groupGit(t, root, "add", name)
		groupGit(t, root, "commit", "-qm", name)
		order = append(order, SpecTrailerLogEntry{SHA: strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD")), Specs: specs})
	}
	recorded := map[string]recordedPatch{}
	for _, spec := range []string{"alpha", "beta", "ignored"} {
		digest, err := at(root).legacyTrailerPatchDigest(order, spec)
		if err != nil {
			t.Fatal(err)
		}
		recorded[spec] = recordedPatch{digest: digest, rendering: patchRenderingLegacy}
	}
	trace := filepath.Join(t.TempDir(), "git.trace")
	t.Setenv("GIT_TRACE", trace)
	op := Collector{Repository: at(root)}
	got, versions, pending := op.recordedPatchDecisions(order, recorded, map[string]bool{"alpha": true, "beta": true}, true, true)
	if drift := op.Warnings(); len(drift) != 0 || len(pending) != 0 || len(got) != 2 {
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
			return core.ErrStreamReadLimit
		}
		frame := batchedCommitMarker + args[len(args)-2] + "\x00\n\n" + strings.Repeat("p", 160)
		if len(frame) > limit {
			return core.ErrStreamReadLimit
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
	run := func(spec string) *Collector {
		op := &Collector{}
		recorded := map[string]recordedPatch{spec: {digest: make([]byte, 32), rendering: patchRenderingLegacy}}
		op.recordedPatchDecisions(nil, recorded, map[string]bool{spec: true}, false, true)
		return op
	}
	a, b := run("first"), run("second")
	first, second := a.Warnings(), b.Warnings()
	if strings.Join(first, ",") != "first" || strings.Join(second, ",") != "second" {
		t.Fatalf("crossed operation warnings: %q and %q", first, second)
	}
}

// The parent exceeds a scaled 512-byte allowance. Both halves fit when
// successful reads are consumed before admitting the next child.
func TestISB10Split(t *testing.T) {
	shas := []string{strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)}
	var calls []int
	stream := func(limit int, sink io.Writer, args ...string) error {
		start := len(args) - 2
		for start > 0 && len(args[start-1]) == 40 {
			start--
		}
		commits := args[start : len(args)-1]
		calls = append(calls, len(commits))
		var body strings.Builder
		for _, sha := range commits {
			body.WriteString(batchedCommitMarker + sha + "\x00\n\n" + strings.Repeat(sha[:1], 160))
		}
		if body.Len() > limit {
			return core.ErrStreamReadLimit
		}
		_, err := io.WriteString(sink, body.String())
		return err
	}
	wasted := int64(batchedReadWasteAllowance - 512)
	patches := map[string][]byte{}
	window := map[string][]byte{}
	walkPatchBatches(stream, shas, window, &wasted, nil, func(batch []string) {
		for _, sha := range batch {
			patches[sha] = window[sha]
			delete(window, sha)
		}
	})
	for _, sha := range shas {
		if string(patches[sha]) != strings.Repeat(sha[:1], 160) {
			t.Fatalf("missing %s after batches %v", sha[:1], calls)
		}
	}
	if len(calls) != 3 || calls[0] != 4 || calls[1] != 2 || calls[2] != 2 {
		t.Fatalf("unexpected batches %v", calls)
	}
}

func TestISB10Comparison(t *testing.T) {
	root, commits := batchedFixture(t)
	bad1, bad2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	var order []SpecTrailerLogEntry
	for _, sha := range []string{bad1, commits[0], bad2} {
		order = append(order, SpecTrailerLogEntry{SHA: sha, Specs: []string{"old"}})
	}
	trace := filepath.Join(t.TempDir(), "git.trace")
	t.Setenv("GIT_TRACE", trace)
	recorded := map[string]recordedPatch{"old": {digest: make([]byte, 32), rendering: patchRenderingLegacy}}
	op := Collector{Repository: at(root)}
	got, _, _ := op.recordedPatchDecisions(order, recorded, map[string]bool{"old": true}, true, true)
	warnings := op.Warnings()
	if !bytes.Equal(got["old"], recorded["old"].digest) || len(warnings) != 2 || !strings.Contains(warnings[0], bad1) || !strings.Contains(warnings[1], bad2) {
		t.Fatalf("incomplete comparison: %v", warnings)
	}
	raw, err := os.ReadFile(trace)
	if err != nil || !bytes.Contains(raw, []byte(commits[0])) {
		t.Fatalf("skipped subsequent commit: %v", err)
	}
}

// Batch round 27, N11DuplicateTrailers: a commit that repeats a spec's
// trailer is in its list twice and is streamed twice, as the per-spec path
// computed the recorded digest.
func TestTheLegacyComparisonKeepsARepeatedTrailer(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "a.txt")
	git("commit", "-q", "-m", "a\n\nPOSE-Spec: x\nPOSE-Spec: x")
	sha := git("rev-parse", "HEAD")
	repeated, err := at(root).legacyTrailerPatchDigest([]SpecTrailerLogEntry{{SHA: sha, Specs: []string{"x", "x"}}}, "x")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := at(root).legacyTrailerPatchDigest([]SpecTrailerLogEntry{{SHA: sha, Specs: []string{"x"}}, {SHA: sha, Specs: []string{"x"}}}, "x")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(repeated, twice) {
		t.Fatal("N11DuplicateTrailers: a repeated trailer was streamed once")
	}
}
