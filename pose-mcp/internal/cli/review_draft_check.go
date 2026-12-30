package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

const reviewDraftCheckUsage = "pose review draft-check [<bundle-id|run-id>] --draft <file> [--json]"

// cmdReviewDraftCheck reports the reasons a draft would be refused at
// conclusion, writing nothing (spec pose-review-readiness-before-seal R3).
func cmdReviewDraftCheck(root string, args []string, stdout, stderr io.Writer) int {
	var bundleID, draftPath string
	jsonOut := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--draft":
			if i+1 >= len(args) {
				return usageError(stderr, "pose review draft-check: --draft needs a file\nUsage: "+reviewDraftCheckUsage)
			}
			i++
			draftPath = args[i]
		default:
			if strings.HasPrefix(args[i], "-") || bundleID != "" {
				return usageError(stderr, "pose review draft-check: unexpected argument "+args[i]+"\nUsage: "+reviewDraftCheckUsage)
			}
			bundleID = args[i]
		}
	}
	if draftPath == "" {
		return usageError(stderr, "pose review draft-check: name the draft with --draft\nUsage: "+reviewDraftCheckUsage)
	}
	raw, err := readReviewDraftInput(draftPath)
	if err != nil {
		render(stdout, stderr).Failure("pose review draft-check: " + err.Error())
		return 1
	}
	store := cliGovernedStore(root)
	var reasons []string
	var ctx *posemodel.ReviewDraftContext
	if contextPath := os.Getenv(posemodel.ReviewDraftContextEnv); contextPath != "" {
		read, err := posemodel.ReadReviewDraftContext(contextPath)
		if err != nil {
			render(stdout, stderr).Failure("pose review draft-check: " + strings.TrimPrefix(err.Error(), "pose: "))
			return 1
		}
		ctx = &read
	}
	switch {
	case bundleID == "" && ctx == nil:
		return usageError(stderr, "pose review draft-check: name the bundle; only a delegated review provides it\nUsage: "+reviewDraftCheckUsage)
	case ctx != nil && (bundleID == "" || bundleID == ctx.Bundle.BundleID):
		// Inside a delegated review the sealed checkout holds no bundle: the
		// run's own bundle, named or not, is judged from the context the
		// dispatch wrote (review round 2, N5).
		reasons = posemodel.Drafts(store).CheckReviewDraftIn(*ctx, string(raw), core.SystemClock().Now())
	default:
		reasons, err = posemodel.Drafts(store).CheckReviewDraft(bundleID, string(raw), core.SystemClock().Now())
		if err != nil {
			msg := strings.TrimPrefix(err.Error(), "pose: ")
			if ctx != nil {
				msg += "; this run's draft context holds bundle " + ctx.Bundle.BundleID + ", which is checked when it is named or no reference is given"
			}
			render(stdout, stderr).Failure("pose review draft-check: " + msg)
			return 1
		}
	}
	// The run's round applies only to the run's own bundle (batch round 14,
	// F1): another bundle is advised without a round.
	applies := ctx
	if ctx != nil && bundleID != "" && bundleID != ctx.Bundle.BundleID {
		applies = nil
	}
	advice := convergenceAdvice(posemodel.ReviewSettingsFor(store.Root, store.FS), applies, string(raw))
	if jsonOut {
		doc := map[string]any{"ok": len(reasons) == 0, "reasons": nonNilStrings(reasons)}
		if len(advice) > 0 {
			doc["convergence"] = advice
		}
		writeJSON(stdout, doc)
	} else if len(reasons) == 0 {
		render(stdout, stderr).ContractLine("Draft check: the conclusion step would accept this draft.")
	} else {
		out := render(stdout, stderr)
		out.ContractLine("Draft check: the conclusion step would refuse this draft:")
		for _, r := range reasons {
			out.ContractLine("  - " + r)
		}
	}
	if !jsonOut && len(advice) > 0 {
		out := render(stdout, stderr)
		out.ContractLine("Convergence rule (advisory; the conclusion step does not refuse on it):")
		for _, a := range advice {
			out.ContractLine("  - " + escapeFindingText(a))
		}
	}
	if len(reasons) > 0 {
		return 1
	}
	return 0
}

// convergenceAdvice applies the policy's convergence rule to the draft, at
// the round of the run's context (spec pose-review-convergence-is-policy R3).
func convergenceAdvice(settings posemodel.ReviewSettings, ctx *posemodel.ReviewDraftContext, raw string) []string {
	policy, err := settings.GetReviewPolicy()
	if err != nil || policy.Convergence == nil {
		return nil
	}
	// The draft is read as the conclusion reads it: the fenced block of an
	// agent's output, or the bare document.
	draft, err := posemodel.ParseReviewDraft(raw)
	if err != nil || draft == nil {
		var bare posemodel.ReviewDraft
		// The bare document meets the parser's bounds and identifier rules
		// too (batch round 15 of pose-review-convergence-is-policy, N2).
		if json.Unmarshal([]byte(strings.TrimSpace(raw)), &bare) != nil || posemodel.ValidateReviewDraft(bare) != nil {
			return nil
		}
		draft = &bare
	}
	round := 1
	if ctx != nil {
		round = ctx.Round
	}
	return posemodel.ReviewConvergenceAdvisories(policy.Convergence, round, draft)
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// reviewDraftInputLimit bounds the draft read; a larger input is refused,
// never judged by its prefix (review round 2, N4).
const reviewDraftInputLimit = 4 << 20

func readReviewDraftInput(path string) ([]byte, error) {
	var in io.Reader
	if path == "-" {
		in = os.Stdin
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		in = f
	}
	raw, err := io.ReadAll(io.LimitReader(in, reviewDraftInputLimit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > reviewDraftInputLimit {
		return nil, fmt.Errorf("the draft is larger than %d bytes; a run's final message that large is not checked by a prefix", reviewDraftInputLimit)
	}
	return raw, nil
}
