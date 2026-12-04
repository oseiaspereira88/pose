package pose

import (
	"fmt"
	"sort"
	"strings"
)

// A batch review checks each scope out at the batch head: the commit where the
// batch's one validation and index live, past the scope's own change-set head
// and through other specs' commits (spec
// pose-batch-review-checks-out-the-batch-head). The checkout is chosen per run,
// never sealed in the bundle: the bundle's identity is its content, and the
// verification of a scope matches sealed and prepared bundles by that content
// (D1).

// CheckoutBasisBatchHead names a run checked out at the batch head.
const CheckoutBasisBatchHead = "batch-head"

// ReviewBatchCommit is one commit between the subject head and the batch head
// that belongs to other specs.
type ReviewBatchCommit struct {
	Commit  string   `json:"commit"`
	Specs   []string `json:"specs,omitempty"`
	Subject string   `json:"subject"`
}

// batchHeadMaxCommits bounds what the brief lists; the run records the count.
const batchHeadMaxCommits = 400

// WithBatchHead returns a store whose review dispatch plans check out at the
// repository's HEAD when it descends from the bundle's checkout commit.
func (s Store) WithBatchHead() Store {
	s.batchHead = true
	return s
}

// batchHeadCheckout returns the batch head for bundle, the commits of other
// specs between the bundle's checkout commit and it, and the subject entries
// those commits changed. An empty commit means the batch head is the bundle's
// own checkout commit, and nothing changes.
func batchHeadCheckout(root string, bundle ReviewBundle) (string, []ReviewBatchCommit, []string, error) {
	base := bundle.CheckoutCommit()
	out, err := RawHistoryGit(root, "rev-parse", "--verify", "-q", "HEAD^{commit}").Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("pose: the batch head cannot be read: %w", err)
	}
	head := strings.TrimSpace(string(out))
	if head == "" || head == base {
		return "", nil, nil, nil
	}
	if RawHistoryGit(root, "merge-base", "--is-ancestor", base, head).Run() != nil {
		return "", nil, nil, fmt.Errorf("pose: the batch head %s does not descend from the bundle's checkout commit %s; seal the bundle again on this branch", head, base)
	}
	slug := strings.TrimPrefix(bundle.Payload.Scope.Ref, "spec:")
	raw, err := RawHistoryGit(root, "log", "--reverse", "--no-color", "--format=%H%x00%s%x00%B%x1e", base+".."+head).Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("pose: the commits up to the batch head cannot be read: %w", err)
	}
	commits := []ReviewBatchCommit{}
	for _, record := range strings.Split(string(raw), "\x1e") {
		record = strings.TrimLeft(record, "\n")
		parts := strings.SplitN(record, "\x00", 3)
		if len(parts) < 3 || parts[0] == "" {
			continue
		}
		specs := batchCommitSpecs(parts[2])
		own := false
		for _, s := range specs {
			if s == slug {
				own = true
			}
		}
		if own {
			continue
		}
		subject := parts[1]
		if len(subject) > 120 {
			subject = subject[:120]
		}
		commits = append(commits, ReviewBatchCommit{Commit: parts[0], Specs: specs, Subject: subject})
	}
	changed, err := RawHistoryGit(root, "-c", "diff.relative=false", "diff", "--name-only", "-z", "--no-renames", base, head, "--").Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("pose: the changes up to the batch head cannot be read: %w", err)
	}
	moved := map[string]bool{}
	for _, p := range strings.Split(string(changed), "\x00") {
		if p != "" {
			moved[p] = true
		}
	}
	touched := []string{}
	for _, e := range bundle.Payload.Subject.Entries {
		if p := reviewBundleEntryPath(e); moved[p] && !IsAdministrativePath(p) {
			touched = append(touched, p)
		}
	}
	sort.Strings(touched)
	return head, commits, uniqueSorted(touched), nil
}

// batchCommitSpecs reads the POSE-Spec lines of a commit message, the way the
// engine attributes change sets (line-wise, by prefix).
func batchCommitSpecs(message string) []string {
	specs := []string{}
	for _, line := range strings.Split(message, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "POSE-Spec:"); ok {
			for _, s := range strings.Split(rest, ",") {
				if s = strings.TrimSpace(s); s != "" {
					specs = append(specs, s)
				}
			}
		}
	}
	return uniqueSorted(specs)
}

// reviewBatchSection is the brief section of a run checked out at the batch
// head, derived from the run's recorded fields only, so a verifier sends
// itself the same bytes.
func reviewBatchSection(basis, checkout string, commits []ReviewBatchCommit, touched []string) string {
	if basis != CheckoutBasisBatchHead {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Batch head checkout\n\n")
	fmt.Fprintf(&b, "This review is part of a batch review. The checkout is the batch head %s, where the batch's validation and index live. It is past this scope's own change-set head, through commits of other specs. Review only this scope's subject entries and evidence; the other specs' changes are reviewed in their own runs.\n", checkout)
	if len(touched) > 0 {
		b.WriteString("\nThese subject entries were changed again by later commits; the checkout shows the later content, and the sealed subject is the change set's own content:\n\n")
		for _, p := range touched {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	if len(commits) > 0 {
		fmt.Fprintf(&b, "\nCommits of other specs between this scope's head and the checkout (%d):\n\n", len(commits))
		shown := commits
		if len(shown) > batchHeadMaxCommits {
			shown = shown[:batchHeadMaxCommits]
		}
		for _, c := range shown {
			specs := "no spec"
			if len(c.Specs) > 0 {
				specs = strings.Join(c.Specs, ", ")
			}
			short := c.Commit
			if len(short) > 12 {
				short = short[:12]
			}
			fmt.Fprintf(&b, "- %s (%s) %s\n", short, specs, c.Subject)
		}
		if len(commits) > len(shown) {
			fmt.Fprintf(&b, "- ... and %d more\n", len(commits)-len(shown))
		}
	}
	return b.String()
}

// runCheckoutMatches reports whether a run's checkout commit is one its bundle
// allows: the bundle's checkout commit, or, for a batch-head run, a
// descendant of it.
func runCheckoutMatches(root string, bundle ReviewBundle, sealedCommit, basis string) bool {
	if sealedCommit == bundle.CheckoutCommit() {
		return true
	}
	if basis != CheckoutBasisBatchHead || sealedCommit == "" {
		return false
	}
	return RawHistoryGit(root, "merge-base", "--is-ancestor", bundle.CheckoutCommit(), sealedCommit).Run() == nil
}

// materialEntriesFor is materialEntriesAt for the commit a run checks out: at
// a batch head, the entries later commits changed are left out of the
// comparison too, and the brief names them.
func materialEntriesFor(root string, bundle ReviewBundle, commit, basis string) []ReviewBundleSubjectEntry {
	entries := materialEntriesAt(root, bundle)
	if basis != CheckoutBasisBatchHead || commit == bundle.CheckoutCommit() {
		return entries
	}
	raw, err := RawHistoryGit(root, "-c", "diff.relative=false", "diff", "--name-only", "-z", "--no-renames", bundle.CheckoutCommit(), commit, "--").Output()
	if err != nil {
		return entries
	}
	moved := map[string]bool{}
	for _, p := range strings.Split(string(raw), "\x00") {
		if p != "" {
			moved[p] = true
		}
	}
	out := make([]ReviewBundleSubjectEntry, 0, len(entries))
	for _, e := range entries {
		if !moved[reviewBundleEntryPath(e)] {
			out = append(out, e)
		}
	}
	return out
}
