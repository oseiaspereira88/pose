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

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"testing"
)

// Spec pose-patch-digest-ignores-local-compression.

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
	mustWrite(t, specPath, strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/demo.gif\n", 1))
	mustWrite(t, filepath.Join(root, "src", "demo.gif"), "\x00"+strings.Repeat("some repetitive text\n", 3000))
	mustWrite(t, posemodel.InstancePath(root, "policy/delivery.json"), fmt.Sprintf(`{"schema_version":%d,"enabled":true,"adopted_at":"2026-01-01"}`, posemodel.DeliveryIntegritySchemaVersion))
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	published := func() posemodel.ChangeSet {
		for _, set := range publishedChangeSets(t, root) {
			if set.Spec == "alpha" {
				return set
			}
		}
		return posemodel.ChangeSet{}
	}
	if got := published().DiffRendering; got != currentRendering {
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
			set["diff_rendering"], set["diff_digest"] = compressedRendering, "sha256:"+digest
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
		if set := published(); set.ID != id || set.DiffDigest != "sha256:"+digest || set.DiffRendering != compressedRendering || set.DiffOrigin != "" {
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
	if set := published(); set.ID == forged || set.DiffDigest == "sha256:"+digest || set.DiffRendering != currentRendering {
		t.Fatalf("a set of other commits was kept: %+v", set)
	}
}
