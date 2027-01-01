package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const reviewSelfUsage = "pose review self <spec:slug|xref> [--json] | pose review self --report [--json]"

// cmdReviewSelf shows the guide of an implementer self-review pass, or
// compares the rounds that followed. It writes nothing (spec
// pose-implementer-self-review R2, R9).
func cmdReviewSelf(root string, args []string, stdout, stderr io.Writer) int {
	ref, jsonOut, report := "", false, false
	for _, arg := range args {
		switch {
		case arg == "--json":
			jsonOut = true
		case arg == "--report":
			report = true
		case strings.HasPrefix(arg, "-") || ref != "":
			return usageError(stderr, "pose review self: "+tr("unexpected argument ", "argumento inesperado ")+arg+"\n"+tr("Usage: ", "Uso: ")+reviewSelfUsage)
		default:
			ref = arg
		}
	}
	if report == (ref != "") {
		return usageError(stderr, tr("Usage: ", "Uso: ")+reviewSelfUsage)
	}
	reviews := posemodel.SelfReviewsOf(cliGovernedStore(root))
	if report {
		return reviewSelfReport(reviews, jsonOut, stdout, stderr)
	}
	if !strings.Contains(ref, ":") {
		ref = "spec:" + ref
	}
	guide, err := reviews.Guide(ref, core.SystemClock().Now())
	if err != nil {
		render(stdout, stderr).Failure("pose review self: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	if jsonOut {
		return writeJSON(stdout, guide)
	}
	out := render(stdout, stderr)
	out.Field("review_self.scope", guide.Scope)
	out.Field("review_self.mode", guide.Mode)
	out.Field("review_self.round", fmt.Sprint(guide.Round))
	for _, item := range guide.Requirements {
		out.Field("review_self.requirement."+item.ID, item.Text)
	}
	for _, item := range guide.Criteria {
		text := item.Text + " (" + item.Kind + ")"
		if len(item.Rules) > 0 {
			text += " rules:" + strings.Join(item.Rules, ",")
		}
		out.Field("review_self.criterion."+item.ID, text)
	}
	for _, finding := range guide.OpenFindings {
		text := finding.Severity + ": " + finding.Summary
		if finding.File != "" {
			text = fmt.Sprintf("%s:%d %s", finding.File, finding.Line, text)
		}
		out.Field("review_self.open_finding."+finding.ID, text)
	}
	for _, file := range guide.Files {
		out.Field("review_self.file", file)
	}
	for _, item := range guide.Sweeps {
		out.Field("review_self.sweep."+item.ID, item.Text)
	}
	for i, step := range guide.Steps {
		out.Field(fmt.Sprintf("review_self.step.%d", i+1), step)
	}
	for _, blocker := range guide.SealBlockers {
		out.Field("review_self.seal_blocker", blocker)
	}
	for _, warning := range guide.Warnings {
		out.Field("review_self.warning", warning)
	}
	out.Field("review_self.record", guide.RecordLine)
	if guide.Mode == settingapi.SelfReviewOff {
		out.Hint(tr("review.self_review is off: the flow skips this pass; the guide is shown because you asked for it", "review.self_review está em off: o fluxo pula esta passada; o roteiro aparece porque você pediu"))
	}
	return 0
}

func reviewSelfReport(reviews posemodel.SelfReviews, jsonOut bool, stdout, stderr io.Writer) int {
	report, err := reviews.Report()
	if err != nil {
		render(stdout, stderr).Failure("pose review self: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	if jsonOut {
		return writeJSON(stdout, report)
	}
	out := render(stdout, stderr)
	measured := func(value *float64) string {
		if value == nil {
			return "none"
		}
		return fmt.Sprintf("%.1f", *value)
	}
	for _, g := range report.Groups {
		out.Field("review_self.report."+g.Group, fmt.Sprintf("specs=%d waiting=%d first_round_approved=%d approved=%d rounds_to_approval_median=%s rounds_to_approval_mean=%s first_round_blocking=%d blocking=%d",
			g.Specs, g.Waiting, g.FirstRoundApproved, g.Approved, measured(g.RoundsToApprovalMedian), measured(g.RoundsToApprovalMean), g.FirstRoundBlocking, g.Blocking))
	}
	for _, problem := range report.Problems {
		out.Field("review_self.report.problem", problem)
	}
	for _, limitation := range report.Limitations {
		out.Field("review_self.report.limitation", limitation)
	}
	return 0
}
