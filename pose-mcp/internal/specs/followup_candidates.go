package specs

import (
	"regexp"
	"sort"

	"github.com/harne8/pose-mcp/internal/core"
)

// FollowupCandidate is an open follow-up the engine has a reason to bring to
// a person's attention for reconciliation (spec
// pose-followup-reconciliation-candidates). A candidate is never a
// disposition: a done target or an existing test suggests the item may be
// settled, it does not show the follow-up's intent was met.
type FollowupCandidate struct {
	Dimensions core.ResidualDimensions `json:"dimensions"`
	Route      *core.FollowupRoute     `json:"route,omitempty"`
	ResidualIdentity
	Spec     string   `json:"spec"`
	Ordinal  int      `json:"ordinal"`
	Text     string   `json:"text"`
	Kinds    []string `json:"kinds"`
	Evidence []string `json:"evidence"`
	Limits   string   `json:"limits"`
}

// Candidate kinds.
const (
	CandidateTargetTerminal  = "target-terminal"
	CandidateEvidencePresent = "evidence-present"
	CandidateOverdue         = "overdue"
)

var (
	followupSpecRef  = regexp.MustCompile("(?:spec:|`)([a-z0-9][a-z0-9-]{3,})`?")
	followupTestName = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]+`)
)

const FollowupCandidateLimits = "the engine matched names and dates only; whether the follow-up's intent is met needs a person's or an agent's judgment, and the disposition is written in the spec"

// FollowupCandidates are the unresolved items with a reconciliation reason:
// status is each spec's, tests the test names that exist.
func FollowupCandidates(items []Followup, status map[string]string, tests map[string]bool, today string) []FollowupCandidate {
	var out []FollowupCandidate
	for _, item := range items {
		if !item.Unresolved() && (item.Route == nil || !item.Route.Candidate) {
			continue
		}
		candidate := FollowupCandidate{Dimensions: item.Dimensions, ResidualIdentity: item.ResidualIdentity, Spec: item.Spec, Ordinal: item.Ordinal, Text: item.Text, Limits: FollowupCandidateLimits}
		if !item.Unresolved() {
			candidate.Route = item.Route
			candidate.Kinds = []string{"routing"}
			candidate.Evidence = []string{item.Target + " " + item.Route.Reason}
			out = append(out, candidate)
			continue
		}
		seen := map[string]bool{}
		for _, m := range followupSpecRef.FindAllStringSubmatch(item.Text, -1) {
			slug := m[1]
			if slug == item.Spec || seen[slug] {
				continue
			}
			seen[slug] = true
			if st, ok := status[slug]; ok && (st == "done" || st == "superseded" || st == "abandoned") {
				candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateTargetTerminal)
				candidate.Evidence = append(candidate.Evidence, "spec:"+slug+" is "+st)
			}
		}
		for _, name := range followupTestName.FindAllString(item.Text, -1) {
			if tests[name] {
				candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateEvidencePresent)
				candidate.Evidence = append(candidate.Evidence, "test:"+name+" exists")
			}
		}
		if ReviewOverdue(item.Review, today) {
			candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateOverdue)
			candidate.Evidence = append(candidate.Evidence, "review date "+item.Review+" passed")
		}
		if len(candidate.Kinds) > 0 {
			sort.Strings(candidate.Kinds)
			out = append(out, candidate)
		}
	}
	return out
}

func appendCandidateKind(values []string, value string) []string {
	for _, v := range values {
		if v == value {
			return values
		}
	}
	return append(values, value)
}
