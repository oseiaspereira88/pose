package pose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A range past the bound is recorded, not refused: only the other specs'
// commits that changed the subject entries, the newest up to the bound,
// with the size of the range (decision of 2026-12-14, amending D4).
func TestARangePastTheBoundRecordsTheSubjectsCommits(t *testing.T) {
	old := batchHeadMaxRange
	batchHeadMaxRange = 3
	defer func() { batchHeadMaxRange = old }()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(path, content, msg string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-q", "-m", msg)
	}
	git("init", "-q")
	git("config", "user.name", "Dev")
	git("config", "user.email", "dev@example.invalid")
	commit("[a].go", "sealed\n", "subject\n\nPOSE-Spec: mine")
	base := git("rev-parse", "HEAD")
	for i := 0; i < 5; i++ {
		commit("other.go", strconv.Itoa(i), "other "+strconv.Itoa(i)+"\n\nPOSE-Spec: theirs")
	}
	commit("[a].go", "later\n", "touch the subject\n\nPOSE-Spec: theirs")
	commit("a.go", "x", "a pattern's match\n\nPOSE-Spec: theirs")
	head := git("rev-parse", "HEAD")
	bundle := ReviewBundle{}
	bundle.Payload.Scope.Ref = "spec:mine"
	bundle.Payload.Subject.Head = base
	bundle.Payload.Subject.Entries = []ReviewBundleSubjectEntry{{Action: "created", Path: "[a].go", Class: "source", Digest: digestBytes([]byte("sealed\n"))}}
	plan, err := batchHeadCheckout(&batchHeadSelection{ctx: context.Background(), commit: head}, root, bundle)
	if err != nil {
		t.Fatalf("a range past the bound was refused: %v", err)
	}
	if plan.cutRange != 7 {
		t.Fatalf("the range size is %d, want 7", plan.cutRange)
	}
	if len(plan.commits) != 1 || plan.commits[0].Subject != "touch the subject" {
		t.Fatalf("the recorded commits are %+v, want only the one that changed the subject entry", plan.commits)
	}
	if len(plan.touched) != 1 || plan.touched[0] != "[a].go" {
		t.Fatalf("touched: %v", plan.touched)
	}
	section := reviewBatchSection(CheckoutBasisBatchHead, head, plan.commits, plan.touched, plan.cutRange)
	if !strings.Contains(section, `"commits_in_range":7`) || !strings.Contains(section, "only the other specs' commits that changed") {
		t.Fatalf("the brief does not say the cut:\n%s", section)
	}
	batchHeadMaxRange = 100
	whole, err := batchHeadCheckout(&batchHeadSelection{ctx: context.Background(), commit: head}, root, bundle)
	if err != nil || whole.cutRange != 0 || len(whole.commits) != 7 {
		t.Fatalf("a range within the bound is not recorded whole: %+v %v", whole, err)
	}
	if strings.Contains(reviewBatchSection(CheckoutBasisBatchHead, head, whole.commits, whole.touched, 0), "commits_in_range") {
		t.Fatal("a whole range's brief line changed")
	}
}

// Batch round 41, relocation-journal preflight: an entry another spec
// deleted before the bundle's checkout commit is shown gone, not refused;
// one absent only at the head with other content at the base still is.
func TestAnEntryDeletedBeforeTheCheckoutIsShownGone(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.name", "Dev")
	git("config", "user.email", "dev@example.invalid")
	os.WriteFile(filepath.Join(root, "gone.go"), []byte("sealed\n"), 0o644)
	os.WriteFile(filepath.Join(root, "kept.go"), []byte("other\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "mine\n\nPOSE-Spec: mine")
	git("rm", "-q", "gone.go")
	git("commit", "-q", "-m", "supersede\n\nPOSE-Spec: theirs")
	base := git("rev-parse", "HEAD")
	bundle := ReviewBundle{}
	bundle.Payload.Scope.Ref = "spec:mine"
	bundle.Payload.Subject.Head = base
	bundle.Payload.Subject.Entries = []ReviewBundleSubjectEntry{{Action: "modified", Path: "gone.go", Class: "implementation", Digest: digestBytes([]byte("sealed\n"))}}
	plan, err := batchHeadCheckout(&batchHeadSelection{ctx: context.Background(), commit: base}, root, bundle)
	if err != nil || len(plan.touched) != 1 || plan.touched[0] != "gone.go" {
		t.Fatalf("an entry deleted before the checkout was not shown gone: %+v %v", plan, err)
	}
	bundle.Payload.Subject.Entries[0].Path = "kept.go"
	if _, err := batchHeadCheckout(&batchHeadSelection{ctx: context.Background(), commit: base}, root, bundle); err == nil {
		t.Fatal("an entry with other content at the checkout was accepted")
	}
}
