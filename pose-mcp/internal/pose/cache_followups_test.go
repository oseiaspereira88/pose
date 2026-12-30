package pose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLockThroughExternalProjectAlias(t *testing.T) {
	root := relocationRepo(t)
	project := filepath.Join(root, "nested")
	if err := os.MkdirAll(filepath.Join(project, ".pose"), 0755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(project, alias); err != nil {
		t.Skip(err)
	}
	if _, err := instanceLockDir(alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if dir, err := instanceLockDir(alias); err == nil || !strings.Contains(err.Error(), "common directory") {
		t.Fatalf("unexpected fallback %s %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(project, ".pose/.locks")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestCacheOnlyGlobMigration(t *testing.T) {
	s := ProjectRead{Root: relocationRepo(t)}
	writeRelocated(t, s.Root, ".pose/bin/pose", "binary")
	migrationIgnore(t, s.Root, ".pose/bi[n]/")
	p := followupPlan(t, s)
	if len(p.Moves) != 1 || p.Moves[0].To != ".pose/cache/bin" {
		t.Fatal(p)
	}
}
func TestTrackedRootReportMigration(t *testing.T) {
	root := relocationRepo(t)
	s := ProjectRead{Root: root}
	writeRelocated(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","results_path":"report.json"}`)
	writeRelocated(t, root, "report.json", "[]")
	reviewFixtureGit(t, root, "add", "-A")
	reviewFixtureGit(t, root, "commit", "-qm", "report")
	p := followupPlan(t, s)
	if _, err := LayoutFor(s).ApplyLayoutMigration(p.Digest); err != nil {
		t.Fatal(err)
	}
	if n, err := StageLayoutMoves(root, p.Moves); err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	const want = ".pose/delivery/results/report.json"
	policy, err := LoadDeliveryPolicy(root)
	if err != nil || policy.ResultsPath != want {
		t.Fatalf("%+v %v", policy, err)
	}
	if got := reviewFixtureGit(t, root, "show", ":"+want); got != "[]" {
		t.Fatal(got)
	}
	if got, err := Evidence(s).ResolveRelocatedPath("report.json"); err != nil || got != want {
		t.Fatalf("%s %v", got, err)
	}
}
func TestDeliveryResultsViewConfinement(t *testing.T) {
	root := t.TempDir()
	writeRelocated(t, root, ".pose/project.json", `{"layout_version":2}`)
	writeRelocated(t, root, ".pose/governance/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","results_path":".pose/delivery/out/report.json"}`)
	if err := os.MkdirAll(filepath.Join(root, ".pose/delivery"), 0755); err != nil {
		t.Fatal(err)
	}
	view := NewPreviewFiles(time.Now())
	if err := view.Symlink("../governance", filepath.Join(root, ".pose/delivery/out")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDeliveryPolicyIn(view, root); err == nil || !strings.Contains(err.Error(), "outside the delivery family") {
		t.Fatalf("view: %v", err)
	}
	if _, err := LoadDeliveryPolicy(root); err != nil {
		t.Fatal(err)
	}
}
func TestMigrationCacheDisappearsBeforeRename(t *testing.T) {
	s := ProjectRead{Root: relocationRepo(t)}
	writeRelocated(t, s.Root, ".pose/bin/pose", "binary")
	p := followupPlan(t, s)
	beforeCacheMove = func(cache string) {
		if err := os.RemoveAll(cache); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { beforeCacheMove = nil }()
	if _, err := LayoutFor(s).applyLayoutMigration(p.Digest); err == nil || !strings.Contains(err.Error(), "cache disappeared") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, ".pose/bin/pose")); err != nil {
		t.Fatal(err)
	}
	beforeCacheMove = nil
	if _, err := LayoutFor(s).applyLayoutMigration(p.Digest); err != nil {
		t.Fatal(err)
	}
	reviewFixtureGit(t, s.Root, "check-ignore", ".pose/cache/bin/pose")
}
func TestCommonDirectoryProbeDeadline(t *testing.T) {
	root := relocationRepo(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nexec /bin/sleep 3\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	defer func(old time.Duration) { commonDirProbeTimeout = old }(commonDirProbeTimeout)
	commonDirProbeTimeout = 100 * time.Millisecond
	start := time.Now()
	if _, err := instanceLockDir(root); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("deadline %v %v", time.Since(start), err)
	}
}
