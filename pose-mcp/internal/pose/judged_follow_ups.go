package pose

import (
	"fmt"
	"regexp"
	"strings"
)

// ReviewJudgedFollowUp is an open follow-up of the scope's spec that says
// why it waits: the brief lists it so a reviewer does not report it again
// without disputing its reason (spec pose-review-brief-lists-judged-follow-ups
// R1).
type ReviewJudgedFollowUp struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Spec names the spec that recorded the follow-up when the scope holds
	// more than one; the id is then qualified as <spec>#J<N>.
	Spec string `json:"spec,omitempty"`
}

// judgedFollowUpReasonRE finds the words that say why a follow-up waits.
var judgedFollowUpReasonRE = regexp.MustCompile(`(?i)\b(?:waits (?:because|with|for)|espera (?:porque|com))\b`)

// judgedFollowUpOwnershipRE is the trailing ownership group of a follow-up.
var judgedFollowUpOwnershipRE = regexp.MustCompile(`\s*\(owner:[^)]*\)\s*$`)

// judgedFollowUpMaxText bounds the text of one listed follow-up.
const judgedFollowUpMaxText = 1200

// ParseJudgedFollowUps reads the open follow-ups of a spec body's
// `### Follow-ups` section that say why they wait, numbered J1, J2, … in
// the order they are written.
func ParseJudgedFollowUps(body string) []ReviewJudgedFollowUp {
	var out []ReviewJudgedFollowUp
	in := false
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.HasPrefix(line, "#") {
			in = strings.TrimSpace(line) == "### Follow-ups"
			continue
		}
		if !in {
			continue
		}
		text, ok := strings.CutPrefix(strings.TrimSpace(line), "- [open] ")
		if !ok {
			continue
		}
		text = strings.TrimSpace(judgedFollowUpOwnershipRE.ReplaceAllString(text, ""))
		if !judgedFollowUpReasonRE.MatchString(text) {
			continue
		}
		if len(text) > judgedFollowUpMaxText {
			cut := judgedFollowUpMaxText
			for cut > 0 && !utf8RuneStart(text[cut]) {
				cut--
			}
			text = text[:cut] + "…"
		}
		out = append(out, ReviewJudgedFollowUp{ID: fmt.Sprintf("J%d", len(out)+1), Text: text})
	}
	return out
}


// judgedFollowUpsOf collects the judged follow-ups of the scope's specs,
// qualifying each id by its spec when there is more than one.
func (s Store) judgedFollowUpsOf(scope ScopeRef) []ReviewJudgedFollowUp {
	specs, err := s.reviewScopeSpecs(scope)
	if err != nil {
		return nil
	}
	var out []ReviewJudgedFollowUp
	for _, spec := range specs {
		for _, f := range ParseJudgedFollowUps(spec.Body) {
			if len(specs) > 1 {
				f.ID, f.Spec = spec.Slug+"#"+f.ID, spec.Slug
			}
			out = append(out, f)
		}
	}
	return out
}
