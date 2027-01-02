package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-evidence-ledgers-keyed-by-scope R1: the close's record paths,
// its outputs and a batch step's own outputs take the records kept by scope,
// and only the bundles and attestations among them.
func TestTheCloseTakesTheRecordsKeptByScope(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := ".pose/evidence/spec/backend/rvb-0123456789abcdef"
	run := dir + "/runs/rrn-0123456789abcdef"
	for rel, want := range map[string]bool{
		dir + "/bundle.json":                            true,
		dir + "/attestations/rva-0123456789abcdef.json": true,
		run + "/record.json":                            true,
		run + "/transcript":                             true,
		dir + "/notes.json":                             false,
		".pose/evidence/spec/backend/notes.json":        false,
	} {
		if got := isReviewRecordPath(root, rel); got != want {
			t.Errorf("record %s: %v", rel, got)
		}
	}
	outputs := closeoutOutputs(root)
	for rel, want := range map[string]bool{
		dir + "/bundle.json":                            true,
		dir + "/attestations/rva-0123456789abcdef.json": true,
		run + "/record.json":                            false,
	} {
		if got := closeoutOutput(outputs, rel); got != want {
			t.Errorf("close output %s: %v", rel, got)
		}
	}
	if !isReviewCapture(run+"/transcript") || !isReviewCapture(run+"/events.ndjson") || isReviewCapture(run+"/record.json") {
		t.Error("a keyed run's capture is not told from its record")
	}
	if reviewRecordStem(dir+"/bundle.json") != "rvb-0123456789abcdef" {
		t.Error("a keyed bundle's identifier is not its directory's")
	}
	// A keyed bundle names its identifier in its record, as one of before.
	abs := filepath.Join(root, filepath.FromSlash(dir+"/bundle.json"))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(`{"bundle_id":"rvb-ffffffffffffffff"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if isReviewRecordFile(root, dir+"/bundle.json") {
		t.Error("a keyed bundle naming another identifier is a record")
	}
	if err := os.WriteFile(abs, []byte(`{"bundle_id":"rvb-0123456789abcdef"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isReviewRecordFile(root, dir+"/bundle.json") {
		t.Error("a keyed bundle naming its identifier is not a record")
	}
}

// R1: the verdict cache's catalogue binds the bundles kept by scope: a
// changed or added one is a miss.
func TestTheVerdictCatalogueBindsTheKeyedBundles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := posemodel.ProjectRead{Root: root}
	digest := func() string {
		h := sha256.New()
		if !writeKeyedCatalogueDigest(posemodel.FilesOrNative(nil), store.Root, posemodel.Evidence(store), h) {
			t.Fatal("the keyed catalogue was not read")
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	write := func(rel, body string) {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	empty := digest()
	write(".pose/evidence/spec/backend/rvb-0123456789abcdef/bundle.json", `{"a":1}`)
	one := digest()
	write(".pose/evidence/spec/backend/rvb-0123456789abcdef/bundle.json", `{"a":2}`)
	changed := digest()
	write(".pose/evidence/spec/other/rvb-0123456789abcde0/bundle.json", `{"a":2}`)
	two := digest()
	seen := map[string]bool{}
	for _, d := range []string{empty, one, changed, two} {
		if seen[d] {
			t.Fatalf("the catalogue digest did not change: %s %s %s %s", empty, one, changed, two)
		}
		seen[d] = true
	}
}

// R1: a batch step that seals bundles owns the bundles it seals by scope,
// and nothing else kept beside them.
func TestASealingStepOwnsItsKeyedBundles(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(rel, body string) {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	git("init", "-q")
	git("config", "commit.gpgsign", "false")
	write(".pose/project.json", `{"project_id":"p"}`)
	git("add", "-A")
	git("commit", "-q", "-m", "instance")
	dir := ".pose/evidence/spec/backend/rvb-0123456789abcdef"
	write(dir+"/runs/rrn-0123456789abcdef/record.json", "{}")
	if _, err := commitStepUnder(root, "seal", "backend", batchStepOutputs(root, "review-bundles/")); err == nil {
		t.Fatal("a run kept beside the bundles was committed as the seal's")
	}
	if err := os.RemoveAll(filepath.Join(root, dir, "runs")); err != nil {
		t.Fatal(err)
	}
	write(dir+"/bundle.json", `{"bundle_id":"rvb-0123456789abcdef"}`)
	if _, err := commitStepUnder(root, "seal", "backend", batchStepOutputs(root, "review-bundles/")); err != nil {
		t.Fatalf("the sealed keyed bundle was not the step's: %v", err)
	}
}

// R1: the verdict context changes with a keyed bundle's bytes.
func TestTheVerdictContextBindsAKeyedBundle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rel := ".pose/evidence/spec/backend/rvb-0123456789abcdef/bundle.json"
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	before := closeoutVerdictContext(posemodel.ProjectRead{Root: root})
	if err := os.WriteFile(abs, []byte(`{"a":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	after := closeoutVerdictContext(posemodel.ProjectRead{Root: root})
	if before == "" || before == after {
		t.Fatalf("the verdict context did not bind the keyed bundle: %q %q", before, after)
	}
}
