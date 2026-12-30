package cli

import (
	"bytes"
	"encoding/json"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageCleanupSafety(t *testing.T) {
	root, file := archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	dir := filepath.Join(filepath.Dir(file), "archive")
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	sel := ".pose/knowledge/" + filepath.Base(file)
	args := []string{"cleanup", "--select", sel, "--json"}
	run := func(extra ...string) (int, string) {
		var out, diag bytes.Buffer
		code := cmdStorage(root, append(args, extra...), &out, &diag)
		return code, out.String() + diag.String()
	}
	code, raw := run()
	var p pose.CleanupPlan
	if code != 0 || json.Unmarshal([]byte(raw), &p) != nil || p.Action != "archive" || p.Recovered != 0 {
		t.Fatal(code, raw)
	}
	if code, other := run("--dry-run"); code != 0 || other != raw {
		t.Fatal(code, other)
	}
	if code, _ := run("--apply"); code == 0 {
		t.Fatal("no digest")
	}
	if code, _ := run("--apply", "--expect-plan", "stale"); code == 0 {
		t.Fatal("bad digest")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("preview created archive")
	}
	if code, diag := run("--apply", "--expect-plan", p.Digest); code != 0 {
		t.Fatal(code, diag)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.Base(file))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("source survived")
	}
	run("--apply", "--expect-plan", p.Digest)
	journal, err := pose.Evidence((pose.Store{Root: root})).ReadRelocations()
	if err != nil || len(journal) != 1 {
		t.Fatal("duplicate or missing journal", err, len(journal))
	}
}

func TestStorageCleanupListingsCreateNothing(t *testing.T) {
	root := newGitRepo(t)
	var out bytes.Buffer
	for _, cmd := range []struct {
		name string
		run  func(string, []string, io.Writer, io.Writer) int
		mode string
	}{
		{"knowledge", cmdKnowledgeHousekeeping, "list-expired"}, {"knowledge", cmdKnowledgeHousekeeping, "archive-expired"}, {"reports", cmdReportsHousekeeping, "list-stale"}, {"reports", cmdReportsHousekeeping, "archive-stale"}, {"events", cmdEventsHousekeeping, "list-expired"}, {"events", cmdEventsHousekeeping, "purge"},
	} {
		if cmd.run(root, []string{cmd.mode}, &out, &out) != 0 {
			t.Fatal(cmd.mode, out.String())
		}
		if _, err := os.Stat(filepath.Join(root, ".pose", cmd.name)); !os.IsNotExist(err) {
			t.Fatal("created", cmd.name)
		}
	}
}

func TestStorageCleanupReplacement(t *testing.T) {
	root, file := archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	var out bytes.Buffer
	args := []string{"cleanup", "--select", ".pose/knowledge/" + filepath.Base(file), "--json"}
	if cmdStorage(root, args, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	var p pose.CleanupPlan
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	before := betweenArchiveCheckAndMove
	defer func() { betweenArchiveCheckAndMove = before }()
	betweenArchiveCheckAndMove = func() {
		if err := os.WriteFile(file, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if cmdStorage(root, append(args, "--apply", "--expect-plan", p.Digest), &out, &out) == 0 {
		t.Fatal("stale plan applied")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "new" {
		t.Fatal("new data lost", e)
	}
}

func TestStorageCleanupSharedDocument(t *testing.T) {
	root, file := archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	if err := os.Link(file, filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	args := []string{"cleanup", "--select", ".pose/knowledge/" + filepath.Base(file), "--json"}
	code := cmdStorage(root, args, &out, &out)
	var p pose.CleanupPlan
	if code != 1 || json.Unmarshal(out.Bytes(), &p) != nil || p.Action != "block" || p.Reason != "shared-document" || p.Recovered != 0 {
		t.Fatalf("shared document: %d %s", code, out.String())
	}
}

func TestStorageCleanupAfterEffects(t *testing.T) {
	for _, phase := range []string{"move", "journal"} {
		t.Run(phase, func(t *testing.T) {
			root, file := archiveFixture(t)
			writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
			var out bytes.Buffer
			args := []string{"cleanup", "--select", ".pose/knowledge/" + filepath.Base(file), "--json"}
			var p pose.CleanupPlan
			if cmdStorage(root, args, &out, &out) != 0 || json.Unmarshal(out.Bytes(), &p) != nil || p.Action != "archive" {
				t.Fatal(out.String())
			}
			dst := filepath.Join(filepath.Dir(file), "archive", filepath.Base(file))
			oldMove, oldJournal := afterArchiveMove, betweenArchiveRecordAndCheck
			defer func() { afterArchiveMove, betweenArchiveRecordAndCheck = oldMove, oldJournal }()
			held := filepath.Join(root, "held")
			swap := func() {
				if err := os.Rename(dst, held); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(dst, []byte("replacement"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "move" {
				afterArchiveMove = swap
			} else {
				betweenArchiveRecordAndCheck = swap
			}
			out.Reset()
			if cmdStorage(root, append(args, "--apply", "--expect-plan", p.Digest), &out, &out) == 0 {
				t.Fatal("replacement confirmed")
			}
			if data, err := os.ReadFile(dst); err != nil || string(data) != "replacement" {
				t.Fatal("lost replacement", err)
			}
			if data, err := os.ReadFile(held); err != nil || !bytes.Contains(data, []byte("slug: old")) {
				t.Fatal("lost original", err)
			}
			raw, err := os.ReadFile(filepath.Join(pose.InstancePath(root, "cache"), "storage-cleanup-last.json"))
			var log struct {
				Item struct{ Object, Result, Error string }
			}
			if err != nil || json.Unmarshal(raw, &log) != nil || log.Item.Object != p.Object || log.Item.Result != "unconfirmed" || log.Item.Error != "archive-unconfirmed" || bytes.Contains(raw, []byte(filepath.Base(file))) || bytes.Contains(raw, []byte(root)) {
				t.Fatalf("missing or unsafe item result: %s %v", raw, err)
			}
		})
	}
}

func TestStorageCleanupTerminalCheckpoint(t *testing.T) {
	root := t.TempDir()
	writeArtifactTestFile(t, root, ".pose/specs/alpha.md", "---\nslug: alpha\nstatus: done\ncreated_at: 2026-07-01\ncompleted_at: 2026-10-24\n---\n## 2. Requirements\n- R1: preserve history.\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fixture")
	s := pose.Store{Root: root}
	cp := pose.CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := pose.Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	args := []string{"cleanup", "--select", pose.Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path, "--json"}
	run := func(extra ...string) pose.CleanupPlan {
		var out bytes.Buffer
		var p pose.CleanupPlan
		if cmdStorage(root, append(args, extra...), &out, &out) != 0 || json.Unmarshal(out.Bytes(), &p) != nil {
			t.Fatal(out.String())
		}
		return p
	}
	p := run()
	if p.Action != "quarantine" {
		t.Fatal(p)
	}
	logPath := filepath.Join(pose.InstancePath(root, "cache"), "storage-cleanup-last.json")
	if _, err := os.Lstat(logPath); !os.IsNotExist(err) {
		t.Fatal("preview produced diagnostic", err)
	}
	checkLog := func(plan pose.CleanupPlan, result string) {
		t.Helper()
		data, err := os.ReadFile(logPath)
		var log struct {
			Plan, Policy, Action, Result string
			Item                         struct{ Object, Result string }
		}
		if err != nil || json.Unmarshal(data, &log) != nil || log.Plan != plan.Digest || log.Policy != plan.Policy || log.Action != plan.Action || log.Result != result || log.Item.Result != result || log.Item.Object != plan.Object || bytes.Contains(data, []byte("alpha")) || bytes.Contains(data, []byte(root)) {
			t.Fatalf("invalid diagnostic: %v %s", err, data)
		}
	}
	for range 2 {
		got := run("--apply", "--expect-plan", p.Digest)
		if got.Action != "quarantined" || got.Recovered != 0 || got.Digest != p.Digest {
			t.Fatal(got)
		}
	}
	checkLog(p, "quarantined")
	recovery := run("--restore")
	checkLog(p, "quarantined")
	if recovery.Action != "restore" || recovery.Digest == p.Digest {
		t.Fatal(recovery)
	}
	got := run("--restore", "--apply", "--expect-plan", recovery.Digest)
	checkLog(recovery, "restored")
	if got.Action != "restored" || pose.Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != pose.CheckpointValid {
		t.Fatal(got)
	}
}
