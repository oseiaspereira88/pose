package delivery

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Compression15: a binary patch renders the same bytes
// whatever compression the repository configures.
func TestABinaryPatchIgnoresTheConfiguredCompression(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&body, "line %d some repetitive text %d\n", i, i%7)
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary")
	// Both renderings: show/3 still verifies the digests published with it.
	render := func() string {
		return fmt.Sprintf("%x %x", sha256.Sum256(git(patchShowArgsCompressed("HEAD")...)), sha256.Sum256(git(patchShowArgs("HEAD")...)))
	}
	want := render()
	for _, level := range []string{"0", "9"} {
		git("config", "core.compression", level)
		if got := render(); got != want {
			t.Fatalf("Compression15: core.compression=%s rendered another patch", level)
		}
	}
	git("config", "--unset", "core.compression")
	git("config", "core.loosecompression", "9")
	if got := render(); got != want {
		t.Fatal("Compression15: core.loosecompression=9 rendered another patch")
	}
}

// Batch round 32, Upgrade16: a show/3 digest published before the
// compression pin, under core.compression=0, keeps its identity when
// --no-reuse renders it again. A digest no rendering derives stands
// unverified, since the set changes a binary file (ADR
// binary-patches-named-by-blob, decision 3).
func TestAShow3DigestFromBeforeThePinKeepsItsIdentity(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	git("config", "core.compression", "0")
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&body, "line %d some repetitive text %d\n", i, i%7)
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary\n\nPOSE-Spec: s")
	sha := strings.TrimSpace(string(git("rev-parse", "HEAD")))
	order := []SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
	before := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	pinned := sha256.Sum256(git(patchShowArgsCompressed("--format=", sha, "--")...))
	fresh := sha256.Sum256(git(patchShowArgs("--format=", sha, "--")...))
	if before == pinned {
		t.Fatal("the fixture renders the same patch with and without the pin")
	}
	for name, tc := range map[string]struct {
		digest   []byte
		verified bool
	}{"before the pin": {before[:], true}, "pinned": {pinned[:], true}, "neither": {make([]byte, 32), false}} {
		recorded := map[string]recordedPatch{"s": {digest: tc.digest, rendering: patchRenderingCompressed}}
		_, _, pending := (&Collector{Repository: at(root)}).recordedPatchDecisions(order, recorded, map[string]bool{"s": true}, true, true)
		kept, unverified, mismatched := at(root).settlePendingSets(order, pending, map[string][]byte{"s": fresh[:]})
		if !bytes.Equal(kept["s"].digest, tc.digest) || kept["s"].rendering != patchRenderingCompressed || len(mismatched) != 0 {
			t.Errorf("Upgrade16 %s: the recorded digest was not kept: %+v %v", name, kept["s"], mismatched)
		}
		if verified := unverified["s"] == nil; verified != tc.verified {
			t.Errorf("%s: verified=%v, want %v", name, verified, tc.verified)
		}
	}
}

// Batch round 33, Origin17: a show/3 digest published before the pin under
// core.compression=0 is not re-identified once the setting changes to 9,
// where neither rendering derives it any more: it stands, reported as
// unverified with the binary file that explains it (ADR
// binary-patches-named-by-blob, which amends round 34's Proof18 for it).
func TestAChangedCompressionKeepsAPrePinOrigin(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	git("config", "core.compression", "0")
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		body.WriteString("line some repetitive text\n")
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary\n\nPOSE-Spec: s")
	sha := strings.TrimSpace(string(git("rev-parse", "HEAD")))
	order := []SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
	origin := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	git("config", "core.compression", "9")
	pinned := sha256.Sum256(git(patchShowArgsCompressed("--format=", sha, "--")...))
	fresh := sha256.Sum256(git(patchShowArgs("--format=", sha, "--")...))
	unpinned := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	if origin == pinned || origin == unpinned {
		t.Skip("fixture: a rendering still derives the origin")
	}
	recorded := map[string]recordedPatch{"s": {digest: origin[:], rendering: patchRenderingCompressed}}
	op := Collector{Repository: at(root)}
	_, _, pending := op.recordedPatchDecisions(order, recorded, map[string]bool{"s": true}, true, true)
	kept, unverified, mismatched := at(root).settlePendingSets(order, pending, map[string][]byte{"s": fresh[:]})
	// Label18: no show/2 warning is queued for it.
	if !bytes.Equal(kept["s"].digest, origin[:]) || strings.Join(unverified["s"], " ") != "f.bin" || len(mismatched) != 0 {
		t.Fatalf("an origin no rendering derives was re-identified or kept silently: %+v %v %v", kept["s"], unverified, mismatched)
	}
	if drift := op.Warnings(); len(drift) != 0 {
		t.Fatalf("Label18: a show/3 mismatch was queued as show/2 drift: %v", drift)
	}
}

// Batch round 33, Repeat17: the decision streams nothing for a show/3 set;
// it is pending for the shared collector, after the path checks.
func TestAShow3DecisionStreamsNothing(t *testing.T) {
	notARepo := t.TempDir()
	recorded := map[string]recordedPatch{"s": {digest: bytes.Repeat([]byte{1}, 32), rendering: patchRenderingCompressed}}
	digests, _, pending := (&Collector{Repository: at(notARepo)}).recordedPatchDecisions(nil, recorded, map[string]bool{"s": true}, false, true)
	if digests["s"] != nil || pending["s"].digest == nil {
		t.Fatalf("Repeat17: the show/3 set was decided before the shared read: %v %v", digests, pending)
	}
	if kept, _, _ := at(notARepo).settlePendingSets(nil, pending, map[string][]byte{}); len(kept) != 0 {
		t.Fatal("a set whose fresh read failed was kept")
	}
}

// compressionFixture is a repository whose one commit, of spec s, adds the
// given files.
func compressionFixture(t *testing.T, files map[string]string) (string, []SpecTrailerLogEntry) {
	t.Helper()
	root := t.TempDir()
	localPatchAttributes(t, root)
	groupGit(t, root, "init", "-q")
	withCommitIdentity(t, root)
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "change", "-m", "POSE-Spec: s")
	sha := strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD"))
	return root, []SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
}

func compressibleBinary() string {
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&body, "line %d some repetitive text %d\n", i, i%7)
	}
	return body.String()
}

// R2: two compressions of the same blob give two show/3 patches and one
// show/4 patch, which names both blobs in full. Another level stands for
// another library here: either changes only the compressed bytes.
func TestTheCurrentRenderingIgnoresHowABinaryIsCompressed(t *testing.T) {
	root, order := compressionFixture(t, map[string]string{"f.bin": compressibleBinary(), "a.txt": "one\n"})
	render := func(version, level string) []byte {
		t.Helper()
		args := patchShowArgsFor(version, "--format=", order[0].SHA, "--")
		for i, arg := range args {
			if arg == "core.loosecompression=1" {
				args[i] = "core.loosecompression=" + level
			}
		}
		out, err := DirectOutput(root, 1<<20, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if bytes.Equal(render(patchRenderingCompressed, "1"), render(patchRenderingCompressed, "9")) {
		t.Fatal("control: show/3 does not depend on the compression")
	}
	current := render(patchRenderingVersion, "1")
	if !bytes.Equal(current, render(patchRenderingVersion, "9")) {
		t.Fatal("the current rendering depends on the compression")
	}
	blob := strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD:f.bin"))
	if !strings.Contains(string(current), "index "+strings.Repeat("0", len(blob))+".."+blob+"\n") || strings.Contains(string(current), "GIT binary patch") {
		t.Fatalf("the binary change is not named by its blobs: %q", current)
	}
}

// R3 and D1: a patch of text alone has the same bytes in show/3 and show/4, so
// a published set is verified by the ordinary read and keeps its rendering.
func TestATextSetPublishedAsShow3IsVerifiedByTheCurrentRead(t *testing.T) {
	root, order := compressionFixture(t, map[string]string{"a.txt": "one\n", "b.txt": "GIT binary patch\n"})
	published, err := at(root).trailerPatchDigestWith(order, "s", patchShowArgsCompressed)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := at(root).trailerPatchDigestWith(order, "s", patchShowArgs)
	if err != nil {
		t.Fatal(err)
	}
	streamed := 0
	sharedRenderingStreamed = func(string) { streamed++ }
	defer func() { sharedRenderingStreamed = nil }()
	pending := map[string]recordedPatch{"s": {digest: published, rendering: patchRenderingCompressed}}
	kept, unverified, mismatched := at(root).settlePendingSets(order, pending, map[string][]byte{"s": fresh})
	if kept["s"].rendering != patchRenderingCompressed || len(unverified) != 0 || len(mismatched) != 0 || streamed != 0 {
		t.Fatalf("kept %+v, unverified %v, mismatched %v, %d extra reads", kept, unverified, mismatched, streamed)
	}
}

// R5 and R7: only a show/3 set that changes a file binary by its content may
// stand unverified. A changed digest of text, of text an attribute outside
// the commit renders as binary, or of a show/4 set, is refused.
func TestOnlyABinaryShow3SetStandsUnverified(t *testing.T) {
	forged := bytes.Repeat([]byte{0x5a}, sha256.Size)
	for name, tc := range map[string]struct {
		files      map[string]string
		attributes string
		rendering  string
		want       string // the binary files of the warning; empty: refused
	}{
		"binary":                      {map[string]string{"f.bin": compressibleBinary(), "a.txt": "one\n"}, "", patchRenderingCompressed, "f.bin"},
		"binary with a space":         {map[string]string{"my f.bin": compressibleBinary()}, "", patchRenderingCompressed, "my f.bin"},
		"text":                        {map[string]string{"a.txt": "one\n"}, "", patchRenderingCompressed, ""},
		"text that quotes a block":    {map[string]string{"a.txt": "GIT binary patch\nliteral 1\n"}, "", patchRenderingCompressed, ""},
		"text an attribute disguises": {map[string]string{"a.txt": "one\n"}, "a.txt -diff\n", patchRenderingCompressed, ""},
		"binary in show/4":            {map[string]string{"f.bin": compressibleBinary()}, "", patchRenderingVersion, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root, order := compressionFixture(t, tc.files)
			if tc.attributes != "" {
				if err := os.WriteFile(filepath.Join(root, ".git", "info", "attributes"), []byte(tc.attributes), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fresh, err := at(root).trailerPatchDigestWith(order, "s", patchShowArgs)
			if err != nil {
				t.Fatal(err)
			}
			pending := map[string]recordedPatch{"s": {digest: forged, rendering: tc.rendering}}
			kept, unverified, mismatched := at(root).settlePendingSets(order, pending, map[string][]byte{"s": fresh})
			if tc.want == "" {
				if len(kept) != 0 || len(unverified) != 0 || !strings.Contains(mismatched["s"], "cannot be verified") {
					t.Fatalf("not refused: %v %v %v", kept, unverified, mismatched)
				}
				return
			}
			if !bytes.Equal(kept["s"].digest, forged) || strings.Join(unverified["s"], "|") != tc.want || len(mismatched) != 0 {
				t.Fatalf("kept %v, unverified %v, mismatched %v", kept, unverified, mismatched)
			}
		})
	}
}

func writeCompressionFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The scanner reads a stream cut anywhere, and keeps the header of a rename.
func TestBinaryPatchScannerReadsAnyCut(t *testing.T) {
	stream := "diff --git a/x b/x\nindex 11..22 100644\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-GIT binary patch\n+" + strings.Repeat("y", 2*binaryPatchLineLimit) + "\n" +
		"diff --git a/old.gif b/new.gif\nsimilarity index 60%\nindex 33..44\nGIT binary patch\nliteral 1\nIcma\n\n"
	for _, size := range []int{1, 7, len(stream)} {
		var scan binaryPatchScanner
		for rest := stream; rest != ""; {
			n := min(size, len(rest))
			scan.Write([]byte(rest[:n]))
			rest = rest[n:]
		}
		if len(scan.found) != 1 || scan.found[0] != (binaryPatch{"a/old.gif b/new.gif", "33", "44"}) {
			t.Fatalf("cut at %d: %+v", size, scan.found)
		}
	}
}
