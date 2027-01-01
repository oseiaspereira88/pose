package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-patch-digest-ignores-local-compression.

// compressionFixture is a repository whose one commit, of spec s, adds the
// given files.
func compressionFixture(t *testing.T, files map[string]string) (string, []posemodel.SpecTrailerLogEntry) {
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
	return root, []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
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
		out, err := gitOutputBounded(root, 1<<20, args...)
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
	published, err := trailerPatchDigestWith(nil, root, order, "s", patchShowArgsCompressed)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := trailerPatchDigestWith(nil, root, order, "s", patchShowArgs)
	if err != nil {
		t.Fatal(err)
	}
	streamed := 0
	sharedRenderingStreamed = func(string) { streamed++ }
	defer func() { sharedRenderingStreamed = nil }()
	pending := map[string]recordedPatch{"s": {digest: published, rendering: patchRenderingCompressed}}
	kept, unverified, mismatched := settlePendingSets(nil, root, order, pending, map[string][]byte{"s": fresh})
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
			fresh, err := trailerPatchDigestWith(nil, root, order, "s", patchShowArgs)
			if err != nil {
				t.Fatal(err)
			}
			pending := map[string]recordedPatch{"s": {digest: forged, rendering: tc.rendering}}
			kept, unverified, mismatched := settlePendingSets(nil, root, order, pending, map[string][]byte{"s": fresh})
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

// R4, R5 and R7 through the commands: a published show/3 set that changes a
// binary and does not reproduce keeps its identity, and every command that
// compares it says so, also with --quiet and on every later run. A set whose
// commits are not the history's is never kept.
func TestTheCommandsKeepABinarySetUnverified(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	matches, _ := filepath.Glob(filepath.Join(posemodel.InstancePath(root, "specs"), "*alpha*"))
	if len(matches) != 1 {
		t.Fatalf("spec not found: %v", matches)
	}
	specPath := matches[0]
	if info, _ := os.Stat(specPath); info != nil && info.IsDir() {
		specPath = filepath.Join(specPath, "spec.md")
	}
	raw, _ := os.ReadFile(specPath)
	writeCompressionFile(t, specPath, strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/demo.gif\n", 1))
	writeCompressionFile(t, filepath.Join(root, "src", "demo.gif"), compressibleBinary())
	writeCompressionFile(t, posemodel.InstancePath(root, "policy/delivery.json"), fmt.Sprintf(`{"schema_version":%d,"enabled":true,"adopted_at":"2026-01-01"}`, posemodel.DeliveryIntegritySchemaVersion))
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	published := func() posemodel.ChangeSet {
		for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
			if set.Spec == "alpha" {
				return set
			}
		}
		return posemodel.ChangeSet{}
	}
	if got := published().DiffRendering; got != patchRenderingVersion {
		t.Fatalf("a new set is rendered %q", got)
	}
	digest := strings.Repeat("5a", 32)
	seed := func(change func(set map[string]any)) string {
		t.Helper()
		store := posemodel.Store{Root: root}
		view := posemodel.IndexReads(store).ReadIndexGeneration()
		var graph map[string]any
		if err := json.Unmarshal(view.Files["delivery-integrity.json"], &graph); err != nil {
			t.Fatal(err)
		}
		id := ""
		for _, item := range graph["change_sets"].([]any) {
			set := item.(map[string]any)
			if set["spec"] != "alpha" {
				continue
			}
			set["diff_rendering"], set["diff_digest"] = patchRenderingCompressed, "sha256:"+digest
			delete(set, "diff_origin")
			if change != nil {
				change(set)
			}
			sum := sha256.Sum256([]byte("alpha\x00" + set["resolved_base"].(string) + "\x00" + set["resolved_head"].(string) + "\x00" + digest))
			id = "cs-" + hex.EncodeToString(sum[:6])
			set["id"] = id
		}
		body, _ := json.MarshalIndent(graph, "", "  ")
		outputs := map[string][]byte{}
		for name, file := range view.Files {
			outputs[name] = file
		}
		outputs["delivery-integrity.json"] = append(body, '\n')
		if _, err := posemodel.IndexWrites(store).PublishIndexGeneration(outputs, view.Descriptor.Inputs); err != nil {
			t.Fatal(err)
		}
		groupGit(t, root, "add", "-A")
		groupGit(t, root, "commit", "-q", "-m", "seeded publication")
		return id
	}
	id := seed(nil)
	for _, args := range [][]string{{"index"}, {"index"}, {"index", "--quiet"}, {"index", "--no-reuse"}, {"check", "--quiet"}, {"artifact-check", "--spec", "alpha"}, {"artifact-check", "--spec", "alpha", "--json"}, {"surface-check", "--spec", "alpha"}, {"surface-check"}} {
		_, out := runPose(t, root, args...)
		flat := strings.Join(strings.Fields(out), " ")
		if !strings.Contains(flat, "src/demo.gif") || !strings.Contains(flat, "unverified") && !strings.Contains(flat, "sem verificação") {
			t.Errorf("pose %v did not say the set is unverified: %.1500s", args, out)
		}
		if set := published(); set.ID != id || set.DiffDigest != "sha256:"+digest || set.DiffRendering != patchRenderingCompressed || set.DiffOrigin != "" {
			t.Fatalf("pose %v changed the published identity or marked it read: %+v", args, set)
		}
	}
	// The JSON of artifact-check stays one document: the warning is on stderr.
	var stdout, stderr bytes.Buffer
	inDir(t, root, func() { Main([]string{"artifact-check", "--spec", "alpha", "--json"}, &stdout, &stderr) })
	if !json.Valid(stdout.Bytes()) || !strings.Contains(stderr.String(), "unverified") {
		t.Errorf("artifact-check --json: %.300s / %.300s", stdout.String(), stderr.String())
	}
	// The closeout judges the same graph, and says it too, for its own spec.
	stderr.Reset()
	if _, err := closeoutDeliveryGraph(posemodel.NativeFiles(), root, "alpha", &stderr); err != nil || !strings.Contains(strings.Join(strings.Fields(stderr.String()), " "), "stand, unverified") {
		t.Errorf("the closeout did not say the set is unverified: %v %.600s", err, stderr.String())
	}
	stderr.Reset()
	if _, err := closeoutDeliveryGraph(posemodel.NativeFiles(), root, "alph", &stderr); err != nil || stderr.Len() != 0 {
		t.Errorf("another spec's closeout repeated the warning: %v %.600s", err, stderr.String())
	}
	// The ordered commits are part of the exception: a set that names others
	// is not this history's, and its digest is computed again.
	forged := seed(func(set map[string]any) {
		set["commits"] = append([]any{strings.Repeat("1", 40)}, set["commits"].([]any)...)
	})
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	if set := published(); set.ID == forged || set.DiffDigest == "sha256:"+digest || set.DiffRendering != patchRenderingVersion {
		t.Fatalf("a set of other commits was kept: %+v", set)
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
