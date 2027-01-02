package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/delegation"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

func cliGovernedStore(root string) posemodel.ProjectRead {
	store := posemodel.ProjectRead{Root: root}
	resolver, project, err := posemodel.EnvironmentArtifactResolver(root, "")
	if err != nil {
		store.Federation.Resolver = &posemodel.ArtifactResolver{}
		return store
	}
	store.Federation.ProjectID = project
	store.Federation.Resolver = &resolver
	return store
}

// cliReviewStore keeps the authority resolver selected from the caller's root.
// Reconstructing it at a foreign root would apply the caller's default project
// identity to that root and lose the authorized federation context.
func cliReviewStore(root, ref string) (posemodel.ProjectRead, string, error) {
	context, resolver, _, err := cliAgentContext(root, ref)
	qualified := strings.HasPrefix(ref, "xref:")
	if err != nil {
		if qualified {
			return posemodel.ProjectRead{}, "", err
		}
		return cliGovernedStore(root), ref, nil
	}
	if context.TaskResolution != nil && context.TaskResolution.State == "transfer-in-progress" {
		return posemodel.ProjectRead{}, "", fmt.Errorf("transfer-in-progress")
	}
	if context.TaskResolution == nil || !context.TaskResolution.Resolved || context.Authority == nil {
		if qualified {
			state := "unknown-artifact"
			if context.TaskResolution != nil {
				state = context.TaskResolution.State
			}
			return posemodel.ProjectRead{}, "", fmt.Errorf("task-authority-unavailable: %s", state)
		}
		return cliGovernedStore(root), ref, nil
	}
	if !qualified && !context.TaskResolution.Redirected {
		return cliGovernedStore(root), ref, nil
	}
	store, err := resolver.Roots.StoreFor(context.Authority.Project)
	if err != nil {
		return posemodel.ProjectRead{}, "", fmt.Errorf("task-authority-unavailable")
	}
	store.Federation.ProjectID, store.Federation.Resolver = context.Authority.Project, &resolver
	return store, scopeRefForArtifact(*context.Authority), nil
}

func cmdReviewCheck(root string, args []string, stdout, stderr io.Writer) int {
	return cmdReviewCheckWithMemoHits(root, args, stdout, stderr, nil)
}

func cmdReviewCheckWithMemoHits(root string, args []string, stdout, stderr io.Writer, hits *atomic.Int64) int {
	ref, jsonOutput, ok := parseScopeCheckArgs("review-check", args, stderr)
	if !ok {
		return 2
	}
	store, localRef, err := cliReviewStore(root, ref)
	if err != nil {
		render(io.Discard, stderr).Failure("pose review-check: " + err.Error())
		return 1
	}
	store = posemodel.WithMemoHits(store, hits)
	root, ref = store.Root, localRef
	eval, err := posemodel.ReviewChecks(store).ReviewCheck(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review-check: %v\n", err)
		return 1
	}
	if jsonOutput {
		if code := writeJSON(stdout, eval); code != 0 {
			return code
		}
		if eval.Required && !eval.Approved {
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "review.scope=%s\nreview.required=%t\nreview.profile=%s\nreview.digest=%s\nreview.fresh=%t\nreview.approved=%t\n", eval.Scope, eval.Required, eval.Profile, eval.ScopeDigest, eval.Fresh, eval.Approved)
	if eval.ReadView != nil {
		render(stdout, stderr).Field("review.read_view", fmt.Sprintf("id:%s freshness:%s roots:%d inputs:%d bytes:%d",
			eval.ReadView.ID, eval.ReadView.Freshness, len(eval.ReadView.Bindings), eval.ReadView.ObservedInputs, eval.ReadView.InputBytes))
	}
	if eval.Assurance != nil {
		render(stdout, stderr).Field("review.assurance", posemodel.RenderReviewAssurance(*eval.Assurance))
	}
	renderWithinLimitFindings(render(stdout, stderr), "review", eval.Current)
	for _, warning := range eval.Warnings {
		fmt.Fprintf(stdout, "[WARN] %s\n", warning)
	}
	for _, blocker := range eval.Blockers {
		fmt.Fprintf(stderr, "[ERROR] %s\n", blocker)
	}
	if eval.Required && !eval.Approved {
		return 1
	}
	return 0
}

func cmdReviewPlan(root string, args []string, stdout, stderr io.Writer) int {
	ref, jsonOutput, explain := "", false, false
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonOutput = true
		case "--explain":
			explain = true
		default:
			if strings.HasPrefix(arg, "-") || ref != "" {
				fmt.Fprintln(stderr, "Usage: pose review-plan <spec:slug|milestone:roadmap/id|roadmap:slug> [--json] [--explain]")
				return 2
			}
			ref = arg
		}
	}
	if ref == "" {
		fmt.Fprintln(stderr, "Usage: pose review-plan <spec:slug|milestone:roadmap/id|roadmap:slug> [--json] [--explain]")
		return 2
	}
	store, localRef, err := cliReviewStore(root, ref)
	if err != nil {
		render(io.Discard, stderr).Failure("pose review-plan: " + err.Error())
		return 1
	}
	root, ref = store.Root, localRef
	plan, err := posemodel.ReviewPlans(store).ReviewPlan(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review-plan: %v\n", err)
		return 1
	}
	if jsonOutput {
		if code := writeJSON(stdout, plan); code != 0 {
			return code
		}
		if len(plan.Blockers) > 0 {
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "review_plan.scope=%s\nreview_plan.scope_digest=%s\nreview_plan.plan_digest=%s\nreview_plan.base_profile=%s\nreview_plan.independence=%s\nreview_plan.band=%s\nreview_plan.components=%d\nreview_plan.criteria=%d\nreview_plan.tools=%d\n", plan.Scope, plan.ScopeDigest, plan.PlanDigest, plan.BaseProfile, plan.Independence, plan.Band, len(plan.Components), len(plan.Criteria), len(plan.Tools))
	// The plan states the separation it requires; whether that separation can
	// be authenticated depends on the identity assurance in force, which the
	// plan digest deliberately does not include (spec
	// pose-review-assurance-disclosure).
	if scope, scopeErr := posemodel.ParseScopeRef(plan.Scope); scopeErr == nil {
		if policy, policyErr := (posemodel.ReviewSettings{Root: root}).GetReviewPolicy(); policyErr == nil {
			assurance := policy.ReviewIdentityAssurance(scope.Kind)
			meaning := "the reviewer identity is the string the reviewer writes; the required separation will be declared, not authenticated"
			if assurance == posemodel.ReviewIdentityAssuranceVerified {
				meaning = "the reviewer identity and separation must be established by a signed authority claim bound to the bundle"
			}
			render(stdout, stderr).Field("review_plan.identity_assurance", assurance+" ("+meaning+")")
		}
	}
	// The forecast and the observed expansion print without --explain: a
	// reviewer who never asks for the long form still has to see that the
	// obligations in front of them came from scope nobody declared. These lines
	// go through the renderer, which is also what the output ratchet requires.
	out := render(stdout, stderr)
	out.Field("projection.basis", fmt.Sprintf("%s band=%s independence=%s scope_expanded=%t", plan.Projection.Basis, plan.Projection.Band, plan.Projection.Independence, plan.Projection.ScopeExpanded))
	if plan.Projection.ScopeExpanded || plan.Projection.RaisedIndependence != "" || plan.Projection.RaisedBand != "" {
		out.Field("projection.expansion", fmt.Sprintf("observed_components:%s added_profiles:%s added_criteria:%s added_tools:%s raised_independence:%s raised_band:%s",
			strings.Join(plan.Projection.ObservedComponents, ","), strings.Join(plan.Projection.AddedProfiles, ","),
			strings.Join(plan.Projection.AddedCriteria, ","), strings.Join(plan.Projection.AddedTools, ","),
			plan.Projection.RaisedIndependence, plan.Projection.RaisedBand))
	}
	for _, band := range plan.Bands {
		if band.Band == posemodel.ReviewBandUnknown {
			out.Field("projection.undecided", fmt.Sprintf("trigger:%s source:%s policy:%s", band.Trigger, band.Source, band.Policy))
		}
	}
	// The material facts are what a criterion answering for observed structure
	// owes an answer for, so their ids are printed, not just counted: they are
	// the values the reviewer passes back to `review attest --mapping`.
	if plan.Structure != nil {
		out.Field("structure", fmt.Sprintf("observed:%t status:%s kinds:%s material:%d unknown:%d reason:%s",
			plan.Structure.Observed, plan.Structure.Status, strings.Join(plan.Structure.Kinds, ","),
			len(plan.Structure.Material), len(plan.Structure.Unknown), plan.Structure.Reason))
		for _, fact := range plan.Structure.Material {
			out.Field("structure."+fact.ID, fmt.Sprintf("kind:%s action:%s subject:%s path:%s runtime:%s", fact.Kind, fact.Action, fact.Subject, fact.Path, fact.Runtime))
		}
		for _, unknown := range plan.Structure.Unknown {
			out.Field("structure.unknown", unknown)
		}
	}
	// A contract change governed by its own weakened contract is the one thing a
	// reviewer must not have to ask for.
	if len(plan.PolicyBaseline.Paths) > 0 {
		out.Field("policy_baseline", fmt.Sprintf("protected:%t revision:%s paths:%s reason:%s", plan.PolicyBaseline.Protected, plan.PolicyBaseline.Revision, strings.Join(plan.PolicyBaseline.Paths, ","), plan.PolicyBaseline.Reason))
		if len(plan.PolicyBaseline.Weakened) > 0 || len(plan.PolicyBaseline.Restored) > 0 {
			out.Field("policy_baseline.contract", fmt.Sprintf("weakened:%s restored:%s", strings.Join(plan.PolicyBaseline.Weakened, ","), strings.Join(plan.PolicyBaseline.Restored, ",")))
		}
	}
	for _, warning := range groupedReviewPlanWarnings(plan.Warnings) {
		fmt.Fprintf(stdout, "[WARN] %s\n", warning)
	}
	for _, blocker := range plan.Blockers {
		fmt.Fprintf(stderr, "[ERROR] %s\n", blocker)
	}
	if explain {
		for _, event := range plan.Explain {
			fmt.Fprintf(stdout, "explain=%s\n", event)
		}
		for _, band := range plan.Bands {
			out.Field("band."+band.Band, fmt.Sprintf("trigger:%s basis:%s source:%s policy:%s obligations:%s", band.Trigger, band.Basis, band.Source, band.Policy, strings.Join(band.Obligations, ",")))
		}
		for _, component := range plan.Components {
			out.Field("component."+component.Path, fmt.Sprintf("origin:%s criticality:%s metadata:%s sources:%s", component.Origin, component.Criticality, component.MetadataStatus, strings.Join(component.Sources, ",")))
		}
		for _, profile := range plan.SelectedProfiles {
			fmt.Fprintf(stdout, "profile.%s=order:%d category:%s source:%s components:%s rationale:%s\n", profile.Ref, profile.Order, profile.Category, profile.Source, strings.Join(profile.Components, ","), profile.Rationale)
		}
		for _, criterion := range plan.Criteria {
			fmt.Fprintf(stdout, "criterion.%s=required:%t structural_mapping:%t profiles:%s rules:%s evidence:%s\n", criterion.ID, criterion.Required, criterion.RequiresStructuralMapping, strings.Join(criterion.Profiles, ","), strings.Join(criterion.Rules, ","), strings.Join(criterion.EvidenceClasses, ","))
		}
		for _, item := range actionableReviewPlanTools(plan.Tools) {
			tool := item.Tool
			fmt.Fprintf(stdout, "tool.%s.%s=requiredness:%s args:%s preconditions:%s criteria:%s evidence:%s rationale:%s\n", item.Phase, tool.ID, tool.Requiredness, strings.Join(tool.Args, " "), strings.Join(tool.Preconditions, ","), strings.Join(tool.Criteria, ","), strings.Join(tool.EvidenceClasses, ","), tool.Rationale)
		}
	}
	if len(plan.Blockers) > 0 {
		return 1
	}
	return 0
}

func groupedReviewPlanWarnings(warnings []string) []string {
	groups := map[string][]string{}
	plain := []string{}
	for _, warning := range warnings {
		if strings.HasPrefix(warning, "unmapped review component ") {
			groups["unmapped-review-component"] = append(groups["unmapped-review-component"], strings.TrimPrefix(warning, "unmapped review component "))
		} else {
			plain = append(plain, warning)
		}
	}
	result := append([]string{}, plain...)
	for code, values := range groups {
		sort.Strings(values)
		representative := values
		if len(representative) > 3 {
			representative = representative[:3]
		}
		result = append(result, fmt.Sprintf("%s count=%d examples=%s", code, len(values), strings.Join(representative, ",")))
	}
	sort.Strings(result)
	return result
}

type actionableReviewTool struct {
	Phase string
	Tool  posemodel.ReviewPlanTool
}

func actionableReviewPlanTools(tools []posemodel.ReviewPlanTool) []actionableReviewTool {
	result := []actionableReviewTool{}
	seen := map[string]bool{}
	for _, tool := range tools {
		phase := "recommended"
		if containsCLIReviewValue(tool.Preconditions, "review-complete") {
			phase = "completion-deferred"
		} else if tool.Requiredness == "required" {
			phase = "required"
		}
		key := phase + "\x00" + strings.Join(tool.Args, "\x00")
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, actionableReviewTool{Phase: phase, Tool: tool})
	}
	order := map[string]int{"required": 0, "recommended": 1, "completion-deferred": 2}
	sort.SliceStable(result, func(i, j int) bool {
		if order[result[i].Phase] != order[result[j].Phase] {
			return order[result[i].Phase] < order[result[j].Phase]
		}
		return result[i].Tool.ID < result[j].Tool.ID
	})
	return result
}

func cmdCloseoutCheck(root string, args []string, stdout, stderr io.Writer) int {
	return cmdCloseoutCheckWithMemoHits(root, args, stdout, stderr, nil)
}

func cmdCloseoutCheckWithMemoHits(root string, args []string, stdout, stderr io.Writer, hits *atomic.Int64) int {
	ref, jsonOutput, ok := parseScopeCheckArgs("closeout-check", args, stderr)
	if !ok {
		return 2
	}
	store, localRef, err := cliReviewStore(root, ref)
	if err != nil {
		render(io.Discard, stderr).Failure("pose closeout-check: " + err.Error())
		return 1
	}
	store = posemodel.WithMemoHits(store, hits)
	root, ref = store.Root, localRef
	state, err := cliCloseoutStateForStore(store, ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose closeout-check: %v\n", err)
		return 1
	}
	if jsonOutput {
		if code := writeJSON(stdout, state); code != 0 {
			return code
		}
		if !state.Terminal {
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "closeout.scope=%s\ncloseout.digest=%s\ncloseout.lifecycle_done=%t\ncloseout.review_approved=%t\ncloseout.terminal=%t\ncloseout.next_action=%s\n", state.Scope, state.ScopeDigest, state.LifecycleDone, state.Review.Approved, state.Terminal, state.NextAction)
	if state.Review.Assurance != nil {
		render(stdout, stderr).Field("closeout.review_assurance", posemodel.RenderReviewAssurance(*state.Review.Assurance))
	}
	renderWithinLimitFindings(render(stdout, stderr), "closeout", state.Review.Current)
	for _, blocker := range state.Blockers {
		fmt.Fprintf(stderr, "[ERROR] %s\n", blocker)
	}
	if !state.Terminal {
		return 1
	}
	return 0
}

func cliCloseoutState(root, ref string) (posemodel.CloseoutState, error) {
	return cliCloseoutStateIn(root, ref, posemodel.NativeFiles())
}

func cliCloseoutStateIn(root, ref string, files posemodel.Files) (posemodel.CloseoutState, error) {
	files = posemodel.FilesOrNative(files)
	resolver, project, err := posemodel.EnvironmentArtifactResolverIn(files, root, "")
	if err != nil {
		return posemodel.CloseoutState{}, fmt.Errorf("invalid project configuration")
	}
	store := posemodel.ProjectRead{Root: root, FS: files, Federation: posemodel.ProjectBinding{ProjectID: project, Resolver: &resolver}}
	return cliCloseoutStateForStore(store, ref)
}

// cliCloseoutStateForStore evaluates through the selected Store binding. A
// guarded close must keep its project resolver and guarded root overlay; only
// the root-only compatibility helper above reconstructs a CLI resolver.
func cliCloseoutStateForStore(store posemodel.ProjectRead, ref string) (posemodel.CloseoutState, error) {
	scope, err := posemodel.ParseScopeRef(ref)
	if err != nil {
		return posemodel.CloseoutState{}, err
	}
	if scope.Kind != "roadmap" && scope.Kind != "milestone" {
		return posemodel.Closeouts(store).GetCloseoutState(ref)
	}
	project := store.Federation.ProjectID
	if project == "" {
		project, err = posemodel.ProjectFor(store.Root, store.FS).WriteProjectID()
		if err != nil {
			return posemodel.CloseoutState{}, fmt.Errorf("invalid project configuration")
		}
	}
	resolver := store.Federation.Resolver
	if resolver == nil {
		value, _, resolverErr := posemodel.EnvironmentArtifactResolverIn(store.FS, store.Root, "")
		if resolverErr != nil {
			return posemodel.CloseoutState{}, fmt.Errorf("invalid project configuration")
		}
		resolver = &value
	}
	return posemodel.Closeouts(store).GetCloseoutStateWithFederatedAcceptance(ref, project, *resolver)
}

func parseScopeCheckArgs(command string, args []string, stderr io.Writer) (string, bool, bool) {
	jsonFlag := " [--json]"
	if command == "close" {
		jsonFlag = ""
	}
	jsonOutput := false
	ref := ""
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonOutput = true
		default:
			if strings.HasPrefix(arg, "-") || ref != "" {
				fmt.Fprintf(stderr, "Usage: pose %s <spec:slug|milestone:roadmap/id|roadmap:slug>%s\n", command, jsonFlag)
				return "", false, false
			}
			ref = arg
		}
	}
	if ref == "" {
		fmt.Fprintf(stderr, "Usage: pose %s <spec:slug|milestone:roadmap/id|roadmap:slug>%s\n", command, jsonFlag)
		return "", false, false
	}
	return ref, jsonOutput, true
}

func writeJSON(w io.Writer, value any) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return 1
	}
	return 0
}

func cmdReview(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Usage: pose review <bundle|brief|self|groups|attest|auto-attest|verify|record|attribution-supplement> ...")
		return 2
	}
	if code, handled := routeQualifiedReviewScope(root, args, stdout, stderr); handled {
		return code
	}
	switch args[0] {
	case "bundle":
		return cmdReviewBundle(root, args[1:], stdout, stderr)
	case "brief":
		return cmdReviewBrief(root, args[1:], stdout, stderr)
	case "run-sign":
		return cmdReviewRunSign(root, args[1:], stdout, stderr)
	case "run-proof":
		return cmdReviewRunProof(root, args[1:], stdout, stderr)
	case "conclude":
		return cmdReviewConclude(root, args[1:], stdout, stderr)
	case "draft-check":
		return cmdReviewDraftCheck(root, args[1:], stdout, stderr)
	case "self":
		return cmdReviewSelf(root, args[1:], stdout, stderr)
	case "groups":
		return cmdReviewGroups(root, args[1:], stdout, stderr)
	case "batch":
		return cmdReviewBatch(root, args[1:], stdout, stderr)
	case "request":
		return cmdReviewRequest(root, args[1:], stdout, stderr)
	// The aliases pose-delegation-surface deprecated are removed (spec
	// pose-delegation-parity-gate R6, D2): each names its replacement and runs
	// nothing.
	case "resume", "status", "dispatch":
		replacement := map[string]string{"dispatch": "pose delegate review|adjudicate|smoke <scope|bundle-id>", "resume": "pose delegate resume <run>", "status": "pose delegate ls"}[args[0]]
		return usageError(stderr, tr("pose review "+args[0]+" was removed; use "+replacement, "pose review "+args[0]+" foi removido; use "+replacement))
	case "attest":
		return cmdReviewAttest(root, args[1:], stdout, stderr)
	case "auto-attest":
		return cmdReviewAutoAttest(root, args[1:], stdout, stderr)
	case "verify":
		return cmdReviewVerify(root, args[1:], stdout, stderr)
	case "record":
		return cmdReviewRecord(root, args[1:], stdout, stderr)
	case "attribution-supplement":
		return cmdReviewAttributionSupplement(root, args[1:], stdout, stderr)
	default:
		fmt.Fprintln(stderr, "Usage: pose review <bundle|brief|self|groups|attest|auto-attest|verify|record|attribution-supplement> ...")
		return 2
	}
}

func routeQualifiedReviewScope(root string, args []string, stdout, stderr io.Writer) (int, bool) {
	if len(args) < 2 || args[0] == "auto-attest" {
		return 0, false
	}
	ref := args[1]
	if strings.HasPrefix(ref, "-") {
		return 0, false
	}
	parsed, err := posemodel.ParseArtifactRef(ref)
	if err != nil || !strings.Contains(ref, ":") {
		return 0, false
	}
	route, err := cliResolveArtifactRoute(root, ref)
	if err != nil {
		if strings.HasPrefix(ref, "xref:") {
			render(io.Discard, stderr).Failure("pose review: " + err.Error())
			return 1, true
		}
		return 0, false
	}
	if parsed.Project == "" && !route.Context.TaskResolution.Redirected {
		return 0, false
	}
	expectedContext := ""
	filtered := make([]string, 0, len(args)-1)
	filtered = append(filtered, args[0])
	for i := 1; i < len(args); i++ {
		if args[i] == "--expect-context" {
			if expectedContext != "" || i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				render(io.Discard, stderr).Failure("pose review: --expect-context requires one digest")
				return 2, true
			}
			i++
			expectedContext = args[i]
			continue
		}
		if args[i] == ref {
			filtered = append(filtered, route.LocalRef)
		} else {
			filtered = append(filtered, args[i])
		}
	}
	mutating := args[0] == "bundle"
	if args[0] == "record" || args[0] == "attest" {
		mutating = slices.Contains(args, "--apply")
	}
	if mutating {
		if _, cross, err := cliAuthorizedWriteStore(root, route.Context.Authority.Project, route.Resolver, route.CurrentProject); err != nil {
			render(io.Discard, stderr).Failure("pose review: " + err.Error())
			return 1, true
		} else if cross && expectedContext == "" {
			render(io.Discard, stderr).Failure("pose review: cross-project write requires --expect-context from pose context")
			return 1, true
		}
	}
	if expectedContext != "" {
		if route.Context.ContextRevision != expectedContext {
			render(io.Discard, stderr).Failure("pose review: stale-context; rerun pose context and retry")
			return 1, true
		}
		latest, err := posemodel.ResolveAgentProjectContext(route.Resolver, route.CurrentProject, ref)
		if err != nil || latest.ContextRevision != expectedContext || latest.Authority == nil || latest.Authority.String() != route.Context.Authority.String() {
			render(io.Discard, stderr).Failure("pose review: stale-context; rerun pose context and retry")
			return 1, true
		}
	}
	targetRoot := route.Root
	switch args[0] {
	case "bundle":
		return cmdReviewBundle(targetRoot, filtered[1:], stdout, stderr), true
	case "verify":
		return cmdReviewVerify(targetRoot, filtered[1:], stdout, stderr), true
	case "self":
		return cmdReviewSelf(targetRoot, filtered[1:], stdout, stderr), true
	case "record":
		return cmdReviewRecord(targetRoot, filtered[1:], stdout, stderr), true
	case "attest":
		return cmdReviewAttest(targetRoot, filtered[1:], stdout, stderr), true
	default:
		return 0, false
	}
}

const reviewBundleUsage = "Usage: pose review bundle <scope> [--json] [--explain] [--seal [--lead <vendor>[/<model>]]]"

func cmdReviewBundle(root string, args []string, stdout, stderr io.Writer) int {
	ref, jsonOutput, explain, seal, lead, leadGiven := "", false, false, false, "", false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			jsonOutput = true
		case arg == "--explain":
			explain = true
		case arg == "--seal":
			seal = true
		case arg == "--lead" || strings.HasPrefix(arg, "--lead="):
			// The implementation identity the seal records, declared instead of
			// detected from the session (spec pose-delegation-routing R3).
			value, inline := strings.CutPrefix(arg, "--lead=")
			if !inline {
				if i+1 >= len(args) {
					render(stdout, stderr).Usage(reviewBundleUsage)
					return 2
				}
				i++
				value = args[i]
			}
			if _, _, err := delegation.ParseLead(value); err != nil {
				render(stdout, stderr).Failure("pose review bundle: " + strings.TrimPrefix(err.Error(), "pose: "))
				return 2
			}
			lead, leadGiven = value, true
		default:
			if strings.HasPrefix(arg, "-") || ref != "" {
				render(stdout, stderr).Usage(reviewBundleUsage)
				return 2
			}
			ref = arg
		}
	}
	if ref == "" || leadGiven && !seal {
		render(stdout, stderr).Usage(reviewBundleUsage)
		return 2
	}
	indexPath := posemodel.InstancePath(root, "indexes/delivery-integrity.json")
	if _, statErr := os.Stat(indexPath); statErr != nil {
		if deliveryGraph, err := buildCurrentDeliveryGraph(root); err == nil {
			if raw, err := deliveryGraph.IndexJSON(); err == nil {
				refreshDeliveryIndex(root, append(raw, '\n'), stderr)
			}
		}
	}
	store := cliGovernedStore(root)
	var bundle posemodel.ReviewBundle
	var err error
	if seal {
		bundle, err = posemodel.Sealer(store).SealReviewBundleLead(ref, lead, core.SystemClock().Now())
	} else {
		bundle, err = posemodel.Bundles(store).PrepareReviewBundle(ref)
	}
	if err != nil {
		fmt.Fprintf(stderr, "pose review bundle: %v\n", err)
		if bundle.BundleID == "" {
			return 1
		}
	}
	if jsonOutput {
		if code := writeJSON(stdout, bundle); code != 0 {
			return code
		}
	} else {
		fmt.Fprintf(stdout, "review_bundle.id=%s\nreview_bundle.digest=%s\nreview_bundle.scope=%s\nreview_bundle.state=%s\nreview_bundle.subject.patch_digest=%s\nreview_bundle.subject.tree_digest=%s\nreview_bundle.criteria=%d\nreview_bundle.tools=%d\nreview_bundle.evidence=%d\n", bundle.BundleID, bundle.BundleDigest, bundle.Payload.Scope.Ref, bundle.State, bundle.Payload.Subject.PatchDigest, bundle.Payload.Subject.TreeDigest, len(bundle.Payload.Plan.Criteria), len(bundle.Payload.Plan.Tools), len(bundle.Payload.Evidence))
		if impl := bundle.Payload.Implementation; impl != nil {
			fmt.Fprintf(stdout, "review_bundle.implementation=%s\n", delegation.DescribeImplementation(*impl))
		}
		if explain {
			// The levels an agent decides with (spec
			// pose-reviewer-independence-levels R6).
			render(stdout, stderr).Field("review_bundle.reviewer_levels", reviewerLevelsLine(root, bundle.Payload.Plan))
			// Each configured agent with the level it reaches against this
			// bundle's implementation (batch round 24, F7).
			if policy, _, _, perr := (posemodel.DelegationSettings{Root: root}).LoadDelegationPolicy(); perr == nil {
				impl := bundle.Payload.Implementation
				// A read-only explain prepares the bundle without an identity:
				// the sealed bundle that governs its content holds the
				// implementation the levels are reached against (batch round
				// 31, N801).
				if impl == nil && !seal {
					if governing, gerr := posemodel.ReviewArchiveFor(store).GoverningSealedReviewBundle(bundle); gerr == nil && governing != nil {
						impl = governing.Payload.Implementation
					}
				}
				names := make([]string, 0, len(policy.Agents))
				for name := range policy.Agents {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					agent := policy.Agents[name]
					level := "unknown: the bundle records no implementation"
					if impl != nil {
						level = posemodel.ReachableReviewerLevel(impl.Vendor, impl.Model, agent.Vendor, agent.Model)
					}
					render(stdout, stderr).Field("review_bundle.reviewer_level."+name, level)
				}
			}
			for _, input := range bundle.Payload.Scope.Sections {
				fmt.Fprintf(stdout, "include.%s=%s reason:%s\n", input.Kind, input.Path, input.Reason)
			}
			for _, entry := range bundle.Payload.Subject.Entries {
				path := entry.Path
				if entry.NewPath != "" {
					path = entry.NewPath
				}
				fmt.Fprintf(stdout, "include.subject=%s class:%s digest:%s reason:%s\n", path, entry.Class, entry.Digest, entry.Reason)
			}
			for _, input := range bundle.Payload.ConsumedInputs {
				fmt.Fprintf(stdout, "include.%s=%s reason:%s\n", input.Kind, input.Path, input.Reason)
			}
			for _, input := range bundle.ExcludedInputs {
				fmt.Fprintf(stdout, "exclude.%s=%s reason:%s\n", input.Kind, input.Path, input.Reason)
			}
		}
		for _, warning := range bundle.Warnings {
			fmt.Fprintf(stdout, "[WARN] %s\n", warning)
		}
		for _, blocker := range bundle.Blockers {
			fmt.Fprintf(stderr, "[ERROR] %s\n", blocker)
		}
	}
	if err != nil || len(bundle.Blockers) > 0 {
		return 1
	}
	for _, input := range bundle.ExcludedInputs {
		if input.Kind == "derived" || input.Kind == "derived-section" || input.Kind == "lifecycle" {
			noteUsageSignals(stdout, "false-staleness-avoided")
			break
		}
	}
	return 0
}

func cmdReviewVerify(root string, args []string, stdout, stderr io.Writer) int {
	jsonOutput, target := false, ""
	for _, arg := range args {
		if arg == "--json" {
			jsonOutput = true
		} else if strings.HasPrefix(arg, "-") || target != "" {
			fmt.Fprintln(stderr, "Usage: pose review verify <scope|bundle-id|bundle-path> [--json]")
			return 2
		} else {
			target = arg
		}
	}
	if target == "" {
		fmt.Fprintln(stderr, "Usage: pose review verify <scope|bundle-id|bundle-path> [--json]")
		return 2
	}
	store := cliGovernedStore(root)
	ref, err := resolveReviewBundleScope(posemodel.Evidence(store), target)
	if err != nil {
		fmt.Fprintf(stderr, "pose review verify: %v\n", err)
		return 1
	}
	verification, err := posemodel.Verification(store).VerifyReviewBundle(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review verify: %v\n", err)
		return 1
	}
	if jsonOutput {
		if code := writeJSON(stdout, verification); code != 0 {
			return code
		}
	} else {
		fmt.Fprintf(stdout, "review_verify.scope=%s\nreview_verify.state=%s\nreview_verify.fresh=%t\nreview_verify.approved=%t\nreview_verify.next_action=%s\n", verification.Scope, verification.State, verification.Fresh, verification.Approved, verification.NextAction)
		if verification.Round > 0 {
			render(stdout, stderr).Field("review_verify.round", fmt.Sprint(verification.Round))
		}
		if verification.Assurance != nil {
			render(stdout, stderr).Field("review_verify.assurance", posemodel.RenderReviewAssurance(*verification.Assurance))
		}
		// Why each criterion can or cannot be carried forward (spec
		// pose-material-equivalence-reuse), and where reused answers came from.
		if verification.Delta != nil {
			for _, e := range verification.Delta.CriterionReuse {
				line := e.Decision
				if len(e.ChangedInputs) > 0 {
					line += ": " + strings.Join(e.ChangedInputs, "; ")
				}
				render(stdout, stderr).Field("review_verify.reuse."+e.Criterion, line)
			}
		}
		if verification.Assurance != nil {
			for _, reuse := range verification.Assurance.Reuse {
				render(stdout, stderr).Field("review_verify.reused."+reuse.Criterion, "from "+reuse.FromAttestation+"; "+reuse.Mode+"; "+reuse.State)
			}
		}
		for _, run := range verification.DelegatedRuns {
			if run.Safety != nil {
				raw, _ := json.Marshal(run.Safety)
				render(stdout, stderr).Field("review_verify.safety."+run.RunID, string(raw))
			}
			render(stdout, stderr).Field("review_verify.run."+run.RunID, run.Adapter+" "+run.Status+" draft="+run.DraftDecision+" bundle="+run.BundleID+" reason="+run.Reason+fmt.Sprintf(" partial=%t resumes=%s limit_of=%s; ", run.Partial, run.Resumes, run.LimitOf)+run.Assurance)
			// The session lineage of a round (R6) and why a draft does not count (R4).
			if run.Thread != nil {
				lineage := fmt.Sprintf("round %d: %s session", run.Thread.Round, run.Thread.Mode)
				if run.Thread.Mode == posemodel.ReviewThreadContinued {
					lineage += " from " + run.Thread.From
				} else if run.Thread.Reason != "" {
					lineage += ": " + run.Thread.Reason
				}
				render(stdout, stderr).Field("review_verify.thread."+run.RunID, lineage)
			}
			for _, problem := range run.DraftProblems {
				render(stdout, stderr).Field("review_verify.draft_problem."+run.RunID, problem)
			}
		}
		for _, loss := range verification.DelegatedHistoryLosses {
			render(stdout, stderr).Field("review_verify.delegated_history_loss", loss)
		}
		for _, warning := range verification.Warnings {
			fmt.Fprintf(stdout, "[WARN] %s\n", warning)
		}
		for _, blocker := range verification.Blockers {
			fmt.Fprintf(stderr, "[ERROR] %s\n", blocker)
		}
	}
	if verification.State == "superseded" {
		noteUsageSignals(stdout, "supersession")
	}
	if verification.Attestation != nil && len(verification.Attestation.ReusedFrom) > 0 {
		noteUsageSignals(stdout, "criterion-reuse")
	}
	if !verification.Approved {
		return 1
	}
	return 0
}

func resolveReviewBundleScope(evidence posemodel.EvidenceLedger, target string) (string, error) {
	if _, err := posemodel.ParseScopeRef(target); err == nil {
		return target, nil
	}
	id := target
	if strings.HasSuffix(target, ".json") {
		clean := filepath.Clean(filepath.FromSlash(target))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("bundle path escapes project root")
		}
		id = strings.TrimSuffix(filepath.Base(clean), ".json")
	}
	bundle, err := evidence.LoadReviewBundle(id)
	if err != nil {
		return "", err
	}
	return bundle.Payload.Scope.Ref, nil
}

// resolveReviewAttestBundle names the bundle an attestation is about. A scope
// ref means its current sealed bundle; an explicit bundle id or path means
// that bundle, as named. Whether a named bundle is still the current subject
// is not decided here: the domain writer refuses the approval of a superseded
// or stale bundle among its other blockers, and records a legitimate negative
// about it, exactly as it does for the Store and a signed import (spec
// pose-review-approval-domain-preflight R4, R5, R7).
func resolveReviewAttestBundle(bundles posemodel.BundlePreparation, evidence posemodel.EvidenceLedger, target string) (*posemodel.ReviewBundle, error) {
	if _, err := posemodel.ParseScopeRef(target); err == nil {
		bundle, err := bundles.CurrentReviewBundle(target)
		if err != nil {
			return nil, err
		}
		if bundle == nil {
			return nil, fmt.Errorf("scope has no current sealed bundle")
		}
		return bundle, nil
	}
	id := target
	if strings.HasSuffix(target, ".json") {
		clean := filepath.Clean(filepath.FromSlash(target))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return nil, fmt.Errorf("bundle path escapes project root")
		}
		id = strings.TrimSuffix(filepath.Base(clean), ".json")
	}
	bundle, err := evidence.LoadReviewBundle(id)
	if err != nil {
		return nil, err
	}
	return &bundle, nil
}

func cmdReviewAttest(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) >= 2 && args[0] == "--envelope" {
		apply := false
		if len(args) == 3 && args[2] == "--apply" {
			apply = true
		} else if len(args) != 2 {
			fmt.Fprintln(stderr, "Usage: pose review attest --envelope <project-relative-path> [--apply]")
			return 2
		}
		store := cliGovernedStore(root)
		writer := posemodel.Attestations(store)
		attestation, err := writer.ImportReviewAttestationEnvelope(args[1], apply)
		if reportApprovalRefusal(stdout, stderr, "pose review attest", err) {
			return 1
		}
		if reportCommittedAttestation(posemodel.Evidence(store), stdout, stderr, "pose review attest", attestation, err) {
			return 0
		}
		if err != nil {
			fmt.Fprintf(stderr, "pose review attest: %v\n", err)
			return 1
		}
		// A verified signature is not an admissible approval: the preview
		// reports what the domain writer would refuse (spec
		// pose-review-approval-domain-preflight R6).
		if refusals := writer.PreflightReviewAttestation(attestation, core.SystemClock().Now()); !apply && len(refusals) > 0 {
			reportAttestPreflight(stdout, stderr, "pose review attest", refusals)
			return 1
		}
		fmt.Fprintf(stdout, "review_attestation.envelope=verified\nreview_attestation.id=%s\nreview_attestation.bundle_id=%s\nreview_attestation.apply=%t\n", attestation.AttestationID, attestation.BundleID, apply)
		return 0
	}
	var target, reviewer, decision, expectedPlanDigest string
	var evidence, findings, rawTools, rawCriteria, rawMappings []string
	// Attribution roles are explicit flags and never derived from --reviewer
	// (spec pose-review-attribution-roles).
	var attribution posemodel.ReviewAttribution
	attributed := false
	apply := false
	// A native issuer signs the attestation in place of recording it unsigned
	// (spec pose-native-attestation-issuer).
	var signWith, reviewExecution, implementationPrincipal, implementationExecution, claimTTL, runID, runProof string
	claimAuthority := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--authority":
			claimAuthority = true
		case "--run", "--run-proof", "--sign", "--review-execution", "--implementation-principal", "--implementation-execution", "--claim-ttl":
			if i+1 >= len(args) {
				render(stdout, stderr).Failure("pose review attest: missing option value")
				return 2
			}
			i++
			switch args[i-1] {
			case "--run":
				runID = args[i]
			case "--run-proof":
				runProof = args[i]
			case "--sign":
				signWith = args[i]
			case "--review-execution":
				reviewExecution = args[i]
			case "--implementation-principal":
				implementationPrincipal = args[i]
			case "--implementation-execution":
				implementationExecution = args[i]
			case "--claim-ttl":
				claimTTL = args[i]
			}
		case "--prepared-by", "--concluded-by", "--confirmed-by", "--applied-by", "--confirmation-mode":
			if i+1 >= len(args) {
				render(stdout, stderr).Failure("pose review attest: missing option value")
				return 2
			}
			i++
			attributed = true
			switch args[i-1] {
			case "--prepared-by":
				attribution.PreparedBy = args[i]
			case "--concluded-by":
				attribution.ConcludedBy = args[i]
			case "--confirmed-by":
				attribution.ConfirmedBy = args[i]
			case "--applied-by":
				attribution.AppliedBy = args[i]
			case "--confirmation-mode":
				attribution.ConfirmationMode = args[i]
			}
		case "--reviewer", "--decision", "--evidence", "--finding", "--tool", "--criterion", "--mapping", "--plan-digest":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "pose review attest: missing option value")
				return 2
			}
			i++
			switch args[i-1] {
			case "--reviewer":
				reviewer = args[i]
			case "--decision":
				decision = args[i]
			case "--evidence":
				evidence = append(evidence, args[i])
			case "--finding":
				findings = append(findings, args[i])
			case "--criterion":
				rawCriteria = append(rawCriteria, args[i])
			case "--mapping":
				rawMappings = append(rawMappings, args[i])
			case "--tool":
				rawTools = append(rawTools, args[i])
			case "--plan-digest":
				expectedPlanDigest = args[i]
			}
		case "--apply":
			apply = true
		default:
			if strings.HasPrefix(args[i], "-") || target != "" {
				fmt.Fprintf(stderr, "pose review attest: unexpected argument %q\n", args[i])
				return 2
			}
			target = args[i]
		}
	}
	if target == "" || reviewer == "" || decision == "" || len(evidence) == 0 {
		fmt.Fprintln(stderr, "pose review attest: bundle, reviewer, decision and at least one evidence ref are required")
		return 2
	}
	store := cliGovernedStore(root)
	if runID != "" && (posemodel.DelegationTasks{Root: store.Root}).IsDelegationTaskRun(runID) {
		render(stdout, stderr).Failure("pose review attest: " + strings.TrimPrefix(posemodel.ErrDelegationTaskRun(runID).Error(), "pose: "))
		return 1
	}
	bundle, err := resolveReviewAttestBundle(posemodel.Bundles(store), posemodel.Evidence(store), target)
	if err != nil {
		fmt.Fprintf(stderr, "pose review attest: %v\n", err)
		return 1
	}
	if expectedPlanDigest != "" && expectedPlanDigest != bundle.Payload.Plan.PlanDigest {
		fmt.Fprintf(stderr, "pose review attest: expected plan digest %s, current is %s\n", expectedPlanDigest, bundle.Payload.Plan.PlanDigest)
		return 1
	}
	plan := posemodel.ReviewPlan{Criteria: bundle.Payload.Plan.Criteria, Tools: bundle.Payload.Plan.Tools, Structure: bundle.Payload.Plan.Structure}
	// The flags are decoded here; their admissibility is judged once, by the
	// domain writer every channel shares (spec pose-review-approval-domain-preflight R7).
	tools, err := decodeReviewToolDispositions(plan, rawTools)
	if err != nil {
		fmt.Fprintf(stderr, "pose review attest: %v\n", err)
		return 2
	}
	parsedFindings, err := parseCLIReviewFindings(findings)
	if err != nil {
		fmt.Fprintf(stderr, "pose review attest: %v\n", err)
		return 2
	}
	sort.Strings(evidence)
	criteria, err := reviewCriterionDispositions(plan, evidence, rawCriteria)
	if err != nil {
		fmt.Fprintf(stderr, "pose review attest: %v\n", err)
		return 2
	}
	criteria, err = applyReviewCriterionMappings(plan, criteria, rawMappings)
	if err != nil {
		render(stdout, stderr).Failure(fmt.Sprintf("pose review attest: %v", err))
		return 2
	}
	att := posemodel.ReviewAttestation{BundleID: bundle.BundleID, BundleDigest: bundle.BundleDigest, Reviewer: reviewer, Decision: decision, Criteria: criteria, Tools: tools, EvidenceRefs: evidence, Findings: parsedFindings}
	if runID != "" || runProof != "" {
		if runID == "" || runProof == "" || signWith == "" {
			return usageError(stderr, "pose review attest: --run and --run-proof require each other and --sign")
		}
		att.Run = &posemodel.ReviewRunReference{RunID: runID, ProofID: runProof}
	}
	if attributed {
		attribution.SchemaVersion = posemodel.ReviewAttributionSchemaVersion
		att.Attribution = &attribution
		if attribution.ConfirmedBy != "" {
			// The confirmation is bound to exactly what this command writes.
			attribution.ConfirmationDigest = posemodel.ReviewConfirmationDigest(att)
		}
		if err := posemodel.ValidateReviewAttribution(att); err != nil {
			render(stdout, stderr).Failure(fmt.Sprintf("pose review attest: %v", err))
			return 2
		}
	}
	if claimAuthority && signWith == "" {
		render(stdout, stderr).Failure("pose review attest: --authority needs --sign <issuer>: a claim is only as good as its signature")
		return 2
	}
	if signWith != "" {
		return signAndRecordAttestation(store.Root, posemodel.Attestations(store), posemodel.Evidence(store), att, signWith, claimAuthority, reviewExecution, implementationPrincipal, implementationExecution, claimTTL, apply, stdout, stderr)
	}
	writer := posemodel.Attestations(store)
	if !apply {
		// The preview runs the domain writer's own admission; apply gets the
		// same answer from the writer itself.
		if refusals := writer.PreflightReviewAttestation(att, core.SystemClock().Now()); len(refusals) > 0 {
			reportAttestPreflight(stdout, stderr, "pose review attest", refusals)
			return 1
		}
		fmt.Fprintf(stdout, "review_attestation.plan=record\nreview_attestation.bundle_id=%s\nreview_attestation.bundle_digest=%s\nreview_attestation.plan_digest=%s\nreview_attestation.apply=false\n", bundle.BundleID, bundle.BundleDigest, bundle.Payload.Plan.PlanDigest)
		return 0
	}
	att, err = writer.RecordReviewAttestation(att, core.SystemClock().Now())
	if reportApprovalRefusal(stdout, stderr, "pose review attest", err) {
		return 1
	}
	if reportCommittedAttestation(posemodel.Evidence(store), stdout, stderr, "pose review attest", att, err) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "pose review attest: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Review attestation recorded: %s\n", filepath.Join(root, filepath.FromSlash(att.Path)))
	return 0
}

// signAndRecordAttestation signs att with a native issuer key and records it
// through the same envelope verification an external issuer's envelope takes,
// so a natively signed attestation is held to exactly the same proof.
func signAndRecordAttestation(root string, writer posemodel.AttestationWriter, ledger posemodel.EvidenceLedger, att posemodel.ReviewAttestation, issuer string, claimAuthority bool, reviewExecution, implementationPrincipal, implementationExecution, claimTTL string, apply bool, stdout, stderr io.Writer) int {
	key, err := posemodel.LoadIssuerKey(root, issuer)
	if err != nil {
		render(stdout, stderr).Failure("pose review attest: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	var authority *posemodel.NativeAuthority
	if claimAuthority {
		if reviewExecution == "" {
			render(stdout, stderr).Failure("pose review attest: --authority needs --review-execution <id> naming this review's run")
			return 2
		}
		authority = &posemodel.NativeAuthority{ReviewExecution: reviewExecution, ImplementationPrincipal: implementationPrincipal, ImplementationExecution: implementationExecution}
		if claimTTL != "" {
			ttl, err := time.ParseDuration(claimTTL)
			if err != nil || ttl <= 0 {
				render(stdout, stderr).Failure("pose review attest: --claim-ttl must be a positive duration such as 720h")
				return 2
			}
			authority.TTL = ttl
		}
	}
	now := core.SystemClock().Now()

	envelope, err := writer.SignReviewAttestation(att, key, authority, now)
	if err != nil {
		render(stdout, stderr).Failure("pose review attest: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	// Verify the envelope first: the preflight has to see the attestation as
	// it will be recorded, signature included.
	verified, err := writer.RecordReviewAttestationEnvelope(envelope, false)
	if err != nil {
		render(stdout, stderr).Failure("pose review attest: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	if refusals := writer.PreflightReviewAttestation(verified, now); !apply && len(refusals) > 0 {
		reportAttestPreflight(stdout, stderr, "pose review attest", refusals)
		return 1
	}
	recorded := verified
	if apply {
		recorded, err = writer.RecordReviewAttestationEnvelope(envelope, true)
		if reportApprovalRefusal(stdout, stderr, "pose review attest", err) {
			return 1
		}
		if reportCommittedAttestation(ledger, stdout, stderr, "pose review attest", recorded, err) {
			return 0
		}
		if err != nil {
			render(stdout, stderr).Failure("pose review attest: " + strings.TrimPrefix(err.Error(), "pose: "))
			return 1
		}
	}
	out := render(stdout, stderr)
	out.Field("review_attestation.envelope", "verified")
	out.Field("review_attestation.issuer", key.Name)
	out.Field("review_attestation.pin", key.Pin())
	out.Field("review_attestation.authority", fmt.Sprint(authority != nil))
	out.Field("review_attestation.bundle_id", recorded.BundleID)
	out.Field("review_attestation.apply", fmt.Sprint(apply))
	if apply {
		out.ContractLine("Review attestation recorded: " + recorded.Path)
	}
	return 0
}

// reportAttestPreflight names every reason the verifier would give, so one
// corrected command replaces the attestation that would otherwise have been
// written and then rejected.
func reportAttestPreflight(stdout, stderr io.Writer, command string, refusals []string) {
	render(stdout, stderr).Failure(command + ": verify would reject this attestation, so nothing was written:\n  - " + strings.Join(refusals, "\n  - "))
}

// reportApprovalRefusal renders the domain writer's typed approval refusal
// the same way as the preview, and reports whether err was one. The CLI keeps
// no approval policy of its own (spec pose-review-approval-domain-preflight).
func reportApprovalRefusal(stdout, stderr io.Writer, command string, err error) bool {
	var refusal *posemodel.ReviewApprovalRefusal
	if !errors.As(err, &refusal) {
		return false
	}
	reportAttestPreflight(stdout, stderr, command, refusal.Blockers)
	return true
}

func reportCommittedAttestation(evidence posemodel.EvidenceLedger, stdout, stderr io.Writer, command string, att posemodel.ReviewAttestation, err error) bool {
	var durability *posemodel.PublishDurabilityError
	if err == nil || !errors.As(err, &durability) || att.AttestationID == "" {
		return false
	}
	persisted, readErr := evidence.LoadReviewAttestation(att.AttestationID)
	if readErr != nil || persisted.BundleDigest != att.BundleDigest {
		return false
	}
	out := render(stdout, stderr)
	out.Field("review_attestation.recorded", persisted.AttestationID)
	out.Field("review_attestation.durability", "unconfirmed")
	out.Field("review_attestation.warning", command+": "+durability.Error())
	return true
}

// applyReviewCriterionMappings attaches the reviewer's answers about observed
// structure to the criterion that carries the obligation.
//
// It is a separate flag rather than more pipe-delimited fields on --criterion
// because a mapping is per structural fact, not per criterion: a scope with six
// material facts needs six answers for one criterion, and packing them into one
// value would make the shape of the obligation invisible at the call site.
//
// The failures it refuses here are the ones a reviewer can fix by editing the
// command. Sealing refuses them again, over the artifact the reviewer cannot see.
func applyReviewCriterionMappings(plan posemodel.ReviewPlan, criteria []posemodel.ReviewCriterion, raw []string) ([]posemodel.ReviewCriterion, error) {
	if len(raw) == 0 {
		return criteria, nil
	}
	owners := map[string]bool{}
	for _, criterion := range plan.Criteria {
		if criterion.RequiresStructuralMapping {
			owners[criterion.ID] = true
		}
	}
	facts := map[string]bool{}
	if plan.Structure != nil {
		for _, fact := range plan.Structure.Material {
			facts[fact.ID] = true
		}
	}
	byCriterion := map[string][]posemodel.ReviewCriterionMapping{}
	for _, value := range raw {
		parts := strings.Split(value, "|")
		if len(parts) < 3 || len(parts) > 6 || len(parts) == 5 {
			return nil, fmt.Errorf("mapping must be CRITERION|DELTA|basis-or-disposition|rationale, or CRITERION|DELTA|accepted-risk|rationale|@owner|YYYY-MM-DD")
		}
		id, delta, answer := parts[0], parts[1], parts[2]
		if !owners[id] {
			return nil, fmt.Errorf("mapping names %s, which the sealed plan does not make answerable for observed structure", id)
		}
		if !facts[delta] {
			return nil, fmt.Errorf("mapping names structural fact %q, which the sealed plan does not observe as material", delta)
		}
		mapping := posemodel.ReviewCriterionMapping{Delta: delta}
		if len(parts) >= 4 {
			mapping.Rationale = parts[3]
		}
		if len(parts) == 6 {
			if answer != posemodel.ReviewMappingAcceptedRisk {
				return nil, fmt.Errorf("mapping %s for %s names an owner and review date, which only an accepted-risk disposition carries", delta, id)
			}
			mapping.Owner, mapping.ReviewBy = parts[4], parts[5]
		}
		switch answer {
		case posemodel.ReviewMappingMissingEvidence, posemodel.ReviewMappingNotApplicable, posemodel.ReviewMappingAcceptedRisk:
			// An empty rationale is kept: the domain requires one for an
			// approval and not for a negative (spec
			// pose-review-approval-domain-preflight R4, R7).
			mapping.Disposition = answer
		case posemodel.ReviewMappingMapped:
			return nil, fmt.Errorf("mapping %s for %s must name the basis ref instead of %q", delta, id, answer)
		default:
			mapping.Disposition, mapping.Basis = posemodel.ReviewMappingMapped, answer
		}
		byCriterion[id] = append(byCriterion[id], mapping)
	}
	for i := range criteria {
		if mappings, ok := byCriterion[criteria[i].ID]; ok {
			criteria[i].Mappings = mappings
		}
	}
	return criteria, nil
}

func cmdReviewAutoAttest(root string, args []string, stdout, stderr io.Writer) int {
	var target, reviewer string
	apply := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--reviewer":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "pose review auto-attest: missing option value for --reviewer")
				return 2
			}
			i++
			reviewer = args[i]
		case "--apply":
			apply = true
		default:
			if strings.HasPrefix(args[i], "-") || target != "" {
				fmt.Fprintf(stderr, "pose review auto-attest: unexpected argument %q\n", args[i])
				return 2
			}
			target = args[i]
		}
	}
	if target == "" {
		fmt.Fprintln(stderr, "Usage: pose review auto-attest <bundle-id|scope-ref> [--reviewer <id>] [--apply]")
		return 2
	}
	if reviewer == "" {
		reviewer = "agent:auto-attest"
	}
	store := cliGovernedStore(root)
	// The bundle as named, like `attest`: supersession is the domain's verdict,
	// reported with every other blocker (spec pose-review-approval-domain-preflight R7).
	bundle, err := resolveReviewAttestBundle(posemodel.Bundles(store), posemodel.Evidence(store), target)
	if err != nil {
		fmt.Fprintf(stderr, "pose review auto-attest: %v\n", err)
		return 1
	}
	writer := posemodel.Attestations(store)
	prepared, err := writer.PrepareReviewAttestation(bundle.BundleID, reviewer, core.SystemClock().Now())
	att := prepared.Attestation
	// A complete draft is an approval the writer will judge, so the preview
	// projects that same admission instead of reporting a preparation success
	// the apply would refuse on unchanged inputs (spec
	// pose-review-approval-domain-preflight R5, R7).
	if err == nil && !apply && prepared.Complete {
		if refusals := writer.PreflightReviewAttestation(att, core.SystemClock().Now()); len(refusals) > 0 {
			reportAttestPreflight(stdout, stderr, "pose review auto-attest", refusals)
			return 1
		}
	}
	if err == nil && !apply {
		pendingLines := ""
		for _, item := range prepared.Pending {
			pendingLines += fmt.Sprintf("review_attestation.pending=%s|%s|%s\n", item.Criterion, item.Kind, item.Reason)
		}
		fmt.Fprintf(stdout, "review_attestation.plan=auto-attest\nreview_attestation.bundle_id=%s\nreview_attestation.bundle_digest=%s\nreview_attestation.reviewer=%s\nreview_attestation.criteria_count=%d\nreview_attestation.tools_count=%d\nreview_attestation.pending_count=%d\nreview_attestation.complete=%t\nreview_attestation.apply=false\n%s", bundle.BundleID, bundle.BundleDigest, reviewer, len(att.Criteria), len(att.Tools), len(prepared.Pending), prepared.Complete, pendingLines)
		return 0
	}
	if err != nil {
		// Fall through to the single reporting site below.
	} else if prepared.Complete {
		att, err = writer.RecordReviewAttestation(att, core.SystemClock().Now())
		if reportApprovalRefusal(stdout, stderr, "pose review auto-attest", err) {
			return 1
		}
		if reportCommittedAttestation(posemodel.Evidence(store), stdout, stderr, "pose review auto-attest", att, err) {
			return 0
		}
	} else {
		// Verdict first, then the cause, then the action — and exit 1, because
		// nothing is recorded. Reporting success here is what let a scope look
		// attested while every judged criterion was still unanswered.
		detail := ""
		for _, item := range prepared.Pending {
			detail += fmt.Sprintf("\n  %s: %s", item.Criterion, item.Reason)
		}
		err = fmt.Errorf("%s%s", posemodel.ReviewPendencySummary(bundle.BundleID, prepared.Pending), detail)
	}
	if err != nil {
		fmt.Fprintf(stderr, "pose review auto-attest: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Review attestation auto-recorded: %s\n", filepath.Join(root, filepath.FromSlash(att.Path)))
	return 0
}

func parseCLIReviewFindings(values []string) ([]posemodel.ReviewFinding, error) {
	result := make([]posemodel.ReviewFinding, 0, len(values))
	for _, raw := range values {
		parts := strings.Split(raw, "|")
		if len(parts) < 5 || posemodel.ValidateSlug(parts[0]) != nil {
			return nil, fmt.Errorf("finding must be ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]")
		}
		finding := posemodel.ReviewFinding{ID: parts[0], Severity: parts[1], Disposition: parts[2], Action: parts[3], Evidence: parts[4]}
		if len(parts) > 5 {
			finding.Owner = parts[5]
		}
		if len(parts) > 6 {
			finding.Rationale = parts[6]
		}
		if len(parts) > 7 {
			finding.ReviewBy = parts[7]
		}
		// The accepted limit a within-limit finding falls inside (spec
		// pose-review-declared-limits-followups R3).
		if len(parts) > 8 && parts[2] == "within-limit" {
			finding.Limit = parts[8]
		}
		result = append(result, finding)
	}
	return result, nil
}

func cmdReviewRecord(root string, args []string, stdout, stderr io.Writer) int {
	var ref, reviewer, decision, expectedPlanDigest string
	var evidence, findings, toolDispositions []string
	apply := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--reviewer", "--decision", "--evidence", "--finding", "--plan-digest", "--tool":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "pose review record: missing option value")
				return 2
			}
			i++
			switch args[i-1] {
			case "--reviewer":
				reviewer = args[i]
			case "--decision":
				decision = args[i]
			case "--evidence":
				evidence = append(evidence, args[i])
			case "--finding":
				findings = append(findings, args[i])
			case "--plan-digest":
				expectedPlanDigest = args[i]
			case "--tool":
				toolDispositions = append(toolDispositions, args[i])
			}
		case "--apply":
			apply = true
		default:
			if strings.HasPrefix(args[i], "-") || ref != "" {
				fmt.Fprintf(stderr, "pose review record: unexpected argument %q\n", args[i])
				return 2
			}
			ref = args[i]
		}
	}
	if ref == "" || reviewer == "" || decision == "" || len(evidence) == 0 {
		fmt.Fprintln(stderr, "pose review record: scope, reviewer, decision and at least one evidence ref are required")
		return 2
	}
	allowedDecision := map[string]bool{"approved": true, "approved-with-reservations": true, "changes-requested": true, "rejected": true}
	if !allowedDecision[decision] || strings.ContainsAny(reviewer, "\r\n") {
		fmt.Fprintln(stderr, "pose review record: invalid decision or reviewer")
		return 2
	}
	store := cliGovernedStore(root)
	policy, err := posemodel.ReviewSettingsFor(store.Root, store.FS).GetReviewPolicy()
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	if policy.ReviewBundles {
		verification, verifyErr := posemodel.Verification(store).VerifyReviewBundle(ref)
		if verifyErr != nil {
			fmt.Fprintf(stderr, "pose review record: %v\n", verifyErr)
			return 1
		}
		if verification.Bundle == nil || !verification.Fresh {
			fmt.Fprintln(stderr, "pose review record: bundle policy requires a current sealed bundle; run pose review bundle <scope> --seal")
			return 1
		}
		adapted := append([]string{}, args...)
		for i, value := range adapted {
			if value == ref {
				adapted[i] = verification.Bundle.BundleID
				break
			}
		}
		return cmdReviewAttest(root, adapted, stdout, stderr)
	}
	profile, err := posemodel.ReviewSettingsFor(store.Root, store.FS).ReviewProfileForScope(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	digest, err := posemodel.ScopeDigests(store).ScopeDigest(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	plan, err := posemodel.ReviewPlans(store).ReviewPlan(ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	if len(plan.Blockers) > 0 {
		fmt.Fprintf(stderr, "pose review record: effective review plan is blocked: %s\n", strings.Join(plan.Blockers, "; "))
		return 1
	}
	if expectedPlanDigest != "" && expectedPlanDigest != plan.PlanDigest {
		fmt.Fprintf(stderr, "pose review record: expected plan digest %s, current is %s\n", expectedPlanDigest, plan.PlanDigest)
		return 1
	}
	attemptsRead, err := posemodel.ReviewRecordsFor(store.Root, store.FS).ReadReviewAttempts(ref)
	attempts := attemptsRead.Attempts
	lastAt, lastID := "", ""
	if len(attempts) > 0 {
		lastAt, lastID = attempts[len(attempts)-1].ReviewedAt, attempts[len(attempts)-1].ReviewID
	}
	if lost := attemptsRead.HistoryUncertainAfter(ref, lastAt, lastID); err == nil && len(lost) > 0 {
		// The attempt this one supersedes would be chosen from a history with a hole.
		err = fmt.Errorf("the review history for %s is incomplete (%s); restore or remove the unreadable record before recording", ref, (posemodel.SourceCoverage{Losses: lost}).Describe(""))
	}
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	supersedes := ""
	if len(attempts) > 0 {
		supersedes = attempts[len(attempts)-1].ReviewID
	}
	now := core.SystemClock().Now().UTC().Truncate(time.Second)
	sum := sha256.Sum256([]byte(ref + digest + reviewer + now.Format(time.RFC3339)))
	reviewID := "rvw-" + now.Format("20060102T150405Z") + "-" + hex.EncodeToString(sum[:4])
	sort.Strings(evidence)
	content, err := renderReviewAttempt(reviewID, ref, digest, plan, profile, reviewer, decision, now.Format(time.RFC3339), supersedes, evidence, toolDispositions, findings, policy.SchemaVersion >= 2 && policy.ComponentAware)
	if err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 2
	}
	path := filepath.Join(posemodel.InstancePath(root, "reviews"), reviewID+".md")
	if !apply {
		fmt.Fprintf(stdout, "review.plan=record\nreview.id=%s\nreview.scope=%s\nreview.digest=%s\nreview.plan_digest=%s\nreview.path=%s\nreview.apply=false\n", reviewID, ref, digest, plan.PlanDigest, filepath.ToSlash(strings.TrimPrefix(path, root+string(os.PathSeparator))))
		return 0
	}
	if err := posemodel.ReviewRecord.Write(root, path, []byte(content)); err != nil {
		fmt.Fprintf(stderr, "pose review record: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Review recorded: %s\n", path)
	return 0
}

func renderReviewAttempt(id, scope, digest string, plan posemodel.ReviewPlan, profile posemodel.ReviewProfile, reviewer, decision, reviewedAt, supersedes string, evidence, rawTools, findings []string, componentAware bool) (string, error) {
	tools, err := reviewToolDispositions(plan, rawTools, componentAware)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "---\nschema_version: 1\nreview_id: %s\nscope: %s\nscope_digest: %s\nplan_digest: %s\nprofile: %s\nreviewer: %s\ndecision: %s\nreviewed_at: %s\n", id, scope, digest, plan.PlanDigest, profile.Ref(), reviewer, decision, reviewedAt)
	if supersedes == "" {
		b.WriteString("supersedes:\n")
	} else {
		fmt.Fprintf(&b, "supersedes: %s\n", supersedes)
	}
	fmt.Fprintf(&b, "evidence_refs: [%s]\n---\n\n## Criteria\n", strings.Join(evidence, ", "))
	for _, criterion := range plan.Criteria {
		if !criterion.Required {
			continue
		}
		fmt.Fprintf(&b, "- %s [passed] evidence:%s\n", criterion.ID, reviewCriterionEvidence(criterion, evidence))
	}
	b.WriteString("\n## Tools\n")
	for _, tool := range tools {
		fmt.Fprintf(&b, "- %s [%s]", tool.ID, tool.Disposition)
		if tool.Component != "" {
			fmt.Fprintf(&b, " component:%s", url.QueryEscape(tool.Component))
		}
		if tool.Evidence != "" {
			fmt.Fprintf(&b, " evidence:%s", tool.Evidence)
		}
		if tool.Rationale != "" {
			fmt.Fprintf(&b, " rationale:%s", strings.ReplaceAll(tool.Rationale, " ", "_"))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n## Findings\n")
	for _, raw := range findings {
		parts := strings.Split(raw, "|")
		if len(parts) < 5 || posemodel.ValidateSlug(parts[0]) != nil {
			return "", fmt.Errorf("finding must be ID|severity|disposition|action|evidence")
		}
		fmt.Fprintf(&b, "- %s [%s] severity:%s action:%s evidence:%s", parts[0], parts[2], parts[1], strings.ReplaceAll(parts[3], " ", "_"), strings.ReplaceAll(parts[4], " ", "_"))
		if len(parts) > 5 && parts[5] != "" {
			fmt.Fprintf(&b, " owner:%s", parts[5])
		}
		if len(parts) > 6 && parts[6] != "" {
			fmt.Fprintf(&b, " rationale:%s", strings.ReplaceAll(parts[6], " ", "_"))
		}
		if len(parts) > 7 && parts[7] != "" {
			fmt.Fprintf(&b, " review_by:%s", parts[7])
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// reviewCriterionDispositions builds the attestation's criteria, defaulting each
// required one to `passed` with evidence picked from the refs the reviewer
// supplied, and letting --criterion override that.
//
// The override exists because the engine has always modelled three dispositions
// and this command could only write one. A criterion that genuinely does not
// apply — an accessibility criterion on a change with no user-visible surface —
// had no honest expression here: the reviewer's choices were to claim it passed
// on evidence that does not support it, or to leave the closeout blocked.
// `auto-attest` gained the ability to record `not-applicable` with a rationale;
// a human reviewer should not have fewer options than the automated path.
//
// It decodes the flags and nothing more. Whether an answer is admissible — a
// criterion the plan does not require, a duplicate, an unknown disposition, a
// not-applicable without a reason, a finding the attestation does not record,
// a judgment left unanswered — is the domain writer's verdict, so this command
// reports the same blockers as Store, signed import and MCP, all of them at
// once, and does not hold a negative decision to the approval bar (spec
// pose-review-approval-domain-preflight R4, R7).
func reviewCriterionDispositions(plan posemodel.ReviewPlan, evidence, raw []string) ([]posemodel.ReviewCriterion, error) {
	overrides := map[string][]posemodel.ReviewCriterion{}
	order := []string{}
	for _, value := range raw {
		parts := strings.Split(value, "|")
		if len(parts) < 3 || len(parts) > 4 || posemodel.ValidateSlug(parts[0]) != nil {
			return nil, fmt.Errorf("criterion must be ID|disposition|evidence|rationale")
		}
		disposition := posemodel.ReviewCriterion{ID: parts[0], Disposition: parts[1], Evidence: parts[2]}
		if len(parts) == 4 {
			disposition.Rationale = parts[3]
		}
		if _, seen := overrides[disposition.ID]; !seen {
			order = append(order, disposition.ID)
		}
		overrides[disposition.ID] = append(overrides[disposition.ID], disposition)
	}
	criteria := make([]posemodel.ReviewCriterion, 0, len(plan.Criteria)+len(raw))
	placed := map[string]bool{}
	for _, criterion := range plan.Criteria {
		if !criterion.Required {
			continue
		}
		if answers, ok := overrides[criterion.ID]; ok {
			criteria = append(criteria, answers...)
			placed[criterion.ID] = true
			continue
		}
		// Defaulting to `passed` was this command's other half of the same
		// problem auto-attest had: a criterion the reviewer never mentioned
		// came out approved, citing whichever supplied reference matched. For a
		// criterion a check answers that is a defensible shortcut. For one only
		// a reviewer can answer it states a conclusion nobody reached, so it
		// stays unanswered and the domain names it missing for an approval
		// (spec pose-abm-review-soundness).
		if posemodel.ReviewCriterionKind(criterion) == posemodel.ReviewCriterionKindJudgment {
			continue
		}
		criteria = append(criteria, posemodel.ReviewCriterion{ID: criterion.ID, Disposition: "passed", Evidence: reviewCriterionEvidence(criterion, evidence)})
	}
	// An answer to a criterion the plan does not require is kept, so the domain
	// names it rather than the command silently dropping it.
	for _, id := range order {
		if !placed[id] {
			criteria = append(criteria, overrides[id]...)
		}
	}
	return criteria, nil
}

func reviewToolDispositions(plan posemodel.ReviewPlan, raw []string, componentAware bool) ([]posemodel.ReviewToolDisposition, error) {
	if !componentAware {
		if len(raw) > 0 {
			return nil, fmt.Errorf("tool dispositions require component-aware review policy")
		}
		return nil, nil
	}
	planned := map[string]posemodel.ReviewPlanTool{}
	for _, tool := range plan.Tools {
		planned[cliReviewToolKey(tool.ID, tool.Component)] = tool
	}
	provided := map[string]posemodel.ReviewToolDisposition{}
	for _, value := range raw {
		disposition, err := parseCLIReviewToolDisposition(value)
		if err != nil {
			return nil, err
		}
		key := cliReviewToolKey(disposition.ID, disposition.Component)
		tool, ok := planned[key]
		if !ok {
			return nil, fmt.Errorf("tool disposition does not match effective plan: %s", cliReviewToolLabel(disposition.ID, disposition.Component))
		}
		if _, duplicate := provided[key]; duplicate {
			return nil, fmt.Errorf("duplicate tool disposition: %s", cliReviewToolLabel(disposition.ID, disposition.Component))
		}
		if err := validateCLIReviewToolDisposition(tool, disposition); err != nil {
			return nil, err
		}
		provided[key] = disposition
	}

	result := make([]posemodel.ReviewToolDisposition, 0, len(plan.Tools))
	for _, tool := range plan.Tools {
		key := cliReviewToolKey(tool.ID, tool.Component)
		if disposition, ok := provided[key]; ok {
			result = append(result, disposition)
			continue
		}
		if cliReviewToolHasPrecondition(tool, "review-complete") {
			result = append(result, posemodel.ReviewToolDisposition{ID: tool.ID, Component: tool.Component, Disposition: "deferred", Rationale: "post-review gate"})
			continue
		}
		if tool.Requiredness == "recommended" {
			result = append(result, posemodel.ReviewToolDisposition{ID: tool.ID, Component: tool.Component, Disposition: "not-used", Rationale: "not used during review"})
			continue
		}
		return nil, fmt.Errorf("required review tool %s needs --tool evidence", cliReviewToolLabel(tool.ID, tool.Component))
	}
	return result, nil
}

// decodeReviewToolDispositions is the attestation's counterpart of
// reviewToolDispositions, which the legacy `review record` path keeps because
// no domain writer judges what it writes. It decodes the flags, keeps every
// one in order — unknown and duplicate included, so the domain can name them
// — and fills only the defaults that state no conclusion: a post-review gate
// deferred, a recommended tool not used. A required tool left out stays out,
// and the domain writer names it for an approval (spec
// pose-review-approval-domain-preflight R4, R7).
func decodeReviewToolDispositions(plan posemodel.ReviewPlan, raw []string) ([]posemodel.ReviewToolDisposition, error) {
	result := make([]posemodel.ReviewToolDisposition, 0, len(plan.Tools)+len(raw))
	for _, value := range raw {
		disposition, err := parseCLIReviewToolDisposition(value)
		if err != nil {
			return nil, err
		}
		result = append(result, disposition)
	}
	return posemodel.ReviewToolDefaults(plan.Tools, result), nil
}

func parseCLIReviewToolDisposition(value string) (posemodel.ReviewToolDisposition, error) {
	parts := strings.Split(value, "|")
	if len(parts) < 4 || len(parts) > 5 || posemodel.ValidateSlug(parts[0]) != nil {
		return posemodel.ReviewToolDisposition{}, fmt.Errorf("tool must be ID|component|disposition|evidence|rationale")
	}
	component := parts[1]
	if component == "-" {
		component = ""
	} else if decoded, err := url.QueryUnescape(component); err == nil {
		component = decoded
	}
	disposition := posemodel.ReviewToolDisposition{ID: parts[0], Component: component, Disposition: parts[2], Evidence: parts[3]}
	if len(parts) == 5 {
		disposition.Rationale = parts[4]
	}
	return disposition, nil
}

func validateCLIReviewToolDisposition(tool posemodel.ReviewPlanTool, disposition posemodel.ReviewToolDisposition) error {
	label := cliReviewToolLabel(tool.ID, tool.Component)
	completion := cliReviewToolHasPrecondition(tool, "review-complete")
	switch disposition.Disposition {
	case "passed", "failed":
		parts := strings.SplitN(disposition.Evidence, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return fmt.Errorf("%s review tool %s requires an evidence ref", disposition.Disposition, label)
		}
		if len(tool.EvidenceClasses) > 0 && !containsCLIReviewValue(tool.EvidenceClasses, parts[0]) {
			return fmt.Errorf("review tool %s requires evidence class %s", label, strings.Join(tool.EvidenceClasses, ","))
		}
	case "not-used":
		if tool.Requiredness == "required" && tool.ProducerCoverage != "none" {
			return fmt.Errorf("required review tool %s cannot be not-used", label)
		}
		if disposition.Rationale == "" {
			if tool.Requiredness == "required" {
				return fmt.Errorf("review tool %s has no registered producer and still needs a not-used rationale: ID|component|not-used||<why>", label)
			}
			return fmt.Errorf("recommended review tool %s needs a not-used rationale", label)
		}
	case "deferred":
		// Delivery-gated tools are legitimately deferred when the reviewed
		// scope has no delivery target. The final coverage evaluator receives
		// that scope fact and rejects the same disposition for a target-bearing
		// scope; the CLI must therefore allow the recorded disposition to reach
		// that evaluator instead of requiring fabricated validation evidence.
		deliveryScoped := cliReviewToolHasPrecondition(tool, "delivery-target-declared")
		if !(completion || deliveryScoped) || disposition.Rationale == "" {
			return fmt.Errorf("review tool %s cannot be deferred without a post-review rationale", label)
		}
	default:
		return fmt.Errorf("review tool %s has invalid disposition %q", label, disposition.Disposition)
	}
	return nil
}

func cliReviewToolHasPrecondition(tool posemodel.ReviewPlanTool, expected string) bool {
	return containsCLIReviewValue(tool.Preconditions, expected)
}

func containsCLIReviewValue(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func cliReviewToolKey(id, component string) string {
	return id + "\x00" + component
}

func cliReviewToolLabel(id, component string) string {
	if component == "" {
		return id
	}
	return id + " (component " + component + ")"
}

func reviewCriterionEvidence(criterion posemodel.ReviewPlanCriterion, evidence []string) string {
	for _, class := range criterion.EvidenceClasses {
		prefix := class + ":"
		for _, ref := range evidence {
			if strings.HasPrefix(ref, prefix) {
				return ref
			}
		}
	}
	return evidence[0]
}

func writeFileExclusive(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func cmdClose(root string, args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "--plan" || arg == "--apply" || arg == "--resume" {
			return cmdClosePlan(root, args, stdout, stderr)
		}
	}
	expectedContext := ""
	remaining := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] != "--expect-context" {
			remaining = append(remaining, args[i])
			continue
		}
		if expectedContext != "" || i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
			render(io.Discard, stderr).Failure("pose close: --expect-context requires one digest")
			return 2
		}
		i++
		expectedContext = args[i]
	}
	ref, jsonFlag, ok := parseScopeCheckArgs("close", remaining, stderr)
	if !ok {
		return 2
	}
	// The guarded transition has no JSON result; the flag is refused before
	// anything is read instead of being dropped (spec
	// pose-cli-mcp-operation-results R3).
	if jsonFlag {
		render(io.Discard, stderr).Failure("pose close: --json is taken only by --plan, --apply and --resume; use `pose closeout-check " + ref + " --json` to read the state")
		return 2
	}
	taskRef := ref
	var requested posemodel.ArtifactRef
	if strings.HasPrefix(ref, "xref:") {
		parsed, err := posemodel.ParseArtifactRef(ref)
		if err != nil {
			render(io.Discard, stderr).Failure("pose close: invalid qualified task reference")
			return 2
		}
		requested = parsed
		taskRef = parsed.String()
	} else {
		parsed, err := posemodel.ParseArtifactRef(ref)
		if err != nil {
			render(io.Discard, stderr).Failure("pose close: invalid task reference")
			return 2
		}
		requested = parsed
	}
	context, resolver, currentProject, err := cliAgentContext(root, taskRef)
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: project context unavailable: " + err.Error())
		return 1
	}
	if context.TaskResolution == nil || !context.TaskResolution.Resolved {
		state := "unknown-artifact"
		if context.TaskResolution != nil {
			state = context.TaskResolution.State
		}
		render(io.Discard, stderr).Failure("pose close: task authority cannot close: " + state)
		return 1
	}
	if context.Authority == nil || context.Authority.Kind != requested.Kind {
		render(io.Discard, stderr).Failure("pose close: canonical authority changed")
		return 1
	}
	store, crossProject, err := cliAuthorizedWriteStore(root, context.Authority.Project, resolver, currentProject)
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return 1
	}
	store.Federation.ProjectID = context.Authority.Project
	store.Federation.Resolver = &resolver
	if crossProject && expectedContext == "" {
		render(io.Discard, stderr).Failure("pose close: cross-project write requires --expect-context from pose context")
		return 1
	}
	if expectedContext != "" && context.ContextRevision != expectedContext {
		render(io.Discard, stderr).Failure("pose close: stale-context; rerun pose context and retry")
		return 1
	}
	localRef := scopeRefForArtifact(*context.Authority)
	var guard func() error
	if expectedContext != "" {
		guard = func() error {
			latest, err := posemodel.ResolveAgentProjectContext(resolver, currentProject, taskRef)
			if err != nil || latest.ContextRevision != expectedContext || latest.Authority == nil || latest.Authority.String() != context.Authority.String() {
				return fmt.Errorf("stale-context")
			}
			return nil
		}
	}
	return cmdCloseLocalWithStoreEffect(store, localRef, guard, stdout, stderr, nil)
}

func scopeRefForArtifact(ref posemodel.ArtifactRef) string {
	if ref.Kind == "milestone" {
		return "milestone:" + ref.Slug + "/" + ref.Milestone
	}
	return ref.Kind + ":" + ref.Slug
}

func cmdCloseLocal(root, ref string, guard func() error, stdout, stderr io.Writer) int {
	return cmdCloseLocalWithEffect(root, ref, guard, stdout, stderr, nil)
}

// The pipeline confirms a transition only from the write point, never exit 0
// alone: another execution may have closed the scope since it planned.
func cmdCloseLocalWithEffect(root, ref string, guard func() error, stdout, stderr io.Writer, transitioned func(unsynced error)) int {
	return cmdCloseLocalWithStoreEffect(cliGovernedStore(root), ref, guard, stdout, stderr, transitioned)
}

func cmdCloseLocalWithStoreEffect(store posemodel.ProjectRead, ref string, guard func() error, stdout, stderr io.Writer, transitioned func(unsynced error)) int {
	if scope, parseErr := posemodel.ParseScopeRef(ref); parseErr == nil && scope.Kind == "spec" {
		state, err := cliCloseoutStateForStore(store, ref)
		if err != nil {
			if refusal := cliCloseGovernedPreflightRefusal(store, ref); refusal != nil {
				err = refusal
			}
			render(io.Discard, stderr).Failure("pose close: " + err.Error())
			return 1
		}
		if state.LifecycleDone {
			if !state.Terminal {
				render(io.Discard, stderr).Failure("pose close: terminal verification blocked: " + strings.Join(state.Blockers, "; ") + "; " + state.NextAction)
				return 1
			}
			render(stdout, stderr).Field("close.already-satisfied", ref+"; applicable terminal verifier passed; no transition executed")
			return 0
		}
	}
	var result int
	err := posemodel.WithCloseoutWriteGuard(store, "close.transition", ref, func(guarded posemodel.ProjectRead) error {
		result = cmdCloseLocalWithGuardedStore(guarded.Root, guarded, ref, guard, stdout, stderr, transitioned)
		return nil
	})
	if err != nil {
		if refusal := cliCloseGovernedPreflightRefusal(store, ref); refusal != nil {
			err = refusal
		}
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return 1
	}
	return result
}

// A disabled review bundle policy must not hide an adopted action restriction
// when closeout preflight fails. This local lease permits only a
// refusal: it never substitutes for full root discovery, the guarded closeout
// evaluation, lifecycle lock or CAS required for a successful transition.
func cliCloseGovernedPreflightRefusal(store posemodel.ProjectRead, ref string) error {
	scope, err := posemodel.ParseScopeRef(ref)
	if err != nil || scope.Kind != "spec" {
		return nil
	}
	return posemodel.WithGovernanceWriteGuardForProjects(store, "close.restriction-refusal", nil, func(guarded posemodel.ProjectRead) error {
		policy, err := posemodel.ReviewSettingsFor(guarded.Root, guarded.FS).GetReviewPolicy()
		if err != nil || policy.Enabled || policy.AgencyReadinessVersion != posemodel.AgencyReadinessPolicyVersion {
			return err
		}
		restrictions, err := posemodel.EffectsFor(guarded).GovernedEffectRestrictions(posemodel.PhaseCloseout, []string{scope.Slug})
		if err != nil {
			return err
		}
		messages := make([]string, 0, len(restrictions))
		for _, restriction := range restrictions {
			messages = append(messages, fmt.Sprintf("%s restricts closeout: %s", restriction.Source.Detail, restriction.Message))
		}
		if len(messages) > 0 {
			return fmt.Errorf("action-request-pending: %s", strings.Join(messages, "; "))
		}
		return nil
	})
}

func cmdCloseLocalWithGuardedStore(root string, store posemodel.ProjectRead, ref string, guard func() error, stdout, stderr io.Writer, transitioned func(unsynced error)) int {
	// The gates below judge the artifact as it is now; the transition is
	// published only over those same bytes (spec
	// pose-writer-coordination-and-atomic-publication R4).
	judged := closeTargetDigest(root, store.FS, posemodel.Specs(store), ref)
	state, err := cliCloseoutStateForStore(store, ref)
	if err != nil {
		fmt.Fprintf(stderr, "pose close: %v\n", err)
		return 1
	}
	// Repeating close on an already-done spec is a readonly terminal check,
	// bounded by the same historical contract as closeout-check and the plan.
	if scope, parseErr := posemodel.ParseScopeRef(ref); parseErr == nil && scope.Kind == "spec" && state.LifecycleDone {
		if !state.Terminal {
			render(io.Discard, stderr).Failure("pose close: terminal verification blocked: " + strings.Join(state.Blockers, "; ") + "; " + state.NextAction)
			return 1
		}
		render(stdout, stderr).Field("close.already-satisfied", ref+"; applicable terminal verifier passed; no transition executed")
		return 0
	}
	// Governed effects (spec pose-governed-effect-enforcement): this is the
	// write point of the closeout transition, so an adopted, unsatisfied
	// action request restricting closeout refuses here with its typed cause,
	// whatever else the scope's review says.
	governed := []string{}
	for _, d := range state.Diagnostics {
		if d.Code == "action-request-pending" {
			governed = append(governed, d.Message)
		}
	}
	// A current adjudication that says a question does not hold refuses the
	// closeout (spec pose-delegated-verdict-destinations R1).
	adjudicated := []string{}
	for _, d := range state.Diagnostics {
		if d.Code == posemodel.AdjudicationDoesNotHoldCode {
			adjudicated = append(adjudicated, d.Message)
		}
	}
	if len(adjudicated) > 0 {
		out := render(stdout, stderr)
		for _, message := range adjudicated {
			out.Field("close.refused.adjudication", message)
		}
		out.Failure(fmt.Sprintf("pose close: %d adjudicated question(s) of %s do not hold", len(adjudicated), ref))
		return 1
	}
	if len(governed) > 0 {
		out := render(stdout, stderr)
		for _, message := range governed {
			out.Field("close.refused.action-request-pending", message)
		}
		out.Failure(fmt.Sprintf("pose close: %d action request(s) restrict closeout of %s", len(governed), ref))
		return 1
	}
	scope, _ := posemodel.ParseScopeRef(ref)
	// Under an adopted closeout review policy (spec
	// pose-closeout-review-policy-by-cost-benefit) the close of a milestone or a
	// roadmap publishes a receipt. A receipt already there makes the close a
	// read-only verification; a scope the evaluator cannot decide is refused.
	receiptClose, code := closeoutReceiptPreflight(posemodel.ReviewSettingsFor(store.Root, store.FS), ref, scope, &state, stdout, stderr)
	if code >= 0 {
		return code
	}
	if !closeReviewSatisfied(state) || len(state.Children) > 0 && hasOpenChild(state.Children) {
		fmt.Fprintf(stderr, "pose close: scope is not eligible; next action: %s\n", state.NextAction)
		return 1
	}
	if scope.Kind == "milestone" {
		gate, err := roadmapGate(root, scope.Roadmap, scope.Milestone)
		if err != nil {
			render(stdout, stderr).Failure("pose close: milestone gate failed: " + err.Error())
			return 1
		}
		if blockers := uniqueCLIStrings(gate.blockers); len(blockers) > 0 {
			render(stdout, stderr).Failure("pose close: milestone gate failed: " + strings.Join(blockers, "; "))
			return 1
		}
		label := "Milestone closeout verified"
		if receiptClose != nil {
			judgedState, code := verifyCloseoutPublication(store, ref, *receiptClose, guard, stderr)
			if code != 0 {
				return code
			}
			if code := publishCloseoutReceipt(posemodel.Receipts(store), ref, *receiptClose, judgedState, stdout, stderr); code != 0 {
				return code
			}
			label = "Closed"
		}
		fmt.Fprintf(stdout, "%s: %s\n", label, ref)
		renderCloseNext(render(stdout, stderr), nextCloses(posemodel.Progress(store), ref))
		return 0
	}
	var path string
	if scope.Kind == "spec" {
		sp, err := posemodel.Specs(store).Get(scope.Slug)
		if err != nil {
			fmt.Fprintf(stderr, "pose close: %v\n", err)
			return 1
		}
		if policy, err := posemodel.LoadArtifactPolicyIn(store.FS, root); err != nil {
			fmt.Fprintf(stderr, "pose close: %v\n", err)
			return 1
		} else if policy.Enabled && sp.CreatedAt >= policy.AdoptedAt {
			claims, found, err := posemodel.ParseArtifactClaims(*sp, policy)
			if err != nil || !found || len(claims) == 0 {
				fmt.Fprintf(stderr, "pose close: artifact declaration gate failed: %v\n", err)
				PrintContributorFailureHint(root, stderr, cliLocaleValue())
				return 1
			}
		}
		if policy, err := posemodel.LoadDeliveryPolicyIn(store.FS, root); err != nil {
			fmt.Fprintf(stderr, "pose close: %v\n", err)
			return 1
		} else if policy.Enabled && sp.CreatedAt >= policy.AdoptedAt {
			if graph, graphErr := closeoutDeliveryGraph(store.FS, root, sp.Slug, stderr); graphErr != nil {
				render(io.Discard, stderr).Failure(fmt.Sprintf("pose close: delivery assurance gate failed: %s", graphErr))
				PrintContributorFailureHint(root, stderr, cliLocaleValue())
				return 1
			} else if blockers := deliverySpecBlockersFromGraph(graph, sp.Slug); len(blockers) > 0 {
				fmt.Fprintf(stderr, "pose close: delivery assurance gate failed: %s\n", strings.Join(blockers, "; "))
				PrintContributorFailureHint(root, stderr, cliLocaleValue())
				return 1
			}
		}
		if _, findings, err := posemodel.Amendments(store).InspectAmendmentHistory(*sp); err != nil || len(findings) > 0 {
			render(io.Discard, stderr).Failure(fmt.Sprintf("pose close: amendment history gate failed: %v %s", err, strings.Join(findings, "; ")))
			return 1
		}
		// The exit gate of a spec is its requirement trace: closing marks it
		// done, and a done spec whose promises point at no evidence fails
		// lint. Refusing here keeps `pose close` from producing what the
		// next lint rejects (spec pose-quickstart-real-lifecycle).
		if raw, err := store.FS.ReadFile(sp.Path); err == nil {
			if blockers := posemodel.RequirementTraceCloseoutBlockers(string(raw)); len(blockers) > 0 {
				render(io.Discard, stderr).Failure("pose close: requirement trace gate failed: " + strings.Join(blockers, "; ") + " — declare each under `### Requirement trace`, e.g. `- R1 [satisfied] test:<TestName>`, or [waived: <reason>] / [withdrawn: <reason>]")
				return 1
			}
			// A test: ref must name a test that exists, or the trace points a
			// promise at nothing (spec pose-trace-test-refs-resolve).
			catalog, catalogErr := posemodel.LoadTestCatalogChecked(root)
			if catalogErr != nil {
				render(io.Discard, stderr).Failure("pose close: requirement trace gate incomplete: " + catalogErr.Error())
				return 1
			}
			if unresolved := posemodel.UnresolvedTestRefs(posemodel.ParseRequirementTrace(string(raw)), catalog); len(unresolved) > 0 {
				render(io.Discard, stderr).Failure("pose close: requirement trace gate failed: " + strings.Join(unresolved, "; ") + " names no test in this repository or its submodules — cite the test function, subtest, test title or test file")
				return 1
			}
		}
		path = sp.Path
	} else {
		var gateOut, gateErr bytes.Buffer
		if code := cmdRoadmapCheck(root, []string{scope.Slug, "--strict"}, &gateOut, &gateErr); code != 0 {
			fmt.Fprintf(stderr, "pose close: roadmap gate failed: %s%s", gateErr.String(), gateOut.String())
			return 1
		}
		path = filepath.Join(posemodel.InstancePath(root, "roadmaps"), scope.Slug+".md")
	}
	if closeGatesJudged != nil {
		closeGatesJudged()
	}
	// Start, close and transfer of a spec share its lifecycle lock (R3).
	if scope.Kind == "spec" {
		unlock, err := posemodel.LockSpecLifecycle(root, scope.Slug, "close.transition")
		if err != nil {
			var held *posemodel.StartLockError
			if errors.As(err, &held) {
				renderStartLock(render(stdout, stderr), scope.Slug, held)
			}
			render(io.Discard, stderr).Failure("pose close: " + err.Error())
			return 1
		}
		defer unlock()
	}
	// The authorization is judged again inside the protected region: a
	// review that stopped being approved, or an action request that now
	// restricts closeout, while the gates ran does not govern this
	// publication (spec pose-writer-coordination-and-atomic-publication R4).
	if current, err := cliCloseoutStateForStore(store, ref); err != nil {
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return 1
	} else if !(closeReviewSatisfied(current) || receiptClose != nil && !receiptClose.Required) || hasActionRequestPending(current.Diagnostics) || hasDiagnostic(current.Diagnostics, posemodel.AdjudicationDoesNotHoldCode) {
		render(io.Discard, stderr).Failure("pose close: the closeout authorization changed while its gates ran; next action: " + current.NextAction)
		return 1
	}
	if guard != nil {
		if err := guard(); err != nil {
			render(io.Discard, stderr).Failure("pose close: " + err.Error())
			return 1
		}
	}
	if scope.Kind == "spec" {
		sp, err := posemodel.Specs(store).Get(scope.Slug)
		if err != nil {
			render(io.Discard, stderr).Failure("pose close: " + err.Error())
			return 1
		}
		if _, findings, err := posemodel.Amendments(store).InspectAmendmentHistory(*sp); err != nil || len(findings) > 0 {
			render(io.Discard, stderr).Failure(fmt.Sprintf("pose close: amendment history gate failed: %v %s", err, strings.Join(findings, "; ")))
			return 1
		}
	}
	var receiptState posemodel.CloseoutState
	if receiptClose != nil {
		// Judged before the status is published: afterwards the index no
		// longer matches the tree until it is regenerated.
		judgedState, code := verifyCloseoutPublication(store, ref, *receiptClose, nil, stderr)
		if code != 0 {
			return code
		}
		receiptState = judgedState
		// The intent stands from before the status until the receipt: an
		// interruption between them reads as an incomplete close, never as
		// a roadmap closed before adoption.
		if err := posemodel.Receipts(store).PublishCloseoutIntent(ref, *receiptClose, core.SystemClock().Now()); err != nil {
			render(io.Discard, stderr).Failure("pose close: closeout intent not recorded: " + err.Error())
			return 1
		}
	}
	var unsynced error
	if err := applyLifecycleDoneIn(store.FS, path, scope.Kind == "spec", judged); err != nil {
		if errors.Is(err, posemodel.ErrPublishConflict) {
			render(io.Discard, stderr).Failure("pose close: " + err.Error() + "; the gates judged other bytes, so run `pose close " + ref + "` again to judge the current ones")
			return 1
		}
		// The transition took effect and only its durability is unconfirmed: the
		// scope is closed, and refusing here would say otherwise.
		if !errors.Is(err, posemodel.ErrPublishUnsynced) {
			fmt.Fprintf(stderr, "pose close: %v\n", err)
			return 1
		}
		unsynced = err
		render(stdout, stderr).Field("close.unsynced", err.Error())
	}
	if receiptClose != nil {
		// The status is published; the receipt is the terminal marker and
		// comes after it. A failure here leaves the roadmap explicitly
		// incomplete, and the next `pose close` verifies again and publishes.
		if code := publishCloseoutReceipt(posemodel.Receipts(store), ref, *receiptClose, receiptState, stdout, stderr); code != 0 {
			return code
		}
	}
	if transitioned != nil {
		transitioned(unsynced)
	}
	// The close is an activity event (spec pose-activity-events-journal R2).
	if scope, parseErr := posemodel.ParseScopeRef(ref); parseErr == nil && scope.Kind == "spec" {
		warnActivity(stderr, posemodel.Activities(store.Root, store.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecClosed, scope.Slug, map[string]string{"status": "done"}, ref))
	}
	fmt.Fprintf(stdout, "Closed: %s\n", ref)
	renderCloseNext(render(stdout, stderr), nextCloses(posemodel.Progress(store), ref))
	return 0
}

// nextCloses names what the close of a scope leaves reachable: the milestones a
// spec finished, or the roadmap a milestone finished (spec
// pose-milestone-closes-when-reached R3). A failed read is reported in its place,
// since the close itself stands.
func nextCloses(progress specapi.Progress, ref string) []string {
	scope, err := posemodel.ParseScopeRef(ref)
	if err != nil {
		return nil
	}
	next := []string{}
	switch scope.Kind {
	case "spec":
		reached, err := progress.ReachedMilestones(scope.Slug)
		if err != nil {
			return []string{"unavailable: " + err.Error()}
		}
		for _, milestone := range reached {
			next = append(next, "pose close "+milestone)
		}
		roadmaps, err := progress.RoadmapsReachedBy(scope.Slug)
		if err != nil {
			return []string{"unavailable: " + err.Error()}
		}
		for _, roadmap := range roadmaps {
			next = append(next, "pose close roadmap:"+roadmap)
		}
	case "milestone":
		if progress.RoadmapReached(scope.Roadmap) {
			next = append(next, "pose close roadmap:"+scope.Roadmap)
		}
	}
	return next
}

func renderCloseNext(out *cliout.Renderer, next []string) {
	for _, step := range next {
		out.Field("close.next", step)
	}
}

type continuousCloseoutSelection struct {
	SchemaVersion int    `json:"schema_version"`
	Scope         string `json:"scope"`
	StartedAt     string `json:"started_at"`
	Status        string `json:"status"`
}

// continuousStatusData is the payload of `continuous-closeout status`.
type continuousStatusData struct {
	Active   bool `json:"active"`
	Terminal bool `json:"terminal"`
}

// continuousCloseoutStatus reads the persisted selection and its closeout
// state into one result for both renderers.
func continuousCloseoutStatus(root, path string) posemodel.OperationResult {
	result := core.NewOperationResult("continuous-closeout.status", "")
	data := &continuousStatusData{}
	result.Data = data
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		result.Outcome = posemodel.OutcomeCompleted
		return result
	}
	if err != nil {
		result.Fail(posemodel.OutcomeFailed, "", "selection-unreadable", err.Error())
		return result
	}
	var selection continuousCloseoutSelection
	if err := json.Unmarshal(raw, &selection); err != nil || selection.SchemaVersion != 1 || selection.Status != "active" {
		result.Fail(posemodel.OutcomeFailed, "", "selection-invalid", "invalid persisted selection")
		return result
	}
	result.Scope = selection.Scope
	state, err := cliCloseoutState(root, selection.Scope)
	if err != nil {
		result.Fail(posemodel.OutcomeFailed, "", "closeout-state-unavailable", err.Error())
		return result
	}
	data.Active, data.Terminal = true, state.Terminal
	result.Outcome, result.NextAction = posemodel.OutcomeCompleted, state.NextAction
	return result
}

func cmdContinuousCloseout(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"status"}
	}
	path := posemodel.InstancePath(root, "continuous-closeout.json")
	switch args[0] {
	case "start":
		if len(args) < 2 || len(args) > 3 || len(args) == 3 && args[2] != "--apply" {
			fmt.Fprintln(stderr, "Usage: pose continuous-closeout start <scope> [--apply]")
			return 2
		}
		ref := args[1]
		store := cliGovernedStore(root)
		policy, err := posemodel.ReviewSettingsFor(store.Root, store.FS).GetReviewPolicy()
		if err != nil || !policy.Enabled || !policy.ContinuousCloseout {
			fmt.Fprintln(stderr, "pose continuous-closeout: continuous mode is not enabled by review policy")
			return 1
		}
		if _, err := cliCloseoutState(root, ref); err != nil {
			fmt.Fprintf(stderr, "pose continuous-closeout: %v\n", err)
			return 1
		}
		selection := continuousCloseoutSelection{SchemaVersion: 1, Scope: ref, StartedAt: core.SystemClock().Now().UTC().Truncate(time.Second).Format(time.RFC3339), Status: "active"}
		if len(args) == 2 {
			fmt.Fprintf(stdout, "continuous.scope=%s\ncontinuous.apply=false\n", ref)
			return 0
		}
		raw, _ := json.MarshalIndent(selection, "", "  ")
		raw = append(raw, '\n')
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintf(stderr, "pose continuous-closeout: %v\n", err)
			return 1
		}
		if _, err := os.Stat(path); err == nil {
			fmt.Fprintln(stderr, "pose continuous-closeout: an active terminal scope already exists")
			return 1
		}
		if err := writeFileExclusive(path, raw); err != nil {
			fmt.Fprintf(stderr, "pose continuous-closeout: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Continuous closeout started: %s\n", ref)
		return 0
	case "status":
		// status takes only --json (spec pose-cli-mcp-operation-results R3):
		// any other argument is refused rather than ignored.
		jsonOutput := false
		for _, arg := range args[1:] {
			if arg != "--json" {
				fmt.Fprintln(stderr, "Usage: pose continuous-closeout status [--json]")
				return 2
			}
			jsonOutput = true
		}
		result := continuousCloseoutStatus(root, path)
		data, _ := result.Data.(*continuousStatusData)
		if jsonOutput {
			if writeJSON(stdout, result) != 0 {
				return 1
			}
		} else if result.Outcome != posemodel.OutcomeCompleted {
			fmt.Fprintln(stderr, "pose continuous-closeout: "+result.Error.Message)
		} else if !data.Active {
			fmt.Fprintln(stdout, "continuous.active=false")
		} else {
			fmt.Fprintf(stdout, "continuous.active=true\ncontinuous.scope=%s\ncontinuous.terminal=%t\ncontinuous.next_action=%s\n", result.Scope, data.Terminal, result.NextAction)
		}
		// The exit keeps its documented meaning: 1 while an active scope is
		// not terminal. The query itself completed; readiness is in the data.
		if result.Outcome != posemodel.OutcomeCompleted || data.Active && !data.Terminal {
			return 1
		}
		return 0
	case "complete":
		if len(args) != 2 || args[1] != "--apply" {
			fmt.Fprintln(stderr, "Usage: pose continuous-closeout complete --apply")
			return 2
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "pose continuous-closeout: %v\n", err)
			return 1
		}
		var selection continuousCloseoutSelection
		if json.Unmarshal(raw, &selection) != nil {
			fmt.Fprintln(stderr, "pose continuous-closeout: invalid persisted selection")
			return 1
		}
		state, err := cliCloseoutState(root, selection.Scope)
		if err != nil || !state.Terminal {
			fmt.Fprintf(stderr, "pose continuous-closeout: terminal success is not satisfied; next action: %s\n", state.NextAction)
			return 1
		}
		if err := os.Remove(path); err != nil {
			fmt.Fprintf(stderr, "pose continuous-closeout: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Continuous closeout completed: %s\n", selection.Scope)
		return 0
	default:
		fmt.Fprintln(stderr, "Usage: pose continuous-closeout <start|status|complete> [...]")
		return 2
	}
}

func hasOpenChild(children []posemodel.CloseoutState) bool {
	for _, child := range children {
		if !child.Terminal {
			return true
		}
	}
	return false
}

// applyLifecycleDone marks the artifact done. It is published only over the
// bytes with digest judged, the ones the gates read, so an edit made while the
// gates ran is a conflict, never overwritten (spec
// pose-writer-coordination-and-atomic-publication R2/R4).
func applyLifecycleDone(path string, spec bool, judged string) error {
	return applyLifecycleDoneIn(posemodel.NativeFiles(), path, spec, judged)
}

func applyLifecycleDoneIn(files posemodel.Files, path string, spec bool, judged string) error {
	raw, err := files.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(raw)
	if !strings.HasPrefix(text, "---\n") {
		return fmt.Errorf("artifact has no flat frontmatter")
	}
	text = posemodel.ReplaceFrontmatterValue(text, "status", "done")
	if spec {
		text = posemodel.ReplaceFrontmatterValue(text, "completed_at", core.SystemClock().Now().UTC().Format("2006-01-02"))
	}
	expect := posemodel.ExpectBytes(raw, true)
	if judged != "" {
		expect.Digest = judged
	}
	return files.Publish(path, []byte(text), 0o644, posemodel.PublishAuthoritative, expect)
}

// closeTargetDigest is the SHA-256 of the spec or roadmap a close judges, or
// "" when it cannot be resolved here (the gates report why).
func closeTargetDigest(root string, files posemodel.Files, specs specapi.Catalogue, ref string) string {
	scope, err := posemodel.ParseScopeRef(ref)
	if err != nil {
		return ""
	}
	path := ""
	switch scope.Kind {
	case "spec":
		sp, err := specs.Get(scope.Slug)
		if err != nil {
			return ""
		}
		path = sp.Path
	case "roadmap":
		path = filepath.Join(posemodel.InstancePath(root, "roadmaps"), scope.Slug+".md")
	default:
		return ""
	}
	raw, err := posemodel.FilesOrNative(files).ReadFile(path)
	if err != nil {
		return ""
	}
	return posemodel.ExpectBytes(raw, true).Digest
}

// hasActionRequestPending reports a governed action request that restricts
// the closeout.
// hasDiagnostic reports whether diagnostics carry code.
func hasDiagnostic(diagnostics []posemodel.Diagnostic, code string) bool {
	for _, d := range diagnostics {
		if d.Code == code {
			return true
		}
	}
	return false
}

func hasActionRequestPending(diagnostics []posemodel.Diagnostic) bool {
	for _, d := range diagnostics {
		if d.Code == "action-request-pending" {
			return true
		}
	}
	return false
}

// closeGatesJudged, when set, runs after the close gates judged the scope and
// before the protected region. Only tests set it, to change the repository
// at that point.
var closeGatesJudged func()

// closeReviewSatisfied is the review half of close eligibility: an approval,
// or a review the adopted closeout review policy does not require.
func closeReviewSatisfied(state posemodel.CloseoutState) bool {
	return state.Review.Approved || state.Review.CloseoutReview != nil && !state.Review.Required
}

// closeoutReceiptPreflight decides whether this close publishes a receipt.
// It returns the decision to record (nil: legacy close) and an exit code, or
// -1 to go on. A receipt already there makes the close a verification of the
// current terminal contract. A done roadmap with no receipt is the incomplete
// case: its decision is taken again over the current inputs, under the same
// rules as an open scope, so a recorded rejection is never closed over.
func closeoutReceiptPreflight(settings posemodel.ReviewSettings, ref string, scope posemodel.ScopeRef, state *posemodel.CloseoutState, stdout, stderr io.Writer) (*posemodel.CloseoutReviewDecision, int) {
	if scope.Kind != "milestone" && scope.Kind != "roadmap" {
		return nil, -1
	}
	policy, err := settings.GetReviewPolicy()
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return nil, 1
	}
	if !policy.CloseoutReviewAdopted() {
		return nil, -1
	}
	if state.CloseoutReceipt != nil {
		if !state.Terminal {
			render(io.Discard, stderr).Failure("pose close: terminal verification blocked: " + strings.Join(state.Blockers, "; ") + "; " + state.NextAction)
			return nil, 1
		}
		// The gates the close passed are verified again, independently of the
		// policy: a receipt does not stand for a gate that no longer holds.
		if blocker := closeGateBlocker(settings.Root, scope); blocker != "" {
			render(io.Discard, stderr).Failure("pose close: terminal verification blocked: " + blocker)
			return nil, 1
		}
		receipt := state.CloseoutReceipt
		render(stdout, stderr).Field("close.already-satisfied", ref+"; closeout receipt of "+receipt.ClosedAt+" stands (review: "+receipt.Review+"); applicable terminal verifier passed; no transition executed")
		return nil, 0
	}
	decision := state.Review.CloseoutReview
	if decision == nil {
		// No decision: a scope of a roadmap closed before adoption, verified by
		// the contract it was sealed under. It never gets a receipt; for a done
		// roadmap the close is a read-only verification.
		if scope.Kind == "roadmap" && state.LifecycleDone {
			if !state.Terminal {
				render(io.Discard, stderr).Failure("pose close: terminal verification blocked: " + strings.Join(state.Blockers, "; ") + "; " + state.NextAction)
				return nil, 1
			}
			render(stdout, stderr).Field("close.already-satisfied", ref+"; closed before the closeout review policy was adopted; its sealed contract verifies; no transition executed")
			return nil, 0
		}
		return nil, -1
	}
	if !decision.Known {
		render(io.Discard, stderr).Failure("pose close: the closeout review of " + ref + " cannot be decided: " + strings.Join(decision.Diagnostics, "; "))
		return nil, 1
	}
	// An exemption replaces the review's approval, not the other gates: a
	// scope with any blocker, an unknown read view included, does not close.
	if !decision.Required && len(state.Blockers) > 0 && !onlyLifecycleBlockers(state.Blockers) {
		render(io.Discard, stderr).Failure("pose close: " + ref + " is not eligible: " + strings.Join(state.Blockers, "; "))
		return nil, 1
	}
	render(stdout, stderr).Field("close.review", decision.Review()+" ("+decision.PolicyKey+"="+decision.PolicyValue+", "+decision.Reason+")")
	return decision, -1
}

// verifyCloseoutPublication judges the whole authorization once more inside
// the protected region: the same protected decision, the same members and
// associations, and a closeout state still eligible. It returns that state,
// which the receipt is built from.
func verifyCloseoutPublication(store posemodel.ProjectRead, ref string, decision posemodel.CloseoutReviewDecision, guard func() error, stderr io.Writer) (posemodel.CloseoutState, int) {
	if guard != nil {
		if err := guard(); err != nil {
			render(io.Discard, stderr).Failure("pose close: " + err.Error())
			return posemodel.CloseoutState{}, 1
		}
	}
	changed := func(why string) (posemodel.CloseoutState, int) {
		render(io.Discard, stderr).Failure("pose close: the closeout of " + ref + " changed while its gates ran (" + why + "); run `pose close " + ref + "` again")
		return posemodel.CloseoutState{}, 1
	}
	current, err := posemodel.CloseoutPolicyFor(store).CurrentCloseoutDecision(ref)
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return posemodel.CloseoutState{}, 1
	}
	if current.Required != decision.Required || current.Known != decision.Known || current.PolicyValue != decision.PolicyValue ||
		strings.Join(current.Members, ",") != strings.Join(decision.Members, ",") || strings.Join(current.ADRs, ",") != strings.Join(decision.ADRs, ",") {
		return changed("the review decision differs")
	}
	state, err := cliCloseoutStateForStore(store, ref)
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: " + err.Error())
		return posemodel.CloseoutState{}, 1
	}
	if state.CloseoutReceipt != nil {
		return changed("a receipt was published meanwhile")
	}
	if decision.Required && !state.Review.Approved {
		return changed("the required review is no longer approved")
	}
	if !decision.Required && state.Review.Required && !state.LifecycleDone {
		return changed("the review is required again")
	}
	if len(state.Blockers) > 0 && !onlyLifecycleBlockers(state.Blockers) {
		return changed(strings.Join(state.Blockers, "; "))
	}
	return state, 0
}

// publishCloseoutReceipt publishes the receipt of a close from the state the
// protected region judged, then removes the close's intent.
func publishCloseoutReceipt(receipts posemodel.CloseoutReceipts, ref string, decision posemodel.CloseoutReviewDecision, judged posemodel.CloseoutState, stdout, stderr io.Writer) int {
	receipt, err := receipts.NewCloseoutReceipt(ref, decision, judged.Review, judged.ScopeDigest, core.SystemClock().Now())
	if err != nil {
		render(io.Discard, stderr).Failure("pose close: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	if err := receipts.PublishCloseoutReceipt(receipt); err != nil {
		if errors.Is(err, posemodel.ErrPublishUnsynced) {
			render(stdout, stderr).Field("close.unsynced", err.Error())
		} else {
			render(io.Discard, stderr).Failure("pose close: closeout receipt not published: " + err.Error() + "; `pose close " + ref + "` verifies again and publishes it")
			return 1
		}
	}
	if err := receipts.ClearCloseoutIntent(ref); err != nil {
		render(stdout, stderr).Field("close.intent", "the receipt stands; its intent record could not be removed: "+err.Error())
	}
	render(stdout, stderr).Field("close.receipt", "review: "+receipt.Review+"; "+decision.PolicyKey+"="+decision.PolicyValue+"; "+decision.Reason)
	return 0
}

// onlyLifecycleBlockers reports blockers that only say the roadmap's status
// is not done yet: the receipt is published right after that status.
func onlyLifecycleBlockers(blockers []string) bool {
	for _, blocker := range blockers {
		if blocker != "lifecycle status is not done" {
			return false
		}
	}
	return true
}

// closeGateBlocker runs the gate the close of an aggregate scope passed: the
// milestone gate, or the roadmap check with its cut criteria.
func closeGateBlocker(root string, scope posemodel.ScopeRef) string {
	switch scope.Kind {
	case "milestone":
		gate, err := roadmapGate(root, scope.Roadmap, scope.Milestone)
		if err != nil {
			return "milestone gate failed: " + err.Error()
		}
		if blockers := uniqueCLIStrings(gate.blockers); len(blockers) > 0 {
			return "milestone gate failed: " + strings.Join(blockers, "; ")
		}
	case "roadmap":
		var gateOut, gateErr bytes.Buffer
		if code := cmdRoadmapCheck(root, []string{scope.Slug, "--strict"}, &gateOut, &gateErr); code != 0 {
			return "roadmap gate failed: " + strings.TrimSpace(gateErr.String()+gateOut.String())
		}
	}
	return ""
}

// renderWithinLimitFindings shows, in the text output, each finding the
// current review recorded within a declared accepted limit, as the JSON
// does (spec pose-review-declared-limits-followups R6).
func renderWithinLimitFindings(out *cliout.Renderer, prefix string, current *posemodel.ReviewAttempt) {
	if current == nil {
		return
	}
	for _, f := range current.Findings {
		if f.Disposition == "within-limit" {
			out.Field(prefix+".within_limit", fmt.Sprintf("%s limit:%s severity:%s rationale:%s", f.ID, f.Limit, f.Severity, strings.ReplaceAll(f.Rationale, "\n", " ")))
		}
	}
}
