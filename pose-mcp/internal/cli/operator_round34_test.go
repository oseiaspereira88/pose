package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 34, operator Output7: a failed build or validation step's
// diagnostics lose URL credentials and terminal controls before they show.
func TestAFailedPublishStepHidesURLCredentials(t *testing.T) {
	t.Parallel()
	got := publishFailureText("validate", 1, "ok\nfatal: https://user:s3cret@example.invalid/x.git\x1b[2J\n")
	if strings.Contains(got, "s3cret") || strings.ContainsRune(got, '\x1b') || !strings.Contains(got, "https://***@example.invalid") {
		t.Fatalf("Output7: the step diagnostic is not sanitized: %q", got)
	}
}

// Batch round 34, operator Hook7: what a rejecting hook prints loses URL
// credentials before a triage or close reports it.
func TestARejectingHookHidesURLCredentials(t *testing.T) {
	t.Parallel()
	out, err := closeGitOutput(exec.Command("sh", "-c", `printf 'rejected: https://user:s3cret@example.invalid/x.git\033[2J\n'; exit 1`))
	if err == nil {
		t.Fatal("the failure was lost")
	}
	if strings.Contains(out, "s3cret") || strings.ContainsRune(out, '\x1b') {
		t.Fatalf("Hook7: the hook output is not sanitized: %q", out)
	}
}

// Batch round 34, operator Ignored7: a triage record Git ignores, present
// before the triage writes, is refused rather than overwritten and removed.
func TestAnIgnoredTriageRecordIsRefused(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	writeCloseoutCLIFile(t, root, ".gitignore", "records/\n")
	groupGit(t, root, "add", ".gitignore")
	groupGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
	if err := triageRecordClean(root, "records/a.json"); err != nil {
		t.Fatalf("fixture: an absent record is refused: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "records"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, "records/a.json", "{}\n")
	if err := triageRecordClean(root, "records/a.json"); err == nil {
		t.Fatal("Ignored7: an existing ignored record was accepted")
	}
}

// Batch round 34, operator Authority7 and Revision7: only the committed
// triage record is adopted, and its decision replaces an older one this
// copy of the batch holds.
func TestOnlyTheCommittedTriageIsAdoptedAndItIsAuthoritative(t *testing.T) {
	t.Parallel()
	wt := newGitRepo(t)
	rel := triageRecordRel(wt, "s", "rrn-1")
	path := filepath.Join(wt, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	record := func(disposition, reason string) {
		raw := `{"schema":"` + reviewTriageSchema + `","batch":"b1","scope":"spec:s","run":"rrn-1","follow_ups":[{"id":"F1","disposition":"` + disposition + `","reason":"` + reason + `"}]}`
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		groupGit(t, wt, "add", "-f", rel)
		groupGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "record")
	}
	record(triageWait, "written, never committed")
	s := &reviewBatchScope{Slug: "s", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1"}}}
	adoptCommittedTriage(wt, "b1", s)
	if s.Triage[0].Disposition != "" {
		t.Fatalf("Authority7: an uncommitted record was adopted: %+v", s.Triage[0])
	}
	commit()
	record(triageFix, "the newer committed reason")
	commit()
	s = &reviewBatchScope{Slug: "s", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1", Disposition: triageWait, Reason: "the older saved reason"}}}
	adoptCommittedTriage(wt, "b1", s)
	if s.Triage[0].Disposition != triageFix || s.Triage[0].Reason != "the newer committed reason" {
		t.Fatalf("Revision7: the committed decision did not replace the older one: %+v", s.Triage[0])
	}
}

// publishFixture is a repository with a bare origin and a fake engine
// whose steps call step with their name and directory.
func publishFixture(t *testing.T, nested bool, step func(name, dir, project string) (int, string)) (string, string) {
	t.Helper()
	setCommitDate(t, "2026-12-15T12:00:00Z")
	top := t.TempDir()
	project := top
	if nested {
		project = filepath.Join(top, "proj")
	}
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", top, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	for rel, body := range map[string]string{
		".pose/specs/alpha.md":          "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: alpha\n",
		".pose/indexes/notes.json":      "{}\n",
		".pose/indexes/spec-graph.json": "{}\n",
		"lib/a.go":                      "package lib\n",
	} {
		p := filepath.Join(project, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	withCommitIdentity(t, top)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		return step(args[0], dir, project)
	}
	return project, remote
}

// Batch round 34, operator Inventory7: a file under the index directory
// that the index step did not produce, removed while the steps run, is not
// committed as part of the index.
func TestAnUnrelatedIndexRemovalIsNotCommitted(t *testing.T) {
	var project string
	project, _ = publishFixture(t, false, func(name, dir, p string) (int, string) {
		if name == "index" {
			os.WriteFile(filepath.Join(p, ".pose/indexes/spec-graph.json"), []byte("{\"n\":1}\n"), 0o644)
			os.Remove(filepath.Join(p, ".pose/indexes/notes.json"))
		}
		return 0, "ok"
	})
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "notes.json") {
		t.Fatalf("Inventory7: an unrelated removal was committed: %d %v", code, lines.lines)
	}
}

// Batch round 34, operator Checkout7: what validation edits in its
// checkout does not reach check, even when the index did not change.
func TestCheckRunsInAFreshCheckoutWhenTheIndexIsUnchanged(t *testing.T) {
	var validated, checked string
	project, _ := publishFixture(t, false, func(name, dir, p string) (int, string) {
		switch name {
		case "validate":
			validated = dir
			os.WriteFile(filepath.Join(dir, "lib/a.go"), []byte("package lib // edited by validation\n"), 0o644)
		case "check":
			checked = dir
			raw, _ := os.ReadFile(filepath.Join(dir, "lib/a.go"))
			if string(raw) != "package lib\n" {
				return 1, "check saw validation's edit"
			}
		}
		return 0, "ok"
	})
	var lines publishLines
	if code := publishSteps(project, "", "origin", &lines); code != 0 || validated == "" || checked == validated {
		t.Fatalf("Checkout7: check ran over validation's checkout: %d %v (%s, %s)", code, lines.lines, validated, checked)
	}
}

// Batch round 34, operator Prefix7: in a project below its repository's
// top, the index commit's changes are compared as the project's paths.
func TestANestedProjectCommitsItsIndex(t *testing.T) {
	project, remote := publishFixture(t, true, func(name, dir, p string) (int, string) {
		if name == "index" {
			os.WriteFile(filepath.Join(p, ".pose/indexes/spec-graph.json"), []byte("{\"n\":2}\n"), 0o644)
		}
		return 0, "ok"
	})
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("Prefix7: the nested index commit was refused: %v", lines.lines)
	}
	if out, err := exec.Command("git", "-C", remote, "show", "main:proj/.pose/indexes/spec-graph.json").Output(); err != nil || string(out) != "{\"n\":2}\n" {
		t.Fatalf("Prefix7: the index commit was not pushed: %v %q", err, out)
	}
}

// Batch round 34, operator Lane7: a lane of a project below its
// repository's top publishes that project in the publishing checkout.
func TestALaneOfANestedProjectPublishesTheProject(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", top}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	if err := os.MkdirAll(filepath.Join(top, "proj", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(t.TempDir(), "main")
	got, err := publishingProject(filepath.Join(top, "proj", "sub"), main)
	if err != nil || got != filepath.Join(main, "proj", "sub") {
		t.Fatalf("Lane7: the nested project publishes at %q (%v)", got, err)
	}
	if got, err := publishingProject(top, main); err != nil || got != main {
		t.Fatalf("Lane7: a top-level project publishes at %q (%v)", got, err)
	}
}

// Batch round 34, operator Claim7: below the repository's top, a project
// file HEAD holds is modified, not created.
func TestANestedProjectFileIsClaimedAsModified(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, "proj", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, filepath.Join(top, "proj"), "lib/a.go", "package lib\n")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", top}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	if got := commitClaim(filepath.Join(top, "proj"), "lib/a.go"); got != "modified: lib/a.go" {
		t.Fatalf("Claim7: %q", got)
	}
}

// Batch round 37, operator Message10: an index commit whose commit-msg hook
// removed the attribution is refused before check and push.
func TestAnIndexCommitWithoutItsTrailerIsNotPushed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell hook")
	}
	checked := false
	project, remote := publishFixture(t, false, func(name, dir, p string) (int, string) {
		switch name {
		case "index":
			os.WriteFile(filepath.Join(p, ".pose/indexes/spec-graph.json"), []byte("{\"n\":2}\n"), 0o644)
		case "check":
			checked = true
		}
		return 0, "ok"
	})
	hook := filepath.Join(project, ".git", "hooks", "commit-msg")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nsed -i '/^POSE-Spec:/d' \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "lost its trailer") {
		t.Fatalf("Message10: an untrailed index commit was published: %d %v", code, lines.lines)
	}
	if checked {
		t.Fatal("Message10: check ran on an untrailed index commit")
	}
	if out, _ := exec.Command("git", "-C", remote, "rev-parse", "--verify", "-q", "refs/heads/main").Output(); len(out) != 0 {
		t.Fatalf("Message10: the untrailed commit was pushed: %s", out)
	}
}
