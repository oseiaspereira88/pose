package pose

import (
	"os"
	"os/exec"
	"path/filepath"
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
	if got := administrativeCheckoutHead(root, subject); got != "" {
		t.Fatalf("no commit after the subject: %q", got)
	}
	write(".pose/indexes/delivery-integrity.json")
	git("add", "-A")
	git("commit", "-q", "-m", "index")
	if got := administrativeCheckoutHead(root, subject); got != head() {
		t.Fatalf("an index commit after the subject: %q, want %s", got, head())
	}
	write("src/b.go")
	git("add", "-A")
	git("commit", "-q", "-m", "b")
	if got := administrativeCheckoutHead(root, subject); got != "" {
		t.Fatalf("a material change after the subject moved the checkout head: %q", got)
	}
	b := ReviewBundle{}
	b.Payload.Subject.Head = subject
	b.Payload.Subject.CheckoutHead = "c"
	b.Payload.Subject.Entries = []ReviewBundleSubjectEntry{{Path: "src/a.go"}, {Path: ".pose/indexes/delivery-integrity.json"}}
	if got := materialEntriesAt(b); len(got) != 1 || got[0].Path != "src/a.go" || b.CheckoutCommit() != "c" {
		t.Fatalf("entries at the checkout head: %+v", got)
	}
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
