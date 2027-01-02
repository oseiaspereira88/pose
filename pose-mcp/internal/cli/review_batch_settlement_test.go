package cli

import (
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func TestSerialGroupCommitsBeforeFirstClose(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, "pose-mcp/alpha_more.go", "package posemcp\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-qm", "alpha", "-m", "POSE-Spec: alpha")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatal(out)
	}
	b := doc.Batch
	wt := b.Worktree
	if len(b.Groups) == 2 {
		g := b.Groups[0].Name
		b.Groups = []reviewBatchGroup{{Name: g, Members: []string{"alpha", "beta"}}}
		b.scope("beta").Group = g
		b.scope("alpha").Group = g
		if err := saveBatch(root, &b); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.Groups) != 1 || len(b.Groups[0].Members) != 2 {
		t.Fatalf("fixture groups: %+v", b.Groups)
	}
	var attempts []string
	batchCloseHeld = func(slug string) string {
		attempts = append(attempts, slug)
		log := groupGit(t, wt, "log", "-3", "--format=%s")
		if !strings.Contains(log, "spec:alpha") || !strings.Contains(log, "spec:beta") || groupGit(t, wt, "status", "--porcelain") != "" {
			t.Fatalf("premature close %s: %s", slug, log)
		}
		return "held by fixture"
	}
	t.Cleanup(func() { batchCloseHeld = nil })
	_, _, out = runBatch(t, root, "run", "--agent", "approver", "--parallel", "1")
	if len(attempts) < 2 {
		t.Fatal(out)
	}
}

func TestTruncatedGroupUsesItsLedger(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{Scopes: []reviewBatchScope{{Slug: "a", Bundle: "one"}, {Slug: "b"}}}
	ledger := []posemodel.ReviewRun{{Scope: "spec:a", Group: "g", BundleID: "one", RunID: "first"}, {Scope: "spec:b", Group: "other", RunID: "second"}}
	pending := []string{"a", "b"}
	doc := recoverGroupDispatch(ledger, b, "g", pending)
	if len(doc.Members) != 1 || doc.Members[0].Result.Run != "first" {
		t.Fatal(doc)
	}
	out := "{" + strings.Repeat(" ", batchStepOutputLimit-1)
	if stop, err := dispatchOutcomeReachedLimit(t.TempDir(), out, pending, time.Now()); !stop || err == nil {
		t.Fatalf("admission after truncation: %v %v", stop, err)
	}
}

func TestHeldApprovalNamesDependencyFix(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{{Slug: "alpha", State: batchChangesRequested, Blockers: []string{"wrong size"}}, {Slug: "beta", State: batchApproved, Reason: "approved; the close waits for its dependencies: spec:alpha; a later run closes it once they are done"}}}
	if got := batchNextAction(b); !strings.Contains(got, "alpha") || !strings.Contains(got, "wrong size") || strings.Contains(got, "batch run") {
		t.Fatal(got)
	}
}
