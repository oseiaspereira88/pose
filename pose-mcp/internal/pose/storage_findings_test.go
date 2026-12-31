package pose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleFindings = ".pose/investigations/sample/2026-10-01-findings.md"

func TestStorageFindingsPlansLayouts(t *testing.T) {
	for _, layout := range []int{1, 2} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			root := t.TempDir()
			if layout == 2 {
				storageFixture(t, root, "project.json", `{"layout_version":2}`)
			}
			source := SpellInLayout(sampleFindings, layout)
			file := storageFixture(t, root, strings.TrimPrefix(source, ".pose/"), "original without backlink")
			seen := map[string]bool{}
			for _, family := range []string{"", "triage", "knowledge", "reports", "specs", "rules", "adr"} {
				choice, destination := "keep", ""
				if family == "triage" {
					choice = family
				} else if family != "" {
					choice = "consolidate"
					destination = InstanceRel(root, family+"/target.md")
					storageFixture(t, root, strings.TrimPrefix(destination, ".pose/"), "same summary")
				}
				plan, err := PlanFindingsDisposition(root, source, choice, destination)
				if err != nil || !plan.PreserveOriginal || !isSHA256(plan.PlanDigest) || seen[plan.PlanDigest] || plan.FindingsDigest != sha256Prefixed([]byte("original without backlink")) || plan.Destination != destination {
					t.Fatal(plan, err)
				}
				seen[plan.PlanDigest] = true
				if destination != "" && plan.DestinationDigest != sha256Prefixed([]byte("same summary")) {
					t.Fatal(plan)
				}
				if next, err := PlanFindingsDisposition(root, source, choice, destination); err != nil || next != plan {
					t.Fatal("nondeterministic plan", next, err)
				}
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "original without backlink" {
				t.Fatal("original changed", err)
			}
			if layout == 2 {
				for _, dir := range []string{"state", "feedback", "contributions", "reports/history"} {
					p := InstanceRel(root, dir+"/not-a-destination.md")
					storageFixture(t, root, strings.TrimPrefix(p, ".pose/"), "not an authored destination")
					if _, err := PlanFindingsDisposition(root, source, "consolidate", p); err == nil {
						t.Fatal("accepted", p)
					}
				}
			}
		})
	}
}

func TestStorageFindingsPlansRecheck(t *testing.T) {
	for _, change := range []string{"replace-source", "replace-destination", "late-replace-destination", "remove-destination", "edit-source", "edit-destination", "change-layout"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			const dest = ".pose/reports/target.md"
			sourceName := storageFixture(t, root, strings.TrimPrefix(sampleFindings, ".pose/"), "same")
			destName := storageFixture(t, root, "reports/target.md", "same")
			name := sourceName
			if strings.HasSuffix(change, "destination") {
				name = destName
			}
			calls := 0
			read := func(root, rel string, layout int, source bool) (findingsDocument, error) {
				calls++
				if calls == 3 && change != "late-replace-destination" || calls == 4 && change == "late-replace-destination" {
					info, err := os.Stat(name)
					if err != nil {
						t.Fatal(err)
					}
					switch {
					case change == "change-layout":
						storageFixture(t, root, "project.json", `{"layout_version":2}`)
					case change == "remove-destination":
						if err := os.Rename(name, name+".saved"); err != nil {
							t.Fatal(err)
						}
					default:
						text := "edit"
						if strings.Contains(change, "replace") {
							if err := os.Rename(name, name+".saved"); err != nil {
								t.Fatal(err)
							}
							text = "same"
						}
						if err := os.WriteFile(name, []byte(text), 0600); err != nil {
							t.Fatal(err)
						}
						if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
							t.Fatal(err)
						}
					}
				}
				return resolveFindingsDocument(root, rel, layout, source)
			}
			if plan, err := planFindingsDisposition(root, sampleFindings, "consolidate", dest, read); err == nil || plan != (FindingsDisposition{}) || calls < 3 {
				t.Fatal("accepted input drift", plan, err)
			}
		})
	}
}

func TestStorageFindingsPlansConfinement(t *testing.T) {
	root := t.TempDir()
	const dest = ".pose/reports/target.md"
	source := storageFixture(t, root, strings.TrimPrefix(sampleFindings, ".pose/"), "original")
	for _, raw := range []string{"", " \t\n", "\xffbad", "\x00", "---\ntitle: incomplete\n", "---\nslug: test\n---\n", strings.Repeat("x", findingsDocumentLimit+1)} {
		storageFixture(t, root, "reports/target.md", raw)
		if _, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", dest); err == nil {
			t.Fatal("accepted invalid destination", len(raw))
		}
	}
	storageFixture(t, root, "reports/target.md", strings.Repeat("a", findingsDocumentLimit))
	if _, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", dest); err != nil {
		t.Fatal(err)
	}
	storageFixture(t, root, "reports/target.md", "---\ntitle: complete\n---\n# Summary\n")
	for _, rel := range []string{"../" + dest, ".pose/reports/../reports/target.md", ".pose/reports/target.md\n", ".pose/reports//target.md", source, sampleFindings} {
		if _, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", rel); err == nil {
			t.Fatal("accepted noncanonical path", rel)
		}
	}
	storageFixture(t, root, strings.TrimPrefix(sampleFindings, ".pose/"), strings.Repeat("x", findingsDocumentLimit+1))
	if _, err := PlanFindingsDisposition(root, sampleFindings, "keep", ""); err == nil {
		t.Fatal("accepted oversized source")
	}
	storageFixture(t, root, strings.TrimPrefix(sampleFindings, ".pose/"), "original")
	external := storageFixture(t, t.TempDir(), "reports/private.md", "private")
	if err := os.Symlink(external, filepath.Join(root, ".pose", "reports", "link.md")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Dir(external), filepath.Join(root, ".pose", "reports", "links")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link.md", "links/private.md"} {
		if _, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", ".pose/reports/"+name); err == nil {
			t.Fatal("accepted link", name)
		}
	}
	if err := os.Rename(source, source+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, source); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanFindingsDisposition(root, sampleFindings, "triage", ""); err == nil {
		t.Fatal("accepted linked source")
	}
}

func TestStorageFindingsPlansClaims(t *testing.T) {
	const original = "claimed original"
	const old = ".pose/investigations/earlier/2026-10-01-findings.md"
	const active = "---\nslug: active\nstatus: in-progress\n---\n### Artifacts\n- modified: " + sampleFindings + "\n"
	const historical = "---\nslug: past\nstatus: done\ncompleted_at: 2024-01-01\n---\n### Artifacts\n- created: " + old + "\n- modified: .pose/results/report.json\n"
	root := storageProject(t, "proj.one", map[string]string{
		"specs/active.md": active, "specs/past.md": historical,
		"specs/prose.md":                               "---\nslug: prose\nstatus: draft\n---\nsee " + sampleFindings + "\n",
		"releases/v1/manifest.json":                    `{"version":"v1","specs":["past"]}`,
		"results/report.json":                          `{"digest":"` + sha256Prefixed([]byte(original)) + `","next":".pose/results/next.json"}`,
		"results/next.json":                            `{"findings":".pose/execution/investigations/other/2026-10-02-findings.md"}`,
		strings.TrimPrefix(sampleFindings, ".pose/"):   original,
		"investigations/other/2026-10-02-findings.md":  "second",
		"investigations/unused/2026-09-02-findings.md": "without a backlink",
		"reports/target.md":                            "summary",
	})
	if _, err := Evidence(Store{Root: root}).RecordRelocation(old, sampleFindings, "layout-migration"); err != nil {
		t.Fatal(err)
	}
	g := readStorageTest(t, root)
	if len(g.losses) != 0 || g.inventory.ProtectedOutputs["investigation-originals"].Files != 3 {
		t.Fatal(g.losses, g.inventory.ProtectedOutputs)
	}
	for reason, want := range map[string]int{"historical-findings-claim": 1, "release-findings-claim": 1, "relocated-findings-claim": 1, "findings-dependency": 2, "release-findings-dependency": 2} {
		if g.pins["spec:past"][storagePin{"bytes", reason}] != want {
			t.Fatal(reason, g.pins)
		}
	}
	if g.pins["spec:active"][storagePin{"bytes", "findings-claim"}] != 1 || g.pins["spec:prose"][storagePin{"bytes", "findings-claim"}] != 0 {
		t.Fatal(g.pins)
	}
	plan, err := PlanFindingsDisposition(root, old, "consolidate", ".pose/reports/target.md")
	if err != nil || !plan.PreserveOriginal || plan.FindingsDigest != sha256Prefixed([]byte(original)) {
		t.Fatal(plan, err)
	}
	if err := g.revalidate(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	storageFixture(t, root, strings.TrimPrefix(sampleFindings, ".pose/"), "changed original")
	if _, err := PlanFindingsDisposition(root, old, "keep", ""); err == nil {
		t.Fatal("accepted stale journal")
	}
	if err := g.revalidate(t.Context(), root); err == nil {
		t.Fatal("accepted stale graph")
	}
}

func TestStorageFindingsPlansSealedInputs(t *testing.T) {
	const scope = "spec:sample"
	digest := sha256Prefixed([]byte("original"))
	input := ReviewBundleInput{Kind: "evidence", Path: sampleFindings, Digest: digest}
	b := ReviewBundle{SchemaVersion: 1, State: "sealed", SealedAt: "2026-10-02T01:00:00Z",
		Payload:        ReviewBundlePayload{Scope: ReviewBundleScope{Ref: scope}, ConsumedInputs: []ReviewBundleInput{input, input}},
		ExcludedInputs: []ReviewBundleInput{{Path: ".pose/investigations/excluded/2026-10-02-findings.md", Digest: digest}}}
	sum, err := reviewBundlePayloadDigest(b.Payload)
	if err != nil {
		t.Fatal(err)
	}
	b.BundleDigest = sum
	b.BundleID = "rvb-" + strings.TrimPrefix(sum, "sha256:")[:16]
	for _, mode := range []string{"intact", "different-bytes", "bad-seal"} {
		g := newStorageReferences("proj.one")
		g.inventory.Layout = 2
		s := newStorageSources(t.TempDir(), g)
		s.digests[SpellInLayout(sampleFindings, 2)] = digest
		if mode == "different-bytes" {
			s.digests[SpellInLayout(sampleFindings, 2)] = sha256Prefixed([]byte("replacement"))
		}
		if mode == "bad-seal" {
			b.Payload.ConsumedInputs[0].Path = "changed.md"
		}
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		s.consume("bundle", scope, "bundle.json", raw)
		s.pinSealedFindings()
		n := g.pins[scope][storagePin{"bytes", "sealed-findings"}]
		if mode == "intact" && (n != 1 || len(g.losses) != 0) || mode != "intact" && (n != 0 || len(g.losses) == 0) {
			t.Fatal(mode, n, g.losses)
		}
	}
}

func TestStorageFindingsPlansArchiveClone(t *testing.T) {
	const recorded = ".pose/knowledge/summary.md"
	const archived = ".pose/knowledge/archive/summary.md"
	root := storageProject(t, "proj.one", map[string]string{
		strings.TrimPrefix(sampleFindings, ".pose/"): "original",
		strings.TrimPrefix(archived, ".pose/"):       "archived summary",
		"rules/other.md":                             "other summary",
	})
	if _, err := Evidence(Store{Root: root}).RecordRelocation(recorded, archived, "knowledge-archive"); err != nil {
		t.Fatal(err)
	}
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "archive binding")
	plan, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", recorded)
	if err != nil || plan.Destination != archived || plan.DestinationDigest != sha256Prefixed([]byte("archived summary")) {
		t.Fatal(plan, err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	runStateTestGit(t, root, "clone", "-q", "--no-local", root, clone)
	type result struct {
		plan FindingsDisposition
		err  error
	}
	results := make(chan result, 12)
	start := make(chan struct{})
	for i := range 12 {
		go func() {
			<-start
			choice, dest := "consolidate", recorded
			switch i % 3 {
			case 1:
				choice, dest = "triage", ""
			case 2:
				dest = ".pose/rules/other.md"
			}
			p, err := PlanFindingsDisposition(clone, sampleFindings, choice, dest)
			results <- result{p, err}
		}()
	}
	close(start)
	byPlan := map[string]int{}
	for range 12 {
		r := <-results
		if r.err != nil || !r.plan.PreserveOriginal || r.plan.FindingsDigest != plan.FindingsDigest {
			t.Fatal(r.plan, r.err)
		}
		if r.plan.Destination == archived && r.plan != plan {
			t.Fatal("clone did not reproduce plan")
		}
		byPlan[r.plan.PlanDigest]++
	}
	if len(byPlan) != 3 || byPlan[plan.PlanDigest] != 4 {
		t.Fatal(byPlan)
	}
	if status := runStateTestGit(t, clone, "status", "--porcelain", "--ignored"); status != "" {
		t.Fatal("plan wrote to clone", status)
	}
	storageFixture(t, clone, "knowledge/archive/summary.md", "different bytes")
	if _, err := PlanFindingsDisposition(clone, sampleFindings, "consolidate", recorded); err == nil {
		t.Fatal("accepted drift behind archived name")
	}
	storageFixture(t, clone, "knowledge/summary.md", "new document")
	now, err := PlanFindingsDisposition(clone, sampleFindings, "consolidate", recorded)
	if err != nil || now.Destination != recorded || now.PlanDigest == plan.PlanDigest {
		t.Fatal("did not prefer live document", now, err)
	}
}

func BenchmarkStorageFindingsPlans(b *testing.B) {
	root := b.TempDir()
	const destination = ".pose/reports/summary.md"
	for _, name := range []string{sampleFindings, destination} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(file, bytes.Repeat([]byte("x"), 64<<10), 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(2 * 64 << 10)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := PlanFindingsDisposition(root, sampleFindings, "consolidate", destination); err != nil {
			b.Fatal(err)
		}
	}
}
