package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorageLegacyInventoryContracts(t *testing.T) {
	hash, head := strings.Repeat("a", 64), strings.Repeat("b", 40)
	observation := `{"binary_sha256":"` + hash + `","observations":{"check":{"exit":0}}}`
	probe := `{"schema_version":1,"spec":"sample","probe_script":".pose/results/replay.py","base":` + observation + `,"after":` + observation + `}`
	analysis := `{"schema_version":1,"document_type":"actions_obligations_analysis","source_revision":"` + head + `","sources":[{"path":"input","sha256":"` + hash + `"}],"counts":{"backlog_candidates":1},"items":[{"id":"A","title":"issue","priority":"high"}]}`
	review := `{"schema_version":1,"reviewer":{"principal":"agent:reviewer"},"spec":"sample","decision":"changes-requested","subject":{"head":"` + head + `"},"mutations":{"count":2},"findings":[{"id":"F1","title":"change","severity":"medium","classification":"merge-blocker"}],"merge_blockers":1}`
	backlog := `{"schema_version":1,"spec":"sample","snapshot":{"open":1},"class_counts":{"review":1},"followups":[{"n":1,"spec":"sample","text":"check","class":"review"}]}`
	workflow := `{"schema_version":1,"mode":"snapshot/no-publication","attempt":1,"databaseId":11,"headSha":"` + head + `","createdAt":"2024-01-01T10:00:00Z","updatedAt":"2024-01-01T10:01:00Z","steps":[{"name":"build","conclusion":"success"}],"conclusion":"success"}`
	for raw, group := range map[string]string{
		probe: "legacy-probe-comparisons", analysis: "legacy-source-analyses", review: "legacy-review-envelopes", backlog: "legacy-backlog-reconciliations", workflow: "legacy-workflow-snapshots",
		`[{"command":["pose","artifact-check"],"exit_code":0,"stderr":"","stdout":"done"}]`: "legacy-review-tools",
		`{"schema_version":1,"kind":"automated-rehearsal","spec":"sample","engine":"test","corpus":{"repository":"repo","revision":"aaaaaaa"},"steps":[{"step":"test","cmd":"pose test","expect":"1","exit":1}],"summary":{"commands":1}}`: "legacy-rehearsals",
	} {
		if got := legacyResultGroup([]byte(raw), "unrelated.json"); got != group {
			t.Errorf("want %s got %s", group, got)
		}
		for _, bad := range []string{raw[:len(raw)-1], raw + "null", string([]byte{0xff}) + raw, `{"SCHEMA_VERSION":1,` + raw[1:]} {
			if got := legacyResultGroup([]byte(bad), "unrelated.json"); got != "" {
				t.Errorf("partial %s accepted as %s", group, got)
			}
		}
	}
	for _, bad := range []string{
		strings.Replace(probe, "check", "other", 1), strings.Replace(probe, "/replay", "/../replay", 1),
		strings.Replace(analysis, "candidates\":1", "candidates\":0", 1), strings.Replace(analysis, hash, hash[:8], 1),
		strings.Replace(review, head, head[:8], 1), strings.Replace(review, "blockers\":1", "blockers\":2", 1),
		strings.Replace(backlog, "review\":1", "review\":2", 1), strings.Replace(workflow, "10:01", "09:01", 1),
		`{"schema_version":9,"probe_script":".pose/results/check.py"}`,
		`{"schema_version":1,"reviewer":"agent:a","current":{},` + review[1:],
	} {
		if got := legacyResultGroup([]byte(bad), "report.json"); got != "" {
			t.Errorf("accepted invalid %s", got)
		}
	}
}

func TestStorageLegacyMachineLogs(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for _, test := range []struct{ suffix, raw, group string }{
		{".log", "[module] example\n  -> unit\n  <- unit pass 1s\n1 step(s) · 1 pass · 1s\nResult: SUCCESS\n", "legacy-validation-summaries"},
		{".log", "closeout.scope=spec:sample\ncloseout.digest=" + digest + "\ncloseout.lifecycle_done=true\ncloseout.review_approved=true\ncloseout.terminal=true\ncloseout.next_action=none\ncloseout.review_assurance=agent:reviewer\n", "legacy-closeout-summaries"},
		{".log", "--- FAIL: TestSample (1s)\nFAIL\nFAIL\texample.org/pkg\t1s\nFAIL\n", "legacy-go-test-failures"},
		{".log", "review_attestation.plan=record\nreview_attestation.bundle_id=rvb-aaaaaaaaaaaaaaaa\nreview_attestation.bundle_digest=" + digest + "\nreview_attestation.plan_digest=" + digest + "\nreview_attestation.apply=false\n", "legacy-attestation-previews"},
		{".jsonl", `{"args":["-C","dir","show"],"LANG":"C","LC_ALL":"C"}` + "\n", "legacy-git-environment-traces"},
		{".txt", "pkg/example.go:35: example\n", "legacy-source-locations"},
	} {
		if got := legacyLogGroup([]byte(test.raw), test.suffix); got != test.group {
			t.Errorf("got %s want %s", got, test.group)
		}
		for _, bad := range []string{test.raw[:len(test.raw)-1], test.raw + "partial\n", test.raw + "\x00\n"} {
			if got := legacyLogGroup([]byte(bad), test.suffix); got != "" {
				t.Errorf("partial %s", got)
			}
		}
	}
}

func TestStorageLegacyInventoryProtection(t *testing.T) {
	root := storageProject(t, "proj.one", map[string]string{
		"specs/old.md":         "---\nslug: old\nstatus: done\n---\n### Artifacts\n- modified: .pose/delivery/results/spec.py\n",
		"reports/old.md":       "[driver](../results/replay.py) [ignored](../results/../results/other.py)",
		"results/private.json": `{"schema_version":44,"probe_script":"other.py"}`, "results/bad.json": `{"key":1,"KEY":2}`,
		"results/other.py": "no", "results/spec.py": "spec", "results/replay.py": "private-script",
		"results/empty.log": "", "results/large.json": strings.Repeat("x", storageResultLimit+1),
		"reports/history/example.jsonl": "partial", "reports/history/other.jsonl": "",
	})
	r, err := InventoryStorage(t.Context(), root, StorageOptions{})
	if err != nil || !r.Complete || r.ProtectedOutputs["legacy-path-references"].Files != 2 || r.ProtectedOutputs["recurrence-history"].Files != 2 || r.EstimatedReclaimable != nil {
		t.Fatal(err, r.ProtectedOutputs, r.Issues)
	}
	var sum StorageBytes
	for _, reason := range []string{"empty", "file-limit", "invalid-or-ambiguous-json", "unsupported-version", "no-contract-or-reference"} {
		c := r.UnresolvedResults[reason]
		if c.Files != 1 {
			t.Fatal(reason, r.UnresolvedResults)
		}
		sum.add(c.Bytes)
	}
	if sum != r.ProtectedOutputs[unresolvedResults] {
		t.Fatal(sum, r.ProtectedOutputs)
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), "private-script") || strings.Contains(string(raw), "replay.py") || strings.Contains(string(raw), sha256Prefixed([]byte("private-script"))) {
		t.Fatal("inventory leaked content or identity", err)
	}
}

func TestStorageLegacyReleaseDependencies(t *testing.T) {
	root := storageProject(t, "proj.one", map[string]string{
		"specs/old.md":              "---\nslug: old\nstatus: done\ncompleted_at: 2024-01-01\n---\n### Artifacts\n- modified: .pose/results/before.json\n",
		"releases/v1/manifest.json": `{"version":"v1","specs":["old"]}`,
		"results/current.json":      `{"next":".pose/delivery/results/next.json","also":".pose/results/a.py"}`,
		"results/next.json":         `{"cycle":".pose/results/current.json","sha256":"` + sha256Prefixed([]byte("same")) + `"}`,
		"results/a.py":              "same", "results/b.py": "same", "results/c.py": "other",
	})
	if _, err := Evidence(Store{Root: root}).RecordRelocation(".pose/results/before.json", ".pose/results/current.json", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	g := readStorageTest(t, root)
	if len(g.losses) != 0 {
		t.Fatal(g.losses)
	}
	for reason, want := range map[string]int{"relocated-result-claim": 1, "release-result-claim": 1, "result-dependency": 3, "release-result-dependency": 3} {
		if g.pins["spec:old"][storagePin{"bytes", reason}] != want {
			t.Fatal(reason, g.pins)
		}
	}
	storageFixture(t, root, "results/current.json", `{"next":".pose/results/next.json"}`)
	g = readStorageTest(t, root)
	if len(g.losses) == 0 || g.pins["spec:old"][storagePin{"bytes", "release-result-dependency"}] != 0 {
		t.Fatal("changed destination retained its binding", g.pins, g.losses)
	}
}

func TestStorageLegacyReferenceRecheck(t *testing.T) {
	root := t.TempDir()
	name := storageFixture(t, root, "reports/old.md", "[driver](../results/replay.py)")
	dir, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	s := storageScan{report: StorageReport{Layout: 2, Complete: true}}
	f := storageFile{kind: StorageKind{Type: "reports"}}
	read := func() { s.observeResultSource(dir, ".pose/knowledge/reports/old.md", "old.md", info, &f) }
	read()
	if !s.resultLinks[".pose/delivery/results/replay.py"] {
		t.Fatal(s.resultLinks)
	}
	storageFixture(t, root, "reports/old.md", "[driver](../results/second.py)")
	if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	s.checking = true
	read()
	if s.report.Complete || s.report.Issues[0].Code != "concurrent-change" {
		t.Fatal(s.report.Issues)
	}
	s = storageScan{report: StorageReport{Layout: 2, Complete: true}, evidence: resultEvidence{bytes: resultReferenceBudget}}
	s.linkResult("a", "b")
	read()
	if !s.evidence.limited {
		t.Fatal("over budget")
	}
	if group, reason := s.protectedOutput("b", storageFile{kind: StorageKind{Type: "results"}, size: 1, result: &storageResultObservation{}}); group != unresolvedResults || reason != "reference-limit" {
		t.Fatal(group, reason)
	}
}

func BenchmarkStorageLegacyDependencies(b *testing.B) {
	g := newStorageReferences("proj.one")
	g.inventory.Layout = 1
	s := newStorageSources("", g)
	s.resultEdges = map[resultLink]bool{}
	for i := range 1000 {
		name := fmt.Sprintf(".pose/results/%d.json", i)
		s.digests[name] = sha256Prefixed([]byte(name))
		s.resultEdges[resultLink{name, fmt.Sprintf(".pose/results/%d.json", (i+1)%1000)}] = true
	}
	s.resultRoot("spec:test", ".pose/results/0.json")
	b.ReportAllocs()
	for b.Loop() {
		s.pinResultDependencies()
	}
}

func TestStorageLegacySealedLinks(t *testing.T) {
	const report = ".pose/results/subject.json"
	b := ReviewBundle{SchemaVersion: 1, State: "sealed", SealedAt: "2025-01-01T00:00:00Z",
		Payload:        ReviewBundlePayload{Scope: ReviewBundleScope{Ref: "spec:sample"}, Evidence: []ReviewBundleEvidence{{Report: report}, {Report: report}}},
		ExcludedInputs: []ReviewBundleInput{{Path: ".pose/results/excluded.py"}}}
	digest, err := reviewBundlePayloadDigest(b.Payload)
	if err != nil {
		t.Fatal(err)
	}
	b.BundleDigest = digest
	b.BundleID = "rvb-" + strings.TrimPrefix(digest, "sha256:")[:16]
	for _, intact := range []bool{true, false} {
		if !intact {
			b.Payload.Evidence[0].Report = ".pose/results/replaced.json"
		}
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		g := newStorageReferences("proj.one")
		s := newStorageSources(t.TempDir(), g)
		s.consume("bundle", "spec:sample", "bundle.json", raw)
		if intact {
			if len(s.sealedResults) != 1 || !s.sealedResults[resultLink{"spec:sample", report}] || legacyResultGroup(raw, "bundle.json") != "legacy-sealed-bundles" {
				t.Fatal(s.sealedResults, g.losses)
			}
		} else if len(s.sealedResults) != 0 || g.losses["seal-binding"] == 0 || legacyResultGroup(raw, "bundle.json") != "" {
			t.Fatal("accepted replaced evidence")
		}
	}
}

func TestStorageLegacyCanonicalLinks(t *testing.T) {
	for _, layout := range []int{1, 2} {
		s := storageScan{report: StorageReport{Layout: layout}}
		rel := SpellInLayout(".pose/results/report.md", layout)
		s.authoredLinks(rel, "results", []byte("[copy](./x.py) [driver](replay.py) [outside](../bad.py) [external](https://example.org/script.py) [self](report.md)"))
		if len(s.evidence.edges) != 1 || !s.resultLinks[SpellInLayout(".pose/results/replay.py", layout)] {
			t.Fatal(layout, s.evidence.edges)
		}
		for _, raw := range []string{
			`{"driver":".pose/results/private.py","schema_version":9}`,
			`{"driver":".pose/results/private.py","schema_version":1,"steps":[]}`,
			`{"driver":".pose/results/private.py","DRIVER":"other"}`,
			`{"driver":".pose/results/private.py"`,
		} {
			if group, reason := inspectResultJSON([]byte(raw), rel, &s); group != "" || reason == "" || len(s.evidence.edges) != 1 {
				t.Fatal(group, reason, s.evidence.edges)
			}
		}
	}
}

// A validation records many code and policy digests. Replaying those as
// result edges for each sealed scope used to exhaust the traversal budget.
func TestStorageLegacySharedValidation(t *testing.T) {
	g := newStorageReferences("proj.one")
	g.inventory.Layout = 1
	s := newStorageSources("", g)
	const report = ".pose/results/validation.json"
	s.digests[report] = sha256Prefixed([]byte("validation"))
	s.digests[".pose/results/input.py"] = sha256Prefixed([]byte("script"))
	s.resultEdges = map[resultLink]bool{{report, ".pose/results/input.py"}: true}
	for i := range 1000 {
		s.resultEdges[resultLink{report, sha256Prefixed([]byte(fmt.Sprint(i)))}] = true
	}
	for i := range 300 {
		s.resultRoot(fmt.Sprintf("spec:sample-%d", i), report)
	}
	s.pinResultDependencies()
	if len(g.losses) != 0 || len(g.pins) != 300 {
		t.Fatal(g.losses, len(g.pins))
	}
	for scope, pins := range g.pins {
		if pins[storagePin{"bytes", "result-dependency"}] != 1 {
			t.Fatal(scope, pins)
		}
	}
}
