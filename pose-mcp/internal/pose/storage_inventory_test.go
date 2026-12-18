package pose

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func storageFixture(t *testing.T, root, rel, data string) string {
	t.Helper()
	p := filepath.Join(root, storageRoot, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStorageInventoryCensus(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string { return strings.TrimSpace(runStateTestGit(t, root, args...)) }
	git("init", "-q")
	spec := "---\nslug: example\nstatus: done\ncompleted_at: 2010-01-01\n---\n"
	storageFixture(t, root, "specs/example.md", spec)
	storageFixture(t, root, "specs/example.amendments.jsonl", "old")
	storageFixture(t, root, "NOTICE", "text")
	storageFixture(t, root, "LICENSE", "remove")
	git("add", storageRoot)
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "baseline")
	head := git("rev-parse", "HEAD")
	report, err := InventoryStorage(t.Context(), root, StorageOptions{Compare: head})
	if err != nil || !report.Complete || report.Git == nil || report.Git.Head.StorageBytes != report.Logical || *report.Git.Compare != report.Git.Head || report.Logical != (StorageBytes{4, int64(len(spec) + 13)}) {
		t.Fatalf("%v %+v", err, report)
	}
	if err := os.Remove(filepath.Join(root, storageRoot, "LICENSE")); err != nil {
		t.Fatal(err)
	}
	storageFixture(t, root, "NOTICE", "changed")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("review-private/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	private := storageFixture(t, root, "review-private/secret-session", "sensitive")
	if err := os.Link(private, filepath.Join(root, storageRoot, "alias")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(root, filepath.Join(root, storageRoot, "outside")); err != nil {
		t.Skip(err)
	}
	opt := StorageOptions{Analyze: true, Limit: 1}
	r, err := InventoryStorage(t.Context(), root, opt)
	if err != nil || !r.Complete || r.Next == "" || r.Direct.Files != 2 || r.Skipped != 1 || r.Logical.Files != 5 || r.Git.Changed != (StorageBytes{2, 16}) || r.Git.Deleted != 1 || r.Git.Ignored != (StorageBytes{1, 9}) {
		t.Fatalf("%v %+v %+v", err, r, r.Git)
	}
	if r.Unique != nil && (r.Logical.Bytes-r.Unique.Bytes != 9 || r.Unique.Files != 4) {
		t.Fatal("hardlink counted twice")
	}
	first := r.Next
	seen := 0
	for {
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "secret-session") || strings.Contains(string(raw), "sensitive") {
			t.Fatal("private detail leaked")
		}
		if len(r.Details) != 1 {
			t.Fatal("page size")
		}
		if d := r.Details[0]; d.Scope == "spec:example" && d.Cohort == "365d+" {
			seen++
		}
		if r.Next == "" {
			break
		}
		opt.Cursor = r.Next
		r, err = InventoryStorage(t.Context(), root, opt)
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen != 2 {
		t.Fatalf("closed groups: %d", seen)
	}
	storageFixture(t, root, "extra", "extra")
	opt.Cursor = first
	if _, err := InventoryStorage(t.Context(), root, opt); err == nil {
		t.Fatal("stale cursor accepted")
	}
}

func TestStoragePartialAndConfined(t *testing.T) {
	root := t.TempDir()
	storageFixture(t, root, "project.json", `{"layout_version":2}`)
	p := storageFixture(t, root, "project/specs/sample.md", "---\nslug: sample\n---\n")
	r, err := InventoryStorage(t.Context(), root, StorageOptions{})
	if err != nil || r.Complete || r.Git != nil || r.Logical.Files != 2 || len(r.Issues) == 0 {
		t.Fatalf("no git: %v %+v", err, r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, _ := InventoryStorage(ctx, root, StorageOptions{}); r.Complete || r.Issues[0].Code != "deadline" {
		t.Fatal(r)
	}
	original := betweenRegularCheckAndOpen
	defer func() { betweenRegularCheckAndOpen = original }()
	betweenRegularCheckAndOpen = func(_ *os.Root, name string) {
		if name == "sample.md" {
			if err := os.Rename(p, p+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(p+".old", p); err != nil {
				t.Fatal(err)
			}
		}
	}
	r, _ = InventoryStorage(t.Context(), root, StorageOptions{})
	if r.Complete || len(r.Issues) < 2 || r.Skipped != 0 {
		t.Fatalf("raced link: %+v", r)
	}
}

func TestStorageInitialClassesAreNotRemovalPermission(t *testing.T) {
	root := t.TempDir()
	for name, value := range map[string]string{
		"specs/work.md":                    "draft",
		"review-attempts/job/1.json":       "proof",
		"closeout-plans/work.json":         "plan",
		"indexes/.services.json.12345.tmp": "stage",
		"indexes/services.json":            "index",
		"unclaimed":                        "unknown",
	} {
		storageFixture(t, root, name, value)
	}
	r, err := InventoryStorage(t.Context(), root, StorageOptions{Analyze: true})
	if err != nil || len(r.Classes) != 6 || r.EstimatedReclaimable != nil {
		t.Fatalf("unexpected class report: %+v %v", r, err)
	}
	if r.Unique != nil && (r.ProtectedUnique == nil || *r.Unique != *r.ProtectedUnique) {
		t.Fatal("unprotected object")
	}
	total := int64(0)
	for _, c := range r.Classes {
		if c.Logical.Files != 1 {
			t.Errorf("unexpected %s count %d", c.Class, c.Logical.Files)
		}
		total += c.Logical.Bytes
	}
	if total != r.Logical.Bytes {
		t.Fatal("double count")
	}
	for _, d := range r.Details {
		if d.Custody == nil || *d.Custody != d.StorageKind.Custody() {
			t.Fatal("missing producer promise")
		}
	}
}

func TestStorageBlockedAndSameSizeHeaderEdit(t *testing.T) {
	root := t.TempDir()
	original := "---\nslug: paused\nstatus: blocked\ncompleted_at: 2000-01-01\n---\n"
	p := storageFixture(t, root, "specs/paused.md", original)
	dir, err := OpenInstanceDir(root, storageRoot, false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	scan := storageScan{report: StorageReport{Layout: 1, Complete: true, AsOf: "2026-12-17"}, files: map[string]storageFile{}, cohorts: map[string]string{}, ids: map[string]bool{}}
	scan.walk(t.Context(), dir, storageRoot, 0)
	if scan.cohorts["spec:paused"] != "open" {
		t.Errorf("blocked work: %+v", scan.cohorts)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	storageFixture(t, root, "specs/paused.md", strings.Replace(original, "blocked", "done   ", 1))
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	scan.checking = true
	scan.walk(t.Context(), dir, storageRoot, 0)
	if scan.report.Complete || len(scan.report.Issues) != 1 || scan.report.Issues[0].Code != "concurrent-change" {
		t.Errorf("owner changed without a loss: %+v", scan.report)
	}
}
