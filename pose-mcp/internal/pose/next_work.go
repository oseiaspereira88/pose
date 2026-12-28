package pose

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type NextWork struct {
	Schema   int                 `json:"schema_version"`
	Queue    string              `json:"queue"`
	Scope    string              `json:"scope,omitempty"`
	Action   string              `json:"action"`
	Command  string              `json:"command,omitempty"`
	Group    []string            `json:"group,omitempty"`
	Claimed  bool                `json:"claimed"`
	Agent    string              `json:"agent,omitempty"`
	Limits   []string            `json:"limitations,omitempty"`
	Blocking map[string][]string `json:"blocking,omitempty"`
}

func (s Store) NextWork(query string) (NextWork, error) {
	result := NextWork{Schema: 1, Queue: query, Action: "none"}
	if query != "implementation" && query != "review" {
		scope, review := strings.CutPrefix(query, "review:")
		ref, err := ParseScopeRef(scope)
		if err != nil || (!review && ref.Kind != "spec") {
			return result, fmt.Errorf("invalid queue or scope")
		}
		result.Scope = scope
		var logged, reported bool
		if ref.Kind == "spec" {
			sp, err := s.GetSpec(ref.Slug)
			if err != nil {
				return result, err
			}
			if terminalStatuses[sp.Status] {
				result.Action = "terminal"
				return result, nil
			}
			if sp.Status == "draft" {
				plan, err := s.PreviewStart(sp.Slug)
				if err != nil {
					return result, err
				}
				result.Action = "prepare"
				result.Command = "pose lint-spec " + sp.Slug + " --ready-check"
				if plan.Ready {
					result.Action = "start"
					result.Command = "pose start " + scope
				}
				return result, nil
			}
			if !review && !phaseTasksDone(sp.Body) {
				result.Action = "implement"
				result.Command = "pose context --task " + scope
				return result, nil
			}
			if !review {
				logged, reported = nextWorkSections(sp.Body)
			}
		}
		report, err := s.ProjectObligations(ObligationQuery{Scope: scope})
		if err != nil {
			return result, err
		}
		result.Blocking = BuildAttention(report, "").Blocking
		result.Limits = report.Limitations
		if !report.Complete {
			result.Limits = append(result.Limits, "incomplete-coverage")
		}
		if !review {
			if !logged {
				result.Action = "validate"
				result.Command = "pose validate --strict"
				return result, nil
			}
			if !reported {
				result.Action = "write-report"
				result.Command = "pose specs facts " + ref.Slug + " --json"
				return result, nil
			}
		}
		state, err := s.GetCloseoutState(scope)
		if err != nil {
			return result, err
		}
		result.Command = "pose state --attention --json"
		if state.NextStep != nil {
			result.Action = state.NextStep.Code
		}
		if nextReviewRemediation(state.Review) {
			result.Action = "fix-findings"
			result.Command = "pose review-check " + scope + " --json"
			return result, nil
		}
		if state.Review.Required && !state.Review.Approved {
			result.Command = "pose review bundle " + scope + " --json"
			if state.Review.BundleID == "" {
				result.Action = "prepare-bundle"
			}
		}
		return result, nil
	}
	settings, err := LoadProjectSettingsIn(s.fsys(), s.Root)
	if err != nil {
		return result, err
	}
	gates, err := s.DeferredGates(settings)
	if err != nil {
		return result, err
	}
	full := map[string]Spec{}
	specs, err := s.VisitSpecs(func(sp Spec) error {
		if sp.Status == "in-progress" {
			full[sp.Slug] = sp
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	priority := func(sp Spec) int {
		if sp.Priority == nil {
			return int(^uint(0) >> 1)
		}
		return *sp.Priority
	}
	sort.SliceStable(specs, func(i, j int) bool {
		if priority(specs[i]) != priority(specs[j]) {
			return priority(specs[i]) < priority(specs[j])
		}
		return specs[i].Slug < specs[j].Slug
	})
	if query == "implementation" {
		for _, sp := range specs {
			if sp.Status != "draft" && sp.Status != "in-progress" {
				continue
			}
			if sp.Status == "in-progress" && phaseTasksDone(full[sp.Slug].Body) {
				continue
			}
			lock, err := s.StartLockState(sp.Slug)
			if err != nil {
				return result, err
			}
			if lock != nil {
				continue
			}
			_, exists, err := s.GetStartRecord(sp.Slug)
			if err != nil {
				return result, err
			}
			if exists {
				continue
			}
			ready, err := s.SpecReadiness(sp.Slug)
			if err != nil {
				return result, err
			}
			if !ready.Ready {
				continue
			}
			scope := "spec:" + sp.Slug
			if sp.Status == "draft" {
				plan, err := s.PreviewStart(sp.Slug)
				if err != nil {
					return result, err
				}
				if !plan.Ready {
					continue
				}
				result.Action = "start"
				result.Command = "pose start " + scope
			} else {
				result.Action = "implement"
				result.Command = "pose context --task " + scope
				result.Limits = append(result.Limits, "ownership-unrecorded")
			}
			result.Scope = scope
			return result, nil
		}
		return result, nil
	}
	active, losses, err := s.ListDelegationActive()
	if err != nil {
		return result, err
	}
	if len(losses) > 0 {
		return result, fmt.Errorf("incomplete delegation coverage")
	}
	busy := map[string]bool{}
	for _, marker := range active {
		busy[marker.Scope] = true
	}
	var candidates []Spec
	for _, sp := range specs {
		if sp.Status != "in-progress" || busy["spec:"+sp.Slug] || !phaseTasksDone(full[sp.Slug].Body) {
			continue
		}
		candidates = append(candidates, sp)
	}
	if len(candidates) == 0 {
		return result, nil
	}
	if gates.Review != nil && gates.Review.Mode == ReviewModeBatch {
		groups := gates.Review.Groups
		if gates.Review.Grouping != BatchGroupingAccumulate {
			policy, err := LoadArtifactPolicyIn(s.fsys(), s.Root)
			if err != nil {
				return result, err
			}
			var claims []ArtifactClaim
			for _, sp := range candidates {
				c, _, err := ParseArtifactClaims(full[sp.Slug], policy)
				if err != nil {
					return result, err
				}
				claims = append(claims, c...)
			}
			project, err := s.WriteProjectID()
			if err != nil {
				return result, err
			}
			proposals, invalid := ProposeReviewGroupsOf(groupMaxMembers(settings), candidates, claims, "review-"+time.Now().UTC().Format("20060102"), project)
			if len(invalid) > 0 {
				return result, fmt.Errorf("invalid group inputs")
			}
			for _, g := range proposals {
				groups = append(groups, g.Members)
			}
		}
		for _, group := range groups {
			ok := len(group) > 0
			for _, slug := range group {
				if busy["spec:"+slug] || !phaseTasksDone(full[slug].Body) {
					ok = false
				}
			}
			if ok {
				result.Action = "review-group"
				result.Group = group
				result.Command = "pose review groups --json"
				return result, nil
			}
		}
		return result, nil
	}
	result.Scope = "spec:" + candidates[0].Slug
	result.Action = "review"
	result.Command = "pose review bundle " + result.Scope + " --json"
	return result, nil
}

// ClaimNextDraft is separate from discovery. A normal start can replay a
// completed plan. A queue claim must instead lose under the same lock.
func (s Store) ClaimNextDraft(item NextWork, agent string) (NextWork, error) {
	if item.Queue != "implementation" || item.Action != "start" || ValidateSlug(agent) != nil || !activityValueKept(agent) {
		return NextWork{}, fmt.Errorf("claim requires a draft and an agent id")
	}
	ref, err := ParseScopeRef(item.Scope)
	if err != nil || ref.Kind != "spec" {
		return NextWork{}, fmt.Errorf("invalid selection")
	}
	plan, err := s.PreviewStart(ref.Slug)
	if err != nil {
		return NextWork{}, err
	}
	if !plan.Ready || len(plan.PendingDependencies) > 0 {
		return NextWork{}, fmt.Errorf("selection changed")
	}
	if _, err = s.startForAgent(plan, plan.Digest, nil, agent); err != nil {
		return NextWork{}, err
	}
	item.Agent = agent
	item.Claimed = true
	item.Action = "implement"
	item.Command = "pose context --task " + item.Scope
	return item, nil
}

// The log and report guide the author. Neither is a validation verdict.
// Ignore headings inside examples, and do not count the template's draft.
func nextWorkSections(body string) (logged, reported bool) {
	raw := []byte(body)
	doc := goldmark.New().Parser().Parse(text.NewReader(raw))
	var validation, log, report bool
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			title := strings.ToLower(strings.TrimSpace(string(h.Lines().Value(raw))))
			if h.Level <= 2 {
				log = false
				validation = h.Level == 2 && (title == "6. validation" || title == "validation" || title == "6. validação" || title == "validação")
				report = h.Level == 2 && specFinalReportTitle.MatchString(title)
			} else if h.Level == 3 {
				log = validation && (title == "execution log" || title == "registro de execução")
			}
			continue
		}
		switch n.(type) {
		case *ast.Paragraph, *ast.List, *ast.FencedCodeBlock, *ast.CodeBlock:
			value := strings.ToLower(strings.TrimSpace(string(n.Text(raw))))
			if value == "" || strings.HasPrefix(value, "rascunho:") || strings.HasPrefix(value, "draft:") {
				continue
			}
			logged = logged || log
			reported = reported || report
		}
	}
	return
}

func nextReviewRemediation(e ReviewEvaluation) bool {
	if !e.Required || e.Approved || e.Current == nil || (!e.Fresh && e.BundleState != "changes-requested" && e.BundleState != "rejected") {
		return false
	}
	for _, f := range e.Current.Findings {
		if f.Disposition == "changes-requested" || f.Disposition == "open" {
			return true
		}
	}
	return false
}
