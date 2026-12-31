package pose

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const mutationResult = `{"total":1,"killed":1,"mutations":[{"mutation":"change","tests":"TestChange","verdict":"killed"}]}`

func TestStorageLegacyContracts(t *testing.T) {
	review := `{"schema_version":1,"decision":"changes-requested","head":"` + strings.Repeat("a", 40) + `","spec":"sample","reviewer":{"id":"agent:reviewer"},"findings":[{"id":"item","severity":"low","title":"finding"}]}`
	for raw, group := range map[string]string{mutationResult: "legacy-mutations", review: "legacy-review-envelopes"} {
		if got := legacyResultGroup([]byte(raw), "arbitrary.json"); got != group {
			t.Fatal(got)
		}
	}
	for _, bad := range []string{
		mutationResult[:len(mutationResult)-1], mutationResult + "{}", strings.Replace(mutationResult, "1", "0", 1),
		strings.Replace(mutationResult, `"killed":1`, `"killed":0`, 1),
		`{"Total":1,` + mutationResult[1:], `{"schema_version":2,` + mutationResult[1:],
		strings.Replace(review, "1", "2", 1), strings.Replace(review, "agent:", "", 1), `{"current":{},` + review[1:],
	} {
		if got := legacyResultGroup([]byte(bad), "a.json"); got != "" {
			t.Fatal(bad, got)
		}
	}
}

func TestStorageDependencies(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "results/input.py", "script")
	storageFixture(t, root, "results/history.log", "recurrence")
	storageFixture(t, root, "results/other.py", "other")
	storageFixture(t, root, "results/report.json", `{"driver":".pose/delivery/results/input.py","sha256":"`+sha256Prefixed([]byte("recurrence"))+`","note":"run .pose/results/other.py"}`)
	storageFixture(t, root, "results/bad.json", `{"driver":".pose/results/other.py","driver":"x"}`)
	storageFixture(t, root, "results/big.json", mutationResult+strings.Repeat(" ", storageResultLimit))
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "history")
	check := func(over bool) {
		t.Helper()
		r, err := InventoryStorage(t.Context(), root, StorageOptions{})
		if err != nil || !r.Complete {
			t.Fatal(err, r.Issues)
		}
		if over {
			if len(r.ProtectedOutputs) != 1 || r.ProtectedOutputs["unresolved-results-and-auxiliaries"].Files != 22 {
				t.Fatal(r.ProtectedOutputs)
			}
			return
		}
		if r.ProtectedOutputs["legacy-path-references"].Files != 1 || r.ProtectedOutputs["legacy-digest-references"].Files != 1 || r.ProtectedOutputs["unresolved-results-and-auxiliaries"].Files != 4 {
			t.Fatal(r.ProtectedOutputs)
		}
	}
	check(false)
	for i := range 16 {
		storageFixture(t, root, "results/"+string(rune('a'+i))+".json", strings.Repeat(" ", storageResultLimit))
	}
	check(true)
}

func BenchmarkStorageLegacy(b *testing.B) {
	data := []byte(mutationResult)
	b.ReportAllocs()
	for b.Loop() {
		if legacyResultGroup(data, "file.json") == "" {
			b.Fatal("lost contract")
		}
	}
}

func TestStorageConcurrentProof(t *testing.T) {
	target := filepath.Join(t.TempDir(), "immutable")
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, content := range []string{"first", "other"} {
		go func() {
			<-start
			results <- publishPrivateProof("producer", target, []byte(content))
		}()
	}
	close(start)
	a, b := <-results, <-results
	var conflict *PublishConflictError
	if (a == nil) == (b == nil) || !errors.As(errors.Join(a, b), &conflict) {
		t.Fatal(a, b)
	}
	data, err := os.ReadFile(target)
	if err != nil || (string(data) != "first" && string(data) != "other") {
		t.Fatal(string(data), err)
	}
	if err := publishPrivateProof("producer", target, data); err != nil {
		t.Fatal(err)
	}
}

func TestStorageProofRecovery(t *testing.T) {
	target := filepath.Join(t.TempDir(), "proof")
	data := []byte("original")
	defer func() { PublishSyncHook = nil }()
	for _, stage := range []string{"file", "dir", "dir", ""} {
		PublishSyncHook = func(kind, path string) error {
			if kind == stage {
				return errors.New("injected failure")
			}
			return nil
		}
		out, err := publishProof(NativeFiles(), "fixture", target, data, PublishExpectation{Mode: ExpectAbsent})
		if (err == nil) != (stage == "") || out.Complete != (err == nil) || string(data) != "original" {
			t.Fatal(stage, out, err)
		}
		got, readErr := os.ReadFile(target)
		if stage == "file" && !os.IsNotExist(readErr) || stage != "file" && (readErr != nil || string(got) != "original") {
			t.Fatal(stage, readErr)
		}
	}
}

func TestStorageProcessInterruption(t *testing.T) {
	if stage := os.Getenv("POSE_TEST_PROOF_STOP"); stage != "" {
		PublishSyncHook = func(kind, target string) error {
			if kind == stage {
				os.Exit(71)
			}
			return nil
		}
		if err := publishPrivateProof("producer", "proof", []byte("original")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("reference", []byte("proof"), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, stage := range []string{"file", "dir"} {
		root := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run=^TestStorageProcessInterruption$")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "POSE_TEST_PROOF_STOP="+stage)
		var exit *exec.ExitError
		if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 71 {
			t.Fatal(stage, err)
		}
		if _, err := os.Lstat(filepath.Join(root, "reference")); !os.IsNotExist(err) {
			t.Fatal("premature reference", err)
		}
		target := filepath.Join(root, "proof")
		got, err := os.ReadFile(target)
		if stage == "file" && !os.IsNotExist(err) || stage == "dir" && string(got) != "original" {
			t.Fatal(stage, err)
		}
		if err := publishPrivateProof("producer", target, []byte("original")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStorageFindingsPlans(t *testing.T) {
	root := t.TempDir()
	source := ".pose/investigations/example/2026-12-01-findings.md"
	original := storageFixture(t, root, strings.TrimPrefix(source, ".pose/"), "claimed")
	for _, family := range []string{"specs", "rules", "adr"} {
		rel := family + "/entry.md"
		dest := ".pose/" + rel
		storageFixture(t, root, rel, "summary")
		plans := make(chan FindingsDisposition, 2)
		for range 2 {
			go func() {
				p, err := PlanFindingsDisposition(root, source, "consolidate", dest)
				if err != nil {
					t.Error(err)
				}
				plans <- p
			}()
		}
		a, b := <-plans, <-plans
		if a != b || !a.PreserveOriginal || a.FindingsDigest != sha256Prefixed([]byte("claimed")) {
			t.Fatal(a, b)
		}
		storageFixture(t, root, rel, "changed")
		c, err := PlanFindingsDisposition(root, source, "consolidate", dest)
		if err != nil || c.DestinationDigest == a.DestinationDigest {
			t.Fatal(c, err)
		}
		storageFixture(t, root, rel, "\x00binary")
		if _, err := PlanFindingsDisposition(root, source, "consolidate", dest); err == nil {
			t.Fatal("accepted binary")
		}
	}
	if err := os.Link(original, filepath.Join(root, ".pose", "adr", "alias.md")); err == nil {
		if _, err := PlanFindingsDisposition(root, source, "consolidate", ".pose/adr/alias.md"); err == nil {
			t.Fatal("accepted original as destination")
		}
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "claimed" {
		t.Fatal(err)
	}
}

func TestStorageValidationRollback(t *testing.T) {
	root := t.TempDir()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	target := filepath.Join(root, "validation.json")
	if err := os.WriteFile(target, []byte("prior"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"file", "dir"} {
		PublishSyncHook = func(kind, path string) error {
			if kind == stage {
				return errors.New("failure")
			}
			return nil
		}
		defer func() { PublishSyncHook = nil }()
		data := []byte("updated")
		proof, err := ValidationOutput(data, true).PromoteValidation(NativeFiles(), dir, target, data)
		if err == nil || proof.Complete {
			t.Fatal(proof, err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "prior" {
			t.Fatal(stage, string(got), err)
		}
	}
}

func TestStorageLegacyText(t *testing.T) {
	for input, want := range map[string]string{
		"- 2026-11-30T22:38:34Z crit matrix bound for review (93ed0af5)\n": "legacy-matrix-bindings",
		"ok  \texample.org/pkg\t0.1s\n":                                    "legacy-go-test-summaries",
		"surface.spec=sample\nsurface.targets=1\nsurface.results=10\nsurface.findings=0\nsurface.provenance_digest=sha256:" + strings.Repeat("a", 64) + "\n":                         "legacy-surface-summaries",
		"recurrence.flapping_keys=1\nrecurrence.resolved_clusters=2\nrecurrence.window_days=14\nrecurrence.threshold=3\nrecurrence.records_scanned=432\nrecurrence.flagged_keys=0\n": "legacy-recurrence-summaries",
	} {
		if got := legacyTextGroup([]byte(input)); got != want {
			t.Fatal(got, want)
		}
		for _, bad := range []string{input[:len(input)-1], input + "partial\n", input + "\x00\n"} {
			if got := legacyTextGroup([]byte(bad)); got != "" {
				t.Fatal(got, bad)
			}
		}
	}
}

func TestStorageLegacyReproduction(t *testing.T) {
	scan := storageScan{report: StorageReport{Layout: 2}}
	scan.observeResultLinks([]byte(`{"reproduce":"python3 -I .pose/results/check.py","command":"python3 -I .pose/results/test.py --output out.json","bad":{"command":"python3 -I .pose/results/other.py && exit"},"note":"python3 -I .pose/results/uncertain.py"}`), ".pose/delivery/results/a.json")
	if len(scan.resultLinks) != 2 || !scan.resultLinks[".pose/delivery/results/check.py"] || !scan.resultLinks[".pose/delivery/results/test.py"] {
		t.Fatal(scan.resultLinks)
	}
}
