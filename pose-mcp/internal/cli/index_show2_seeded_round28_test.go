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

// Batch round 28, N1206: both no-reuse commands, on a seeded publication
// that recorded a show/2 set. A show/2 digest that differs from the fresh
// show/2 rendering keeps its identity and is reported as drift; a show/2
// set whose patch can no longer be streamed keeps its identity and is
// reported as unverified.
func TestTheNoReuseCommandsKeepASeededShow2Set(t *testing.T) {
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
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/alpha.txt\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("one\n"), 0o644)
	// pose check reads the change sets where the delivery policy is on.
	policy := posemodel.InstancePath(root, "policy/delivery.json")
	os.MkdirAll(filepath.Dir(policy), 0o755)
	if err := os.WriteFile(policy, []byte(fmt.Sprintf(`{"schema_version":%d,"enabled":true,"adopted_at":"2026-01-01"}`, posemodel.DeliveryIntegritySchemaVersion)), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	// Seed: the published alpha set becomes a show/2 record whose digest is
	// not the fresh show/2 rendering, republished as a valid generation.
	seededDigest := "sha256:" + strings.Repeat("5a", 32)
	store := posemodel.Store{Root: root}
	view := posemodel.IndexReads(store).ReadIndexGeneration()
	if view.Status != posemodel.IndexGenerationCurrent {
		t.Fatalf("the generation is %s: %s", view.Status, view.Reason)
	}
	var graph map[string]any
	if err := json.Unmarshal(view.Files["delivery-integrity.json"], &graph); err != nil {
		t.Fatal(err)
	}
	seededID := ""
	for _, item := range graph["change_sets"].([]any) {
		set := item.(map[string]any)
		if set["spec"] == "alpha" {
			// The seeded record keeps its tuple whole: its id is the one its
			// own range and the seeded digest derive, as a show/2 engine
			// wrote it. A digest changed without its id is never reused
			// (batch round 29, Tuple13).
			set["diff_rendering"], set["diff_digest"] = "show/2", seededDigest
			sum := sha256.Sum256([]byte("alpha\x00" + set["resolved_base"].(string) + "\x00" + set["resolved_head"].(string) + "\x00" + strings.Repeat("5a", 32)))
			seededID = "cs-" + hex.EncodeToString(sum[:6])
			set["id"] = seededID
		}
	}
	if seededID == "" {
		t.Skip("the index published no trailer set for alpha")
	}
	reseeded, _ := json.MarshalIndent(graph, "", "  ")
	outputs := map[string][]byte{}
	for name, body := range view.Files {
		outputs[name] = body
	}
	outputs["delivery-integrity.json"] = append(reseeded, '\n')
	if _, err := posemodel.IndexWrites(store).PublishIndexGeneration(outputs, view.Descriptor.Inputs); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "seeded show/2 publication")
	alpha := func() (string, string) {
		for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
			if set.Spec == "alpha" {
				return set.ID, set.DiffDigest
			}
		}
		return "", ""
	}
	// The identity is the one the recorded digest names: the first
	// no-reuse run settles it, and every later run keeps it.
	stable := seededID
	for _, cmd := range [][]string{{"index", "--no-reuse"}, {"check", "--no-reuse"}} {
		code, out := runPose(t, root, cmd...)
		id, digest := alpha()
		if stable == "" {
			stable = id
		}
		if id != stable || digest != seededDigest {
			t.Fatalf("N1206: pose %v re-identified the seeded show/2 set: %s %s (%d %.1500s)", cmd, id, digest, code, out)
		}
		if !strings.Contains(out, "show/2") || (!strings.Contains(out, "renders differently") && !strings.Contains(out, "renderiza diferente")) {
			t.Fatalf("N1206: pose %v did not report the show/2 drift: %d %.1500s", cmd, code, out)
		}
	}
	// Both commands must expose the cause and subject without parsing prose.
	assertWarnings := func(want string) {
		t.Helper()
		for _, cmd := range []string{"index", "check"} {
			var stdout, stderr bytes.Buffer
			inDir(t, root, func() { Main([]string{cmd, "--no-reuse", "--json"}, &stdout, &stderr) })
			data := stdout.Bytes()
			var record struct {
				Findings []struct{ Severity, Code, Path, Message string }
			}
			if err := json.Unmarshal(data, &record); err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, f := range record.Findings {
				if f.Code == want && f.Path == "spec:alpha" && f.Severity == "warning" && strings.Contains(f.Message, "show/2") {
					found++
				}
			}
			if found != 1 {
				t.Errorf("%s: expected one typed %s warning, got %.600s", cmd, want, data)
			}
		}
	}
	assertWarnings("patch-rendering-drift")
	// A failed stream: the commit's blob goes, the show/2 re-rendering
	// cannot finish, and the recorded identity still stands.
	blob, err := gitOutputBounded(root, 4096, "rev-parse", "HEAD~1:src/alpha.txt")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(blob))
	if err := os.Remove(filepath.Join(root, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Skipf("the blob is not loose: %v", err)
	}
	for _, cmd := range [][]string{{"index", "--no-reuse"}, {"index", "--no-reuse", "--quiet"}, {"check", "--no-reuse", "--quiet"}, {"check", "--no-reuse"}} {
		code, out := runPose(t, root, cmd...)
		if !strings.Contains(out, "show/2") || (!strings.Contains(out, "unverified") && !strings.Contains(out, "sem verificação")) {
			t.Fatalf("Patch10LegacyCoverage: pose %v did not distinguish a failed stream: %d %.1800s", cmd, code, out)
		}
		if id, digest := alpha(); id != stable || digest != seededDigest {
			t.Fatalf("N1206: pose %v re-identified the seeded show/2 set after a failed stream: %s %s (%d %.1500s)", cmd, id, digest, code, out)
		}
	}
	assertWarnings("patch-rendering-unverified")
}

// A failed stream of the current rendering, unlike a legacy warning, must abort after the
// actual patch read and leave the previously committed generation intact.
func TestFailedShow3StreamPreservesGeneration(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatal(out)
	}
	if err := os.WriteFile(filepath.Join(root, "stream.txt"), []byte("unique stream body\n"), 0644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-qm", "stream", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatal(out)
	}
	store := posemodel.Store{Root: root}
	before := posemodel.IndexReads(store).ReadIndexGeneration()
	if before.Status != posemodel.IndexGenerationCurrent {
		t.Fatal(before.Status)
	}
	id := artifactGit(t, root, "rev-parse", "HEAD:stream.txt")
	if err := os.Remove(filepath.Join(root, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "index", "--no-reuse")
	after := posemodel.IndexReads(store).ReadIndexGeneration()
	if code == 0 || !strings.Contains(out, patchRenderingVersion+" patch stream") || !strings.Contains(out, "alpha") || after.Status != posemodel.IndexGenerationCurrent || after.Descriptor.GenerationID != before.Descriptor.GenerationID {
		t.Fatalf("code=%d %.1200s", code, out)
	}
}
