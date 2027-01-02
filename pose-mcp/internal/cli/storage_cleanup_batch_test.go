package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pose "github.com/harne8/pose-mcp/internal/pose"
)

const (
	batchNote     = ".pose/knowledge/2020-01-01-note-old.md"
	batchReport   = ".pose/reports/2020-01-01-stale.md"
	batchArchived = ".pose/reports/archive/2020-01-01-ancient.md"
)

// batchFixture holds one candidate of each kind, all committed.
func batchFixture(t *testing.T) (root string, run func(args ...string) (int, cleanupBatchJSON, string)) {
	t.Helper()
	root, _ = archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	writeArtifactTestFile(t, root, batchReport, "stale")
	writeArtifactTestFile(t, root, ".pose/reports/2999-01-01-fresh.md", "fresh")
	writeArtifactTestFile(t, root, batchArchived, "ancient")
	writeArtifactTestFile(t, root, ".pose/investigations/example/2020-01-01-findings.md", "found")
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "commit", "-qm", "candidates")
	return root, func(args ...string) (int, cleanupBatchJSON, string) {
		t.Helper()
		var out, diag bytes.Buffer
		code := cmdStorage(root, append([]string{"cleanup", "--json"}, args...), &out, &diag)
		var got cleanupBatchJSON
		if out.Len() > 0 && json.Unmarshal(out.Bytes(), &got) != nil {
			t.Fatal(out.String())
		}
		return code, got, diag.String()
	}
}

func batchItem(t *testing.T, b cleanupBatchJSON, selection string) cleanupItemResult {
	t.Helper()
	for _, item := range b.Items {
		if item.Selection == selection {
			return item
		}
	}
	t.Fatalf("%s is not in the plan: %+v", selection, b.Items)
	return cleanupItemResult{}
}

func TestStorageCleanupBatchPlansEveryProvider(t *testing.T) {
	t.Parallel()
	root, run := batchFixture(t)
	writeArtifactTestFile(t, root, ".pose/reports/archive/2020-01-02-only-here.md", "never committed")
	code, plan, diag := run()
	if code != 0 || plan.Action != "batch" || plan.Recovered != int64(len("ancient")) || len(plan.Classes) == 0 {
		t.Fatal(code, plan, diag)
	}
	for selection, want := range map[string][3]string{
		batchNote:                           {"archive", "expired-note", "batch"},
		batchReport:                         {"archive", "stale-report", "batch"},
		batchArchived:                       {"remove", "expired-report", "batch"},
		".pose/reports/2999-01-01-fresh.md": {"keep", "retained", ""},
		".pose/reports/archive/2020-01-02-only-here.md":       {"block", "not-in-revision", ""},
		".pose/investigations/example/2020-01-01-findings.md": {"consolidate", "disposition-required", "disposition"},
	} {
		item := batchItem(t, plan, selection)
		if got := [3]string{item.Action, item.Reason, item.Apply}; got != want {
			t.Errorf("%s: %v, want %v", selection, got, want)
		}
		if item.Action == "archive" && item.Recovered != 0 {
			t.Error("a move was counted as freed space", item)
		}
	}
	// The item authorizes what its own preview does.
	var single pose.CleanupPlan
	var out bytes.Buffer
	if cmdStorage(root, []string{"cleanup", "--select", batchArchived, "--json"}, &out, &out) != 0 || json.Unmarshal(out.Bytes(), &single) != nil || single.Digest != batchItem(t, plan, batchArchived).Digest {
		t.Fatal(out.String())
	}
	if _, err := os.Lstat(pose.InstancePath(root, "cache")); !os.IsNotExist(err) {
		t.Fatal("the preview wrote", err)
	}
	if code, _, _ := run("--apply", "--expect-plan", "sha256:other"); code == 0 {
		t.Fatal("another digest was accepted")
	}
	code, done, diag := run("--apply", "--expect-plan", plan.Digest)
	if code != 0 || done.Result != "applied" || done.Recovered != plan.Recovered {
		t.Fatal(code, done, diag)
	}
	for selection, want := range map[string]string{batchNote: "archived", batchReport: "archived", batchArchived: "removed"} {
		if item := batchItem(t, done, selection); item.Result != want {
			t.Error(selection, item.Result)
		}
		if _, err := os.Lstat(filepath.Join(root, selection)); !os.IsNotExist(err) {
			t.Error("still there", selection, err)
		}
	}
	// A second run authorizes nothing, and Git gives the removed report back.
	if code, _, _ := run("--apply", "--expect-plan", plan.Digest); code == 0 {
		t.Fatal("the plan was applied twice")
	}
	journal, err := pose.Evidence(pose.Store{Root: root}).ReadRelocations()
	if err != nil || len(journal) != 2 {
		t.Fatal(len(journal), err)
	}
	artifactGit(t, root, "restore", "--source="+plan.Revision, batchArchived)
	if raw, err := os.ReadFile(filepath.Join(root, batchArchived)); err != nil || string(raw) != "ancient" {
		t.Fatal(string(raw), err)
	}
}

// An item that changed stops the batch. What came before stays done and said,
// what comes after is not attempted, and a new preview offers it.
func TestStorageCleanupBatchStopsAtTheFirstUnconfirmedItem(t *testing.T) {
	for name, disturb := range map[string]func(*testing.T, string){
		"edited document": func(t *testing.T, root string) { writeArtifactTestFile(t, root, batchReport, "edited") },
		"new hold": func(t *testing.T, root string) {
			writeArtifactTestFile(t, root, ".pose/policy/storage-retention.json", `{"schema_version":1,"holds":["spec:example"],"readers":[]}`)
		},
		"new commit": func(t *testing.T, root string) { artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "later") },
	} {
		t.Run(name, func(t *testing.T) {
			root, run := batchFixture(t)
			_, plan, _ := run()
			defer func() { betweenCleanupItems = nil }()
			betweenCleanupItems = func(n int) {
				if n == 1 {
					disturb(t, root)
				}
			}
			code, got, diag := run("--apply", "--expect-plan", plan.Digest)
			if code == 0 || got.Result != "partial" || got.Recovered != 0 || !strings.Contains(diag, batchReport) {
				t.Fatal(code, got, diag)
			}
			for selection, want := range map[string]string{batchNote: "archived", batchReport: "unconfirmed", batchArchived: "pending"} {
				if item := batchItem(t, got, selection); item.Result != want {
					t.Error(selection, item.Result)
				}
			}
			for _, kept := range []string{batchReport, batchArchived} {
				if _, err := os.Lstat(filepath.Join(root, kept)); err != nil {
					t.Error(err)
				}
			}
			raw, err := os.ReadFile(filepath.Join(pose.InstancePath(root, "cache"), "storage-cleanup-last.json"))
			var log struct {
				Result string
				Steps  []cleanupStep
			}
			if err != nil || json.Unmarshal(raw, &log) != nil || log.Result != "partial" || len(log.Steps) != 3 || log.Steps[0].Result != "archived" || log.Steps[1].Error != "archive-unconfirmed" || log.Steps[2].Result != "pending" || bytes.Contains(raw, []byte("2020-01-01")) {
				t.Fatalf("%s %v", raw, err)
			}
		})
	}
}

func TestStorageCleanupRemovalKeepsWhatItCannotProve(t *testing.T) {
	t.Parallel()
	root, run := batchFixture(t)
	reason := func() string {
		_, plan, _ := run()
		item := batchItem(t, plan, batchArchived)
		if item.Action == "remove" || item.Recovered != 0 {
			t.Fatal(item)
		}
		return item.Reason
	}
	guard := filepath.Join(root, filepath.Dir(batchArchived), archiveGuardName(filepath.Base(batchArchived)))
	if err := os.WriteFile(guard, []byte("moving"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := reason(); got != "unrecorded-move" {
		t.Error(got)
	}
	if err := os.Remove(guard); err != nil {
		t.Fatal(err)
	}
	// A gap on any scope leaves the removal undecided, and the moves decided.
	writeArtifactTestFile(t, root, ".pose/specs/gap.md", "---\nslug: gap\nstatus: draft\ndepends_on: absent\n---\n")
	_, plan, _ := run()
	if item := batchItem(t, plan, batchArchived); item.Reason != "incomplete-coverage" || item.Complete {
		t.Error(item)
	}
	if item := batchItem(t, plan, batchNote); item.Action != "archive" || plan.Action != "batch" || plan.Gaps["missing-identity"] != 1 {
		t.Error(item, plan.Gaps)
	}
	// A gap of the whole observation blocks every effect and keeps what is kept.
	writeArtifactTestFile(t, root, ".pose/unheard/of", "x")
	code, plan, _ := run()
	if code == 0 || plan.Action != "block" || batchItem(t, plan, batchNote).Action != "block" || batchItem(t, plan, ".pose/reports/2999-01-01-fresh.md").Action != "keep" {
		t.Error(code, plan)
	}
	os.RemoveAll(filepath.Join(root, ".pose/unheard"))
	os.Remove(filepath.Join(root, ".pose/specs/gap.md"))
	if _, err := pose.Evidence(pose.Store{Root: root}).RecordRelocation(".pose/reports/2020-01-01-ancient.md", batchArchived, "reports-archive"); err != nil {
		t.Fatal(err)
	}
	if got := reason(); got != "cited-by-journal" {
		t.Error(got)
	}
}

// The bytes are judged again once claimed. A process that stops there leaves
// the report under a name the next plan reports.
func TestStorageCleanupRemovalAfterTheClaim(t *testing.T) {
	root, run := batchFixture(t)
	_, plan, _ := run()
	dir := filepath.Join(root, filepath.Dir(batchArchived))
	claimed := func() string {
		t.Helper()
		found, err := filepath.Glob(filepath.Join(dir, ".pose-archiving-*"))
		if err != nil || len(found) != 1 {
			t.Fatal(found, err)
		}
		return found[0]
	}
	defer func() { afterPurgeClaim = nil }()
	afterPurgeClaim = func() {
		// Same size, inode and modification time: only the digest differs.
		name := claimed()
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(name, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString("ANCIENT"); err != nil {
			t.Fatal(err)
		}
		f.Close()
		if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	remove := []string{"cleanup", "--select", batchArchived, "--apply", "--expect-plan", batchItem(t, plan, batchArchived).Digest}
	var out bytes.Buffer
	if cmdStorage(root, remove, &out, &out) == 0 {
		t.Fatal("changed bytes were removed")
	}
	if raw, err := os.ReadFile(filepath.Join(root, batchArchived)); err != nil || string(raw) != "ANCIENT" {
		t.Fatal(string(raw), err)
	}
	artifactGit(t, root, "checkout", "--", batchArchived)
	_, plan, _ = run()
	remove[len(remove)-1] = batchItem(t, plan, batchArchived).Digest
	afterPurgeClaim = func() { panic("stopped") }
	func() {
		defer func() { _ = recover() }()
		cmdStorage(root, remove, &out, &out)
	}()
	rel, _ := filepath.Rel(root, claimed())
	_, plan, _ = run()
	if item := batchItem(t, plan, filepath.ToSlash(rel)); item.Action != "block" || item.Reason != "interrupted-operation" {
		t.Fatal(item)
	}
}

// Only the reproducible files of the cache are offered, one by one. What a run
// left under TMPDIR is listed for its own collector.
func TestMaintenanceCachesJoinTheCleanupPlan(t *testing.T) {
	root, run := batchFixture(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	cache := pose.InstanceRel(root, "cache") + "/"
	verdicts := cache + pose.CloseoutVerdictCache
	for _, name := range []string{verdicts, cache + "storage-checkpoint-quarantine.json", cache + "maintenance.lock"} {
		writeArtifactTestFile(t, root, name, "{}")
	}
	// A gap in the references holds no cache.
	writeArtifactTestFile(t, root, ".pose/unheard/of", "x")
	_, before, _ := run()
	stale := filepath.Join(tmp, "pose-index-123")
	if err := os.Mkdir(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-200 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	_, plan, _ := run()
	if item := batchItem(t, plan, "pose-index-123"); item.Apply != pose.CleanupByCollector || item.Class != pose.StorageTemporary || before.Digest != plan.Digest {
		t.Fatal(item, before.Digest, plan.Digest)
	}
	item := batchItem(t, plan, verdicts)
	if item.Action != "remove" || item.Reason != "reproducible-cache" || item.Apply != pose.CleanupBySelection || item.Recovered != 2 {
		t.Fatal(item)
	}
	for _, other := range plan.Items {
		if strings.HasPrefix(other.Selection, cache) && other.Selection != verdicts {
			t.Error("offered", other)
		}
	}
	if code, _, _ := run("--select", cache+"storage-checkpoint-quarantine.json"); code == 0 {
		t.Error("the recovery copy was accepted as a cache")
	}
	var out bytes.Buffer
	if cmdStorage(root, []string{"cleanup", "--select", verdicts, "--apply", "--expect-plan", item.Digest}, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	if _, err := os.Lstat(filepath.Join(root, verdicts)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, cache, "storage-checkpoint-quarantine.json")); err != nil {
		t.Fatal(err)
	}
}
