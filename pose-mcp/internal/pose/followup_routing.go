package pose

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// FollowupRoute describes the recorded destination without changing it.
type FollowupRoute struct {
	Disposition  string   `json:"disposition"`
	Target       string   `json:"target"`
	Chain        []string `json:"chain,omitempty"`
	Reason       string   `json:"reason"`
	DecisionRefs []string `json:"decision_refs,omitempty"`
	Incomplete   bool     `json:"incomplete,omitempty"`
	Candidate    bool     `json:"candidate"`
}

type routeSpec struct {
	decisions []string
	status    string
	evidence  map[string]string
}
type routeIndex struct {
	tests      map[string]bool
	specs      map[string]routeSpec
	successors map[string][]string
}

var routeDecisionHeading = regexp.MustCompile(`(?m)^### Decision (D[0-9]+)\s*$`)

func (idx *routeIndex) add(slug, status, previous, body string) {
	if idx.specs == nil {
		idx.specs = make(map[string]routeSpec)
		idx.successors = make(map[string][]string)
	}
	if _, ok := idx.specs[slug]; ok {
		status = "ambiguous"
	}
	target := routeSpec{status: status, evidence: routeEvidence(body)}
	if status == "abandoned" {
		for _, match := range routeDecisionHeading.FindAllStringSubmatch(body, -1) {
			target.decisions = append(target.decisions, "spec:"+slug+"#"+match[1])
		}
	}
	idx.specs[slug] = target
	if previous != "" {
		idx.successors[previous] = append(idx.successors[previous], slug)
	}
}

// A positive control requires the qualified source and evidence in the same
// declaration. This is an anchor for human verification, never adjudication.
func routeEvidence(body string) map[string]string {
	if !strings.Contains(body, "### Follow-up evidence") {
		return nil
	}
	src := []byte(body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	ids := map[string]string{}
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 3 || string(h.Lines().Value(src)) != "Follow-up evidence" {
			continue
		}
		list, ok := n.NextSibling().(*ast.List)
		if !ok || list.Marker != '-' {
			continue
		}
		for li := list.FirstChild(); li != nil; li = li.NextSibling() {
			b := li.FirstChild()
			if b == nil || (b.Kind() != ast.KindTextBlock && b.Kind() != ast.KindParagraph) || b.NextSibling() != nil || b.Lines().Len() != 1 {
				continue
			}
			fields := strings.Fields(string(b.Lines().Value(src)))
			if len(fields) == 3 && fields[0] == "addresses:" && strings.HasPrefix(fields[1], "spec:") && followupTestName.FindString(fields[2]) == fields[2] {
				if _, exists := ids[fields[1]]; exists {
					ids[fields[1]] = ""
				} else {
					ids[fields[1]] = fields[2]
				}
			}
		}
	}
	return ids
}

const maxFollowupRoute = 16

func (idx routeIndex) resolve(item SpecFollowup) *FollowupRoute {
	switch item.RawDisposition {
	case "spawned", "covered", "duplicate":
	default:
		return nil
	}
	r := &FollowupRoute{Target: item.Target, Disposition: item.RawDisposition, Candidate: true}
	slug := strings.TrimPrefix(item.Target, "spec:")
	seen := map[string]bool{}
	for len(r.Chain) < maxFollowupRoute {
		if ValidateSlug(slug) != nil {
			r.Reason = "missing or invalid destination"
			return r
		}
		if slug == item.Spec {
			r.Reason = "route returns to its origin"
			return r
		}
		if seen[slug] {
			r.Reason = "successor cycle"
			return r
		}
		seen[slug] = true
		r.Chain = append(r.Chain, slug)
		sp, exists := idx.specs[slug]
		if !exists {
			r.Reason = "destination missing or unreadable"
			return r
		}
		switch sp.status {
		case "superseded":
			next := idx.successors[slug]
			if len(next) != 1 {
				r.Reason = "missing or conflicting successors"
				return r
			}
			slug = next[0]
			continue
		case "done":
			r.Reason = "done without material evidence for this intent"
			if test := sp.evidence[item.TrackedID]; item.TrackedID != "" && test != "" {
				r.Reason = "explicit intent but missing test " + test
				if idx.tests[test] {
					r.Reason = "explicit intent and test " + test + " present; verify adequacy"
					r.Candidate = false
				}
			}
		case "abandoned":
			r.Reason = "destination abandoned"
			r.DecisionRefs = sp.decisions
			if len(sp.decisions) > 0 {
				r.Reason += "; inspect " + strings.Join(sp.decisions, ", ")
			}
		case "draft", "in-progress":
			r.Reason = "destination " + sp.status
			r.Candidate = false
		default:
			r.Reason = "ambiguous or unknown destination status"
		}
		if len(r.Chain) > 1 {
			r.Candidate = true
			r.Reason += "; succession does not establish equivalence"
		}
		return r
	}
	r.Incomplete = true
	r.Reason = "successor depth limit"
	return r
}
