package pose

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSpecCataloguePointLookupsDoNotScanSnapshots(t *testing.T) {
	root := t.TempDir()
	for i := range 32 {
		governanceWrite(t, root, fmt.Sprintf("unit-%02d.md", i), fmt.Sprintf("---\nslug: unit-%02d\nstatus: done\n---\nbody\n", i))
	}
	s := withSpecSnapshot(ProjectRead{Root: root})
	previous := specSnapshotServed
	defer func() { specSnapshotServed = previous }()
	scanned := 0
	specSnapshotServed = func(n int) { scanned += n }
	for range 8 {
		if _, err := Specs(s).Get("unit-31"); err != nil {
			t.Fatal(err)
		}
	}
	if scanned != 0 {
		t.Fatalf("point lookups copied %d unrelated metadata entries", scanned)
	}
}

func TestSpecCatalogueUnknownLocationBlocksCertainty(t *testing.T) {
	for _, name := range []string{"unknown", "archive", "escape.md"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			governanceWrite(t, root, "known.md", "---\nslug: known\n---\nbody\n")
			s := ProjectRead{Root: root}
			if name == "escape.md" {
				target := filepath.Join(t.TempDir(), "outside.md")
				if err := os.WriteFile(target, []byte("secret"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(specsDir(s.Root), name)); err != nil {
					t.Skip(err)
				}
			} else {
				governanceWrite(t, root, name+"/metadata.txt", "unknown")
			}
			for _, slug := range []string{"known", "absent"} {
				_, err := Specs(s).Get(slug)
				if err == nil || !strings.Contains(err.Error(), "catalogue-incomplete") || !strings.Contains(err.Error(), name) || errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s: unqualified result %v", slug, err)
				}
			}
		})
	}
}

func TestSpecCatalogueReadBudgetsAndAudit(t *testing.T) {
	const n, q = 32, 8
	root := t.TempDir()
	for i := range n {
		governanceWrite(t, root, fmt.Sprintf("unit-%02d.md", i), fmt.Sprintf("---\nslug: unit-%02d\nstatus: draft\n---\nbody\n", i))
	}
	files := &governanceCountingFiles{Files: NativeFiles()}
	s := ProjectRead{Root: root, FS: files}
	v := &reviewOperationView{root: root, files: files, maxRecords: n, maxRetainedText: catalogueMetadata, maxInputBytes: catalogueInput}
	err := v.run(func() {
		shared := bindReviewOperation(s, v)
		for i := range q {
			sp, err := Specs(shared).Get(fmt.Sprintf("unit-%02d", i))
			if err != nil || sp.Body != "body\n" {
				t.Fatalf("lookup %d: %v", i, err)
			}
		}
		if files.reads != n+q {
			t.Fatalf("capture and lookups: %d, expected %d", files.reads, n+q)
		}
	})
	if err != nil || files.reads > 2*(n+q) {
		t.Fatalf("audit: %d reads, %v", files.reads, err)
	}
}

func TestSpecCatalogueFallbackRetainsNoPrefix(t *testing.T) {
	root := t.TempDir()
	governanceWrite(t, root, "a.md", "---\nslug: a\n---\n")
	governanceWrite(t, root, "z.md", "---\nslug: z\n---\nlate")
	s := ProjectRead{Root: root}
	lookup := specView(reviewReaderFor(s.Root, s.FS, s.capture.view, s.Federation), s.capture.snapshots.specs)
	for _, budget := range []struct{ entries, text int }{{1, 1024}, {10, 1}} {
		c := captureSpecCatalogue(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, budget.entries, budget.text, catalogueInput)
		if !c.fallback || c.entries != nil || c.bySlug != nil || c.err != nil {
			t.Fatal("retained a partial catalogue")
		}
		sp, err := lookup.Lookup("z", nil, c.snapshot())
		if err != nil || sp.Body != "late" {
			t.Fatalf("lost tail: %v", err)
		}
	}
	c := captureSpecCatalogue(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, 1, 1, catalogueInput)
	governanceWrite(t, root, "last.md", "---\nslug: z\n---\nlate")
	if _, err := lookup.Lookup("z", nil, c.snapshot()); !errors.Is(err, ErrGovernanceReadViewChanged) {
		t.Fatalf("mutation ignored: %v", err)
	}
	c = captureSpecCatalogue(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, 1, 1, catalogueInput)
	var conflict SpecIdentityConflictError
	if _, err := lookup.Lookup("z", nil, c.snapshot()); !errors.As(err, &conflict) {
		t.Fatalf("selected duplicate: %v", err)
	}
	c = captureSpecCatalogue(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, 1, 1, 3)
	if c.err == nil || !strings.Contains(c.err.Error(), "catalogue-incomplete") {
		t.Fatal("byte limit certified an inventory")
	}
}

func TestSpecCatalogueLocationsAndIndependentResults(t *testing.T) {
	root := t.TempDir()
	for path, text := range map[string]string{
		"README.md": "documentation", "flat.amendments.jsonl": "{}\n",
		"flat.md":                            "---\nslug: flat\ncomponents: a,b\npriority: 1\n---\ntext",
		"2026-12-01-folder/spec.md":          "---\nslug: folder\n---\nbody",
		"2026-12-01-folder/amendments.jsonl": "{}\n", "2026-12-01-folder/image.txt": "asset",
		"split/intent.md": "# Split\n", "split/STATUS.md": "done",
	} {
		governanceWrite(t, root, path, text)
	}
	files := &governanceCountingFiles{Files: NativeFiles()}
	s := withSpecSnapshot(ProjectRead{Root: root, FS: files})
	list, err := Specs(s).List("", "")
	if err != nil || len(list) != 3 || files.reads != 4 {
		t.Fatalf("listing: %v, %d reads: %v", list, files.reads, err)
	}
	list[0].Components[0] = "changed"
	*list[0].Priority = 5
	again, err := Specs(s).List("", "")
	if err != nil || again[0].Components[0] != "a" || *again[0].Priority != 1 {
		t.Fatal("mutable metadata escaped")
	}
	for slug, want := range map[string]string{"flat": "text", "folder": "body", "split": "# Split\n\ndone"} {
		got, err := Specs(s).Get(slug)
		if err != nil || got.Body != want {
			t.Fatalf("%s: %+v %v", slug, got, err)
		}
	}
	if files.reads != 8 {
		t.Fatalf("split status or another body read twice: %d", files.reads)
	}
}

type catalogueEscape struct{ path string }

func (p catalogueEscape) locate(string, Files, os.DirEntry) (specLocation, error) {
	return specLocation{path: p.path}, nil
}

func TestSpecCatalogueProviderCannotAuthorizePaths(t *testing.T) {
	root := t.TempDir()
	governanceWrite(t, root, "a.md", "---\nslug: a\n")
	s := ProjectRead{Root: root}
	for _, provider := range []SpecLocationResolver{nil, catalogueEscape{filepath.Join(t.TempDir(), "a.md")}, treeSpecLocations{}} {
		_, err := scanSpecLocations(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, provider, 1000, func(Spec) { t.Fatal("invalid source was selected") })
		var loss *specCatalogueLoss
		if !errors.As(err, &loss) {
			t.Fatalf("missing coverage loss: %v", err)
		}
	}
}

func TestSpecCatalogueResolverRebindingAndConcurrentReads(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	resolver := ArtifactResolver{}.WithSpecSnapshots()
	for _, root := range []string{first, second} {
		governanceWrite(t, root, "a.md", "---\nslug: a\n---\n"+root)
		s := resolver.withSpecSnapshot("proj.same", ProjectRead{Root: root})
		var group sync.WaitGroup
		for range 12 {
			group.Go(func() {
				got, err := Specs(s).Get("a")
				if err != nil || got.Body != root {
					t.Errorf("cross-project lookup %+v: %v", got, err)
				}
			})
		}
		group.Wait()
	}
}

func TestSpecCatalogueReservedArchive(t *testing.T) {
	root := t.TempDir()
	qualifiedFile(t, root, "project.json", `{"schema_version":2,"layout_version":2,"project_id":"proj.sample"}`)
	s := ProjectRead{Root: root}
	dir := filepath.Join(specsDir(s.Root), "archive")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte("---\nslug: a\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Specs(s).Get("a"); err == nil || !strings.Contains(err.Error(), "unsupported-catalogue-contract") {
		t.Fatalf("archive exposed without authority: %v", err)
	}
}

func TestSpecCatalogueFiftyThousand(t *testing.T) {
	if os.Getenv("POSE_CATALOGUE_SCALE") != "1" {
		t.Skip("opt in to the 50,000-spec qualification")
	}
	root := t.TempDir()
	for i := range 50000 {
		slug := fmt.Sprintf("unit-%05d", i)
		governanceWrite(t, root, slug+".md", "---\nslug: "+slug+"\nstatus: done\n---\n"+strings.Repeat("x", 1000))
	}
	s := withSpecSnapshot(ProjectRead{Root: root})
	c := snapshotCatalogue(s.Root, FilesOrNative(s.FS), s.capture.snapshots.specs, SpecDiscoveryFor(s).readSpecLocation)
	if !c.fallback || c.entries != nil || c.bySlug != nil || c.err != nil {
		t.Fatalf("unexpected retained catalogue: %d, %v", len(c.entries), c.err)
	}
	if sp, err := Specs(s).Get("unit-49999"); err != nil || len(sp.Body) != 1000 {
		t.Fatalf("tail: %v", err)
	}
	governanceWrite(t, root, "zz.md", "---\nslug: unit-00000\n---\n")
	var conflict SpecIdentityConflictError
	if _, err := Specs(withSpecSnapshot(s)).Get("unit-00000"); !errors.As(err, &conflict) {
		t.Fatalf("missed duplicate in last position: %v", err)
	}
}

func TestSpecCataloguePartialDiscoveryNeverCertifiesIdentity(t *testing.T) {
	root := t.TempDir()
	governanceWrite(t, root, "a/unknown.txt", "?")
	governanceWrite(t, root, "b.md", "---\nslug: duplicate\n---\n")
	governanceWrite(t, root, "c.md", "---\nslug: duplicate\n---\n")
	governanceWrite(t, root, "z.md", "---\nslug: tail\n---\n")
	s := withSpecSnapshot(ProjectRead{Root: root})
	var coverage SourceCoverage
	got, err := SpecDiscoveryFor(s).discoverSpecs(&coverage)
	if err != nil || len(coverage.Losses) != 1 || len(got) != 3 || got[2].Slug != "tail" {
		t.Fatalf("partial discovery: %+v %+v %v", got, coverage, err)
	}
	for _, store := range []ProjectRead{s, {Root: root}} {
		var conflict SpecIdentityConflictError
		if _, err := Specs(store).Get("duplicate"); !errors.As(err, &conflict) {
			t.Fatalf("lost conflict: %v", err)
		}
		var loss *specCatalogueLoss
		for _, slug := range []string{"tail", "absent"} {
			if _, err := Specs(store).Get(slug); !errors.As(err, &loss) || loss.path != "a" {
				t.Fatalf("%s certified despite loss: %v", slug, err)
			}
		}
		if list, err := Specs(store).List("", ""); !errors.As(err, &loss) || list != nil {
			t.Fatalf("strict list: %+v %v", list, err)
		}
	}
	c := captureSpecCatalogue(s.Root, FilesOrNative(s.FS), SpecDiscoveryFor(s).readSpecLocation, 3, catalogueMetadata, catalogueInput)
	if !c.fallback || c.err == nil || c.entries != nil || c.bySlug != nil || len(c.coverage.Losses) != 0 {
		t.Fatal("retained partial results above the combined entry and loss budget")
	}
}
