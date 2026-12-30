package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/pose"
)

// cmdStateAttention renders what needs attention (spec pose-state-attention):
// coverage limits first, then what waits on a person or role, then what
// restricts each phase, then residual debt. Read-only; the same domain
// function backs the MCP `pose_obligations` tool.
func cmdStateAttention(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose state --attention [--scope <ref>] [--actor <principal|role> | --holder <principal>] [--phase <phase>] [--kind <category>] [--json]"
	var q pose.ObligationQuery
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--attention":
		case "--json":
			jsonOutput = true
		case "--holder", "--scope", "--actor", "--phase", "--kind", "--state":
			if i+1 >= len(args) {
				return usageError(stderr, usage)
			}
			i++
			switch args[i-1] {
			case "--scope":
				q.Scope = args[i]
			case "--holder":
				q.Holder = args[i]
			case "--actor":
				q.Actor = args[i]
			case "--phase":
				q.Phase = args[i]
			case "--kind":
				q.Category = args[i]
			case "--state":
				q.Satisfaction = args[i]
			}
		default:
			return usageError(stderr, usage)
		}
	}
	if q.Actor != "" && q.Holder != "" {
		return usageError(stderr, usage)
	}
	actor := q.Actor
	// The actor filters what is shown first; every obligation stays in the
	// report so phase blocking is never hidden by the actor view.
	q.Actor = ""
	report, err := pose.ObligationsFor(attentionStore(root)).ProjectObligations(q)
	if err != nil {
		render(stdout, stderr).Failure("pose state --attention: " + err.Error())
		return 1
	}
	attention := pose.BuildAttention(report, actor)
	if jsonOutput {
		return writeJSON(stdout, struct {
			pose.ObligationReport
			Attention pose.Attention `json:"attention"`
		}{report, attention})
	}
	byID := map[string]pose.Obligation{}
	for _, o := range report.Obligations {
		byID[o.ID] = o
	}
	out := render(stdout, stderr)
	scopes := make([]string, 0, len(report.ReviewAssurance))
	for scope := range report.ReviewAssurance {
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)
	for _, scope := range scopes {
		out.Field("attention.review_assurance."+scope, pose.RenderReviewAssurance(report.ReviewAssurance[scope]))
	}
	if attention.Incomplete {
		limits := []string{}
		for _, c := range attention.Coverage {
			limits = append(limits, c.Producer+"="+c.State)
		}
		if !report.Snapshot.Coherent {
			limits = append(limits, "snapshot=incoherent")
		}
		out.Field("attention.coverage", "INCOMPLETE — "+strings.Join(limits, ", ")+"; an empty group below does not mean nothing is owed there")
		// Where to look: what each producer could not read, by name.
		for _, c := range attention.Coverage {
			if c.State != pose.CoverageStateCurrent && c.Detail != "" {
				out.Field("attention.coverage."+c.Producer, c.State+" — "+c.Detail)
			}
		}
	} else {
		out.Field("attention.coverage", "complete")
	}
	if len(attention.NotUsed) > 0 {
		out.Field("attention.not_used", strings.Join(attention.NotUsed, ", ")+" — this project has none of these sources, so nothing can be owed there")
	}
	for _, limitation := range report.Snapshot.Limitations {
		out.Field("attention.limitation", limitation)
	}
	out.Field("attention.actor_matching", attention.Filter)
	for _, p := range attention.Steps {
		out.Field("attention.action."+p.ID, fmt.Sprintf("%s phase=%s interrupt=%t %s %s", p.Class, p.Phase, p.Interrupt, p.Condition, p.Limit))
	}
	for _, g := range attention.Guidance {
		out.Field("attention.guidance", g)
	}
	who := actor
	if q.Holder != "" {
		who = q.Holder
	}
	if who == "" {
		who = "a person or role"
	}
	out.Field("attention.for_actor", fmt.Sprintf("%d item(s) need %s", len(attention.ForActor), who))
	for _, id := range attention.ForActor {
		out.Field("  "+id, attentionLine(byID[id]))
	}
	for _, phase := range []string{pose.PhaseStart, pose.PhaseExecution, pose.PhaseReview, pose.PhaseCloseout, pose.PhaseRelease} {
		ids := attention.Blocking[phase]
		out.Field("attention.blocks."+phase, fmt.Sprintf("%d obligation(s)", len(ids)))
		for _, id := range ids {
			out.Field("  "+id, attentionLine(byID[id]))
		}
	}
	// For one spec, the phases say what may continue (spec
	// pose-phase-scoped-readiness): partial restriction is not proof that the
	// rest is independent, and an unread producer makes a phase unknown.
	if scope, scopeErr := pose.ParseScopeRef(q.Scope); scopeErr == nil && scope.Kind == "spec" {
		if spec, specErr := pose.Specs((pose.ProjectRead{Root: root})).Get(scope.Slug); specErr == nil {
			for _, phase := range pose.PhasesFromReport(spec, report).Phases {
				line := phase.State
				if phase.Note != "" {
					line += " — " + phase.Note
				}
				out.Field("attention.phase."+phase.Phase, line)
			}
		}
	}
	out.Field("attention.residual", fmt.Sprintf("%d advisory follow-up(s); they restrict no phase", len(attention.Residual)))
	shown := attention.Residual
	if len(shown) > 10 {
		shown = shown[:10]
	}
	for _, id := range shown {
		out.Field("  "+id, attentionLine(byID[id]))
	}
	if len(attention.Residual) > len(shown) {
		out.Field("attention.residual.more", fmt.Sprintf("%d more; `pose followups --open` lists them", len(attention.Residual)-len(shown)))
	}
	out.Field("attention.snapshot", fmt.Sprintf("%s revision=%s dirty=%t policy=%s", report.Snapshot.Project, shortRev(report.Snapshot.SourceRevision), report.Snapshot.WorktreeDirty, shortRev(strings.TrimPrefix(report.Snapshot.PolicyDigest, "sha256:"))))
	return 0
}

func attentionLine(o pose.Obligation) string {
	who := "unassigned"
	switch {
	case o.Recipient.Principal != "":
		who = o.Recipient.Principal
	case o.Recipient.Role != "":
		who = "role:" + o.Recipient.Role
	}
	phases := []string{}
	for _, effect := range o.Effects {
		phases = append(phases, effect.Phase+"/"+effect.Mode)
	}
	target := o.Source.Ref.String()
	if len(o.Targets) > 0 {
		target = o.Targets[0].String()
	}
	line := fmt.Sprintf("[%s %s] %s — needs %s; restricts %s; target %s; satisfied when %s", o.Category, o.ReasonCode, o.Message, who, strings.Join(phases, ","), target, o.Condition)
	if d := o.Observation.Dimensions; d != nil {
		line += " — " + d.Description()
	}
	if len(o.Observation.Limitations) > 0 {
		line += "; limits: " + strings.Join(o.Observation.Limitations, "; ")
	}
	return line
}

func shortRev(value string) string {
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

// attentionStore is the governed store MCP reads through: with the federated
// resolver and project, federated acceptance blockers are projected on the
// CLI too (spec pose-attention-federated-parity).
func attentionStore(root string) pose.ProjectRead {
	return cliGovernedStore(root)
}
