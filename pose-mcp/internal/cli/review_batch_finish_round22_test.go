package cli

import (
	"strings"
	"testing"
)

// Batch round 22, L409 and L410: finish, with or without the worktree,
// refuses follow-ups that have no decision or that could not be read,
// unless told to abandon them.
func TestFinishHoldsTheTriageGate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		gone   bool
		mutate func(s *reviewBatchScope)
	}{
		{"undecided, worktree gone", true, func(s *reviewBatchScope) { s.Triage = []batchFollowUp{{ID: "F1", Text: "t"}} }},
		{"unread follow-ups", false, func(s *reviewBatchScope) { s.State, s.FollowUpsUnknown = batchFailed, true }},
		// Batch round 27, N903: a batch an earlier engine recorded holds
		// its follow-ups as FollowUps only, with no Triage; the gate holds
		// it too, through the public commands.
		{"legacy follow-ups only", false, func(s *reviewBatchScope) { s.Triage, s.FollowUps = nil, []string{"F1 legacy follow-up"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			b, err := loadOpenBatch(root)
			if err != nil || b == nil {
				t.Fatal(b, err)
			}
			s := b.scope("beta")
			s.State = batchFailed
			tc.mutate(s)
			if err := saveBatch(root, b); err != nil {
				t.Fatal(err)
			}
			if tc.name == "legacy follow-ups only" {
				for _, verb := range []string{"status", "run"} {
					_, doc, out := runBatch(t, root, verb)
					if !strings.Contains(doc.NextAction, "recorded before triage") || !strings.Contains(doc.NextAction, "batch run") || strings.Contains(doc.NextAction, "batch finish") {
						t.Fatalf("%s: %s", verb, out)
					}
				}
			}
			if tc.gone {
				groupGit(t, root, "merge", "-q", "--no-edit", b.Branch)
				groupGit(t, root, "worktree", "remove", "--force", b.Worktree)
			}
			code, doc, _ := runBatch(t, root, "finish")
			if code == 0 || !strings.Contains(doc.Error, "have no decision") {
				t.Fatalf("the triage gate did not hold: %d %s", code, doc.Error)
			}
			if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
				t.Fatalf("--abandon did not give them up: %s", out)
			}
		})
	}
}

// Batch round 23, N502: a member whose follow-ups could not be read is never
// told every follow-up has a decision.
func TestUnknownFollowUpsAreTheNextAction(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Origin: "main", Groups: []reviewBatchGroup{{Name: "g", Done: true}}, Scopes: []reviewBatchScope{{Slug: "beta", State: batchFailed, FollowUpsUnknown: true}}}
	got := batchNextAction(b)
	if strings.Contains(got, "every follow-up has a decision") || !strings.Contains(got, "beta") || !strings.Contains(got, "--abandon") {
		t.Fatalf("N502: %s", got)
	}
}

// Batch round 23, N406: the reindex after a close commits the index's
// outputs only, never a path the close left uncommitted.
func TestTheReindexAfterACloseCommitsOnlyTheIndex(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	before := groupGit(t, root, "rev-parse", "HEAD")
	writeCloseoutCLIFile(t, root, "left-by-the-close.md", "left\n")
	msg := reindexAfterClose(root, "beta")
	if after := groupGit(t, root, "rev-parse", "HEAD"); after != before || !strings.Contains(msg, "left-by-the-close.md") {
		t.Fatalf("N406: the reindex swept a path the close left: %q (%s -> %s)", msg, before, after)
	}
}

// Batch round 28, Close9ReindexLease: what lands in the index directory
// between the reindex and its commit, outside the generation the reindex
// produced, is not committed under the closed spec's trailer.
func TestTheReindexCommitsOnlyTheGenerationItProduced(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/gamma/spec.md", "---\nslug: gamma\nstatus: draft\ncreated_at: 2026-12-11\ncompleted_at:\n---\n\n# Spec: gamma\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "gamma", "-m", "POSE-Spec: gamma")
	before := groupGit(t, root, "rev-parse", "HEAD")
	defer func(old func(string)) { batchAfterIndexStep = old }(batchAfterIndexStep)
	batchAfterIndexStep = func(wt string) {
		writeCloseoutCLIFile(t, wt, ".pose/indexes/foreign-publication.json", "{}\n")
	}
	msg := reindexAfterClose(root, "beta")
	if after := groupGit(t, root, "rev-parse", "HEAD"); after != before || !strings.Contains(msg, "foreign-publication.json") {
		t.Fatalf("Close9ReindexLease: a path outside the produced generation was committed: %q (%s -> %s)", msg, before, after)
	}
	batchAfterIndexStep = func(string) {}
	// Without another publication, the generation the reindex produced is
	// committed.
	root = batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/gamma/spec.md", "---\nslug: gamma\nstatus: draft\ncreated_at: 2026-12-11\ncompleted_at:\n---\n\n# Spec: gamma\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "gamma", "-m", "POSE-Spec: gamma")
	before = groupGit(t, root, "rev-parse", "HEAD")
	if msg := reindexAfterClose(root, "beta"); msg != "" {
		t.Fatalf("the produced generation was not committed: %s", msg)
	}
	if after := groupGit(t, root, "rev-parse", "HEAD"); after == before {
		t.Fatal("the produced generation was not committed")
	}
}
