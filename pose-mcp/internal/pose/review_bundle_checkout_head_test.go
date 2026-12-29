package pose

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-review-subject-includes-its-index R3: a material change after the
// subject head keeps today's head; only administrative records may follow it.
// The checkout commit leaves the administrative entries the later commits
// changed out of the materialization check.
func TestOnlyAdministrativeCommitsMoveTheCheckoutHead(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return string(out)
	}
	write := func(rel string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	head := func() string { return trimNL(git("rev-parse", "HEAD")) }
	git("init", "-q")
	write("src/a.go")
	git("add", "-A")
	git("commit", "-q", "-m", "a")
	subject := head()
	if got := administrativeCheckoutHead(root, subject, ScopeRef{Kind: "spec", Slug: "x"}, nil); got != "" {
		t.Fatalf("no commit after the subject: %q", got)
	}
	write(".pose/indexes/delivery-integrity.json")
	git("add", "-A")
	git("commit", "-q", "-m", "index")
	if got := administrativeCheckoutHead(root, subject, ScopeRef{Kind: "spec", Slug: "x"}, nil); got != head() {
		t.Fatalf("an index commit after the subject: %q, want %s", got, head())
	}
	write("src/b.go")
	git("add", "-A")
	git("commit", "-q", "-m", "b")
	if got := administrativeCheckoutHead(root, subject, ScopeRef{Kind: "spec", Slug: "x"}, nil); got != "" {
		t.Fatalf("a material change after the subject moved the checkout head: %q", got)
	}
	scope := ScopeRef{Kind: "spec", Slug: "x"}
	// Review round 1, N1, N2: a link or a gitlink under an administrative
	// directory, and authored governance such as a review profile or the
	// module metadata, are material; a HEAD off the subject's line is not its
	// descendant.
	for _, c := range []struct {
		name string
		make func()
	}{
		{"a link", func() {
			if err := os.MkdirAll(filepath.Join(root, ".pose/results"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("/etc/hostname", filepath.Join(root, ".pose/results/x.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"a review profile", func() { write(".pose/review-profiles/p.json") }},
		// N8: a derived path outside the administrative list.
		{"a derived path outside the list", func() { write(".pose/capabilities/history.jsonl") }},
		{"the module metadata", func() { write(".pose/indexes/module-metadata.json") }},
	} {
		git("checkout", "-q", "-B", "case", subject)
		c.make()
		git("add", "-A")
		git("commit", "-q", "-m", c.name)
		if got := administrativeCheckoutHead(root, subject, scope, nil); got != "" {
			t.Fatalf("%s moved the checkout head: %q", c.name, got)
		}
	}
	// Review round 2, N7: a gitlink that .gitmodules says to ignore is still
	// seen when it changes after the subject head.
	git("checkout", "-q", "-B", "modules", subject)
	if err := os.WriteFile(filepath.Join(root, ".gitmodules"), []byte("[submodule \"mod\"]\n\tpath = mod\n\turl = ./mod\n\tignore = all\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".gitmodules")
	git("commit", "-q", "-m", "modules")
	withModules := head()
	write(".pose/indexes/delivery-integrity.json")
	git("add", ".pose/indexes/delivery-integrity.json")
	git("update-index", "--add", "--cacheinfo", "160000,"+subject+",mod")
	git("commit", "-q", "-m", "index and a hidden gitlink")
	if got := administrativeCheckoutHead(root, withModules, scope, nil); got != "" {
		t.Fatalf("a gitlink hidden by .gitmodules moved the checkout head: %q", got)
	}
	// N8: a link at the subject head replaced by a regular file is material
	// too (the old side's mode).
	git("checkout", "-q", "-B", "linked", subject)
	if err := os.MkdirAll(filepath.Join(root, ".pose/results"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", filepath.Join(root, ".pose/results/y.json")); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "link")
	linked := head()
	if err := os.Remove(filepath.Join(root, ".pose/results/y.json")); err != nil {
		t.Fatal(err)
	}
	write(".pose/results/y.json")
	git("add", "-A")
	git("commit", "-q", "-m", "regular")
	if _, ok := checkoutHeadChanges(root, linked, head(), scope, nil); ok {
		t.Fatal("a link replaced by a regular file was taken for a derived change")
	}
	git("checkout", "-q", "-B", "side", subject+"~0")
	write(".pose/indexes/delivery-integrity.json")
	git("add", "-A")
	git("commit", "-q", "-m", "index")
	index := head()
	git("checkout", "-q", "-B", "other", subject)
	write(".pose/indexes/spec-graph.json")
	git("add", "-A")
	git("commit", "-q", "-m", "other index")
	if _, ok := checkoutHeadChanges(root, index, head(), scope, nil); ok {
		t.Fatal("a commit off the subject's line was taken for its descendant")
	}
	// N3: only the entries the later commits changed leave the check.
	b := ReviewBundle{}
	b.Payload.Scope.Ref = "spec:x"
	b.Payload.Subject.Head = subject
	b.Payload.Subject.CheckoutHead = index
	b.Payload.Subject.Entries = []ReviewBundleSubjectEntry{{Path: "src/a.go"}, {Path: ".pose/indexes/delivery-integrity.json"}, {Path: ".pose/indexes/releases.json"}}
	got := materialEntriesAt(root, b)
	if len(got) != 2 || got[0].Path != "src/a.go" || got[1].Path != ".pose/indexes/releases.json" || b.CheckoutCommit() != index {
		t.Fatalf("entries at the checkout head: %+v", got)
	}
	if why := checkoutHeadRefusal(root, b); why != "" {
		t.Fatalf("a valid checkout head was refused: %s", why)
	}
	git("checkout", "-q", "-B", "edited", subject)
	write("src/extra.go")
	git("add", "-A")
	git("commit", "-q", "-m", "extra source")
	b.Payload.Subject.CheckoutHead = head()
	if why := checkoutHeadRefusal(root, b); why == "" {
		t.Fatal("an edited checkout head off the subject's line was used")
	}
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func TestAttentionCheckoutHeadIsAudited(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	runStateTestGit(t, root, "commit", "--allow-empty", "-qm", "first")
	v := &reviewOperationView{root: root, checkout: &checkoutObservation{}}
	first := v.checkout.commit(root)
	if first == "" || v.validate() != nil {
		t.Fatal("initial checkout unavailable")
	}
	runStateTestGit(t, root, "commit", "--allow-empty", "-qm", "second")
	if v.checkout.commit(root) != first || !errors.Is(v.validate(), ErrGovernanceReadViewChanged) {
		t.Fatal("moved HEAD accepted")
	}
	if fresh := new(checkoutObservation).commit(root); fresh == "" || fresh == first {
		t.Fatal("observation escaped its operation")
	}
}

func TestAttentionDiffOnlySharesVerifiedPairs(t *testing.T) {
	t.Parallel()
	o := new(checkoutObservation)
	calls := 0
	read := func() (string, bool) { calls++; return "diff", calls > 1 }
	key := checkoutPair{"a", strings.Repeat("a", 40), strings.Repeat("b", 40)}
	if _, ok := o.diff(key, read); ok {
		t.Fatal("failed read accepted")
	}
	for range 2 {
		if raw, ok := o.diff(key, read); !ok || raw != "diff" {
			t.Fatal(raw, ok)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	key.root = "b"
	o.diff(key, read)
	key.tip = "HEAD"
	o.diff(key, read)
	o.diff(key, read)
	if calls != 5 || len(o.diffs) != 2 {
		t.Fatal(calls, len(o.diffs))
	}
	key.tip = strings.Repeat("c", 40)
	o.retained = 8 << 20
	o.diff(key, read)
	if len(o.diffs) != 2 {
		t.Fatal("over budget")
	}
}
