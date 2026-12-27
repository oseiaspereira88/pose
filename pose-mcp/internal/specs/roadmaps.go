package specs

import (
	"regexp"
	"strings"
)

// Roadmap is the parsed view of a governed roadmap artifact
// (pose-roadmap-artifact): flat frontmatter + `## Milestone: <id>` body
// sections with flat bullets. Keep the parser in sync with
// the native CLI indexer.
type Roadmap struct {
	Slug      string   `json:"slug"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"created_at,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
	Consumes  []string `json:"consumes,omitempty"`
	// UnreviewedMilestones is the reason a roadmap gives for its reached milestones
	// standing without a review (ADR a-milestone-of-one-member-is-that-member).
	UnreviewedMilestones string `json:"-"`
	// ADRs is the raw `adrs:` declaration, `[adr:<file>.md, …]`, read by the
	// closeout review evaluator (spec pose-closeout-review-policy-by-cost-benefit).
	// Raw so that a malformed declaration is unknown, not absent.
	ADRs       string      `json:"-"`
	Milestones []Milestone `json:"milestones"`
	Path       string      `json:"path"`
	Body       string      `json:"body,omitempty"`
}

type Milestone struct {
	ID          string   `json:"id"`
	After       []string `json:"after,omitempty"`
	Consumes    []string `json:"consumes,omitempty"`
	TargetStart string   `json:"target_start,omitempty"`
	TargetDue   string   `json:"target_due,omitempty"`
	Specs       []string `json:"specs"`
	// ExitGate is the prose of the milestone's exit gate.
	ExitGate string `json:"-"`
}

var milestoneHeadingRE = regexp.MustCompile(`^##\s+Milestone:\s*(.+?)\s*$`)

func ParseRoadmap(raw []byte, path, slug string, includeBody bool) (*Roadmap, error) {
	fm, body := SplitFrontmatter(string(raw))
	rm := &Roadmap{Slug: slug, Path: path, Milestones: []Milestone{}}
	for key, value := range fm {
		switch key {
		case "slug":
			if value != "" {
				rm.Slug = value
			}
		case "status":
			rm.Status = value
		case "created_at":
			rm.CreatedAt = value
		case "depends_on":
			rm.DependsOn = ParseInlineList(value)
		case "consumes":
			rm.Consumes = ParseInlineList(value)
		case "unreviewed_milestones":
			rm.UnreviewedMilestones = cleanValue(value)
		case "adrs":
			rm.ADRs = strings.TrimSpace(value)
		}
	}
	var current *Milestone
	inGate := false
	for _, line := range strings.Split(body, "\n") {
		stripped := strings.TrimSpace(line)
		if inGate {
			if stripped == "" || strings.HasPrefix(stripped, "#") || strings.HasPrefix(stripped, "- ") {
				inGate = false
			} else {
				current.ExitGate += " " + stripped
				continue
			}
		}
		if text, ok := strings.CutPrefix(stripped, "**Exit gate:**"); ok && current != nil {
			current.ExitGate, inGate = strings.TrimSpace(text), true
			continue
		}
		if m := milestoneHeadingRE.FindStringSubmatch(stripped); m != nil {
			rm.Milestones = append(rm.Milestones, Milestone{ID: m[1]})
			current = &rm.Milestones[len(rm.Milestones)-1]
			continue
		}
		if strings.HasPrefix(stripped, "## ") {
			current = nil
			continue
		}
		if current == nil || !strings.HasPrefix(stripped, "- ") {
			continue
		}
		key, value, ok := strings.Cut(stripped[2:], ":")
		if !ok {
			continue
		}
		value = cleanValue(value)
		switch strings.TrimSpace(key) {
		case "after":
			current.After = ParseInlineList(value)
		case "consumes":
			current.Consumes = ParseInlineList(value)
		case "target_start":
			current.TargetStart = value
		case "target_due":
			current.TargetDue = value
		case "specs":
			current.Specs = ParseInlineList(value)
		}
	}
	if includeBody {
		rm.Body = body
	}
	return rm, nil
}
