package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-operator-scripts-become-verbs R6 to R8: a fix lane opens up to
// date beside the publishing checkout, commits under a spec (a closed one
// takes no trailer), and publishes through the checkout only while no batch
// runs there.
func TestAFixLaneCommitsAndPublishesBesideABatch(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	// The remote moves on before the lane opens: start brings it in.
	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "clone", "-q", "-b", "main", remote, other).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	os.WriteFile(filepath.Join(other, "lib/up.go"), []byte("package lib\n"), 0o644)
	upstream := func(name string) {
		t.Helper()
		os.WriteFile(filepath.Join(other, "lib", name), []byte("package lib\n"), 0o644)
		for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=o", "-c", "user.email=o@o", "commit", "-qm", "upstream " + name}, {"push", "-q", "origin", "HEAD:main"}} {
			if out, err := exec.Command("git", append([]string{"-C", other}, args...)...).CombinedOutput(); err != nil {
				t.Fatal(args, err, string(out))
			}
		}
	}
	upstream("up.go")
	var lines publishLines
	if code := fixesStart(root, "fixes", "origin", &lines); code != 0 {
		t.Fatalf("start: %v", lines.lines)
	}
	lane := fixesLanePath(root, "fixes")
	if !strings.Contains(strings.Join(lines.lines, "\n"), "fixes.worktree="+lane) {
		t.Fatalf("start: %v", lines.lines)
	}
	if _, err := os.Stat(filepath.Join(lane, "lib/up.go")); err != nil {
		t.Fatal("the lane does not hold the remote's main")
	}
	if laneOf(lane) != "fixes" || laneOf(root) != "" {
		t.Fatal("the lane is not told from the checkout")
	}
	// A second start resumes the lane and brings the remote's main in again.
	upstream("up2.go")
	if code := fixesStart(root, "fixes", "origin", &publishLines{}); code != 0 {
		t.Fatal("start does not resume the lane")
	}
	if _, err := os.Stat(filepath.Join(lane, "lib/up2.go")); err != nil {
		t.Fatal("a resumed lane is not brought up to date")
	}
	// Batch round 33, N12: the remote's main is fetched into a ref of the
	// operation, never through FETCH_HEAD, and the ref is gone afterwards.
	for _, dir := range []string{root, lane} {
		if out, _ := exec.Command("git", "-C", dir, "for-each-ref", "refs/pose/fetch/").Output(); strings.TrimSpace(string(out)) != "" {
			t.Fatalf("N12: the operation's fetch ref stayed in %s: %s", dir, out)
		}
	}
	if gitDir, err := exec.Command("git", "-C", root, "rev-parse", "--git-common-dir").Output(); err == nil {
		common := strings.TrimSpace(string(gitDir))
		if !filepath.IsAbs(common) {
			common = filepath.Join(root, common)
		}
		if _, err := os.Stat(filepath.Join(common, "FETCH_HEAD")); err == nil {
			t.Fatal("N12: the fetch wrote FETCH_HEAD")
		}
	}
	// A closed spec takes the commit with none of its trailer.
	os.WriteFile(filepath.Join(lane, "lib/old.go"), []byte("package lib // fixed\n"), 0o644)
	var cl captureLines
	if code := fixesCommit(lane, lane, []string{"--spec", "gamma", "-m", "fix: old", "lib/old.go"}, &cl, os.Stderr); code != 0 {
		t.Fatalf("closed commit: %v", cl.lines)
	}
	msg, _ := exec.Command("git", "-C", lane, "log", "-1", "--format=%B").Output()
	if strings.Contains(string(msg), "POSE-Spec") || strings.TrimSpace(string(msg)) != "fix: old" {
		t.Fatalf("a closed spec's trailer: %q", msg)
	}
	if spec, _ := os.ReadFile(filepath.Join(lane, ".pose/specs/gamma.md")); strings.Contains(string(spec), "Execution log") {
		t.Fatal("a closed spec was edited")
	}
	// An open spec takes the trailer, as pose commit does.
	os.WriteFile(filepath.Join(lane, "lib/a.go"), []byte("package lib // fixed\n"), 0o644)
	if code := fixesCommit(lane, lane, []string{"--spec", "alpha", "-m", "fix: a", "lib/a.go"}, &cl, os.Stderr); code != 0 {
		t.Fatalf("open commit: %v", cl.lines)
	}
	if msg, _ := exec.Command("git", "-C", lane, "log", "-1", "--format=%B").Output(); !strings.Contains(string(msg), "\n\nPOSE-Spec: alpha") {
		t.Fatalf("the open spec's trailer: %q", msg)
	}
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // in the checkout\n"), 0o644)
	if code := fixesCommit(root, root, []string{"--spec", "alpha", "-m", "x", "lib/a.go"}, &cl, os.Stderr); code == 0 {
		t.Fatal("a commit outside a lane was taken")
	}
	// While a batch runs in the checkout, publish leaves it untouched.
	git("restore", "lib/a.go")
	before, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open", Running: []string{"g1"}}); err != nil {
		t.Fatal(err)
	}
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	var ran []string
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		ran = append(ran, args[0])
		return 0, "ok"
	}
	lines = publishLines{}
	if code := fixesPublish(lane, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "batch b1 is running groups g1") || len(ran) != 0 {
		t.Fatalf("publish during a batch: %v %v", lines.lines, ran)
	}
	if after, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output(); string(after) != string(before) {
		t.Fatal("the checkout moved while a batch ran")
	}
	// Once the batch ends, the checkout fast-forwards and publishes, with
	// what the remote took meanwhile.
	upstream("up3.go")
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "finished"}); err != nil {
		t.Fatal(err)
	}
	// The batch lock is held while the publication's steps run: a batch
	// command cannot start between the check and the push (batch round 28,
	// F02).
	lockedDuring := ""
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		ran = append(ran, args[0])
		if args[0] == "validate" {
			if release, err := lockBatches(root); err == nil {
				release()
				lockedDuring = "free"
			} else {
				lockedDuring = "held"
			}
		}
		return 0, "ok"
	}
	lines = publishLines{}
	if code := fixesPublish(lane, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("publish: %v", lines.lines)
	}
	if lockedDuring != "held" {
		t.Fatalf("F02: the batch lock was %q while the publication validated", lockedDuring)
	}
	laneHead, _ := exec.Command("git", "-C", lane, "rev-parse", "HEAD").Output()
	pushed, _ := exec.Command("git", "-C", remote, "rev-parse", "main").Output()
	mainHead, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if _, err := os.Stat(filepath.Join(root, "lib/up3.go")); err != nil {
		t.Fatal("the lane did not take the remote's main before publishing")
	}
	if string(mainHead) != string(laneHead) || string(pushed) != string(laneHead) || strings.Join(ran, ",") != "validate,lint-spec,index,check" {
		t.Fatalf("publish: %s %s %s %v", mainHead, laneHead, pushed, ran)
	}
	// Batch round 30, N18: a local branch named like the remote-tracking
	// shorthand does not stand in for the remote's main.
	exec.Command("git", "-C", lane, "branch", "-f", "origin/main", "HEAD~1").Run()
	if out, err := exec.Command("git", "-C", other, "pull", "-q", "--no-rebase", "origin", "main").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	upstream("up4.go")
	ran, lines = nil, publishLines{}
	if code := fixesPublish(lane, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("N18 publish: %v", lines.lines)
	}
	if _, err := os.Stat(filepath.Join(root, "lib/up4.go")); err != nil {
		t.Fatal("N18: a local origin/main branch shadowed the remote's main")
	}
	pushed, _ = exec.Command("git", "-C", remote, "rev-parse", "main").Output()
	// Batch round 30, N8: a publishing checkout already ahead of the lane
	// is not published with its extra commits.
	os.WriteFile(filepath.Join(root, "lib/ahead.go"), []byte("package lib\n"), 0o644)
	git("add", "lib/ahead.go")
	git("commit", "-q", "-m", "ahead of the lane")
	ran, lines = nil, publishLines{}
	if code := fixesPublish(lane, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "not at the lane's tip") || len(ran) != 0 {
		t.Fatalf("N8: an ahead checkout was published: %v %v", lines.lines, ran)
	}
	if again, _ := exec.Command("git", "-C", remote, "rev-parse", "main").Output(); string(again) != string(pushed) {
		t.Fatal("N8: the remote took the checkout's extra commit")
	}
	// Batch round 30, N17: the publishing checkout on a lane-named branch is
	// not a lane.
	git("checkout", "-q", "-b", fixesBranchPrefix+"primary")
	ran, lines = nil, publishLines{}
	if code := fixesPublish(root, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "not a fix lane worktree") {
		t.Fatalf("N17: the publishing checkout passed as a lane: %v", lines.lines)
	}
}

type captureLines struct{ lines []string }

func (c *captureLines) ContractLine(s string) { c.lines = append(c.lines, s) }
func (c *captureLines) Failure(s string)      { c.lines = append(c.lines, "FAIL "+s) }
func (c *captureLines) Hint(s string)         { c.lines = append(c.lines, "HINT "+s) }
