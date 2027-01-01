package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func loadDeliveryProfilesIn(files posemodel.Files, root string) (map[string]posemodel.DeliveryProfile, error) {
	raw, err := files.ReadFile(posemodel.InstancePath(root, "indexes/validation-matrix.json"))
	if err != nil {
		return nil, err
	}
	matrix, err := parseValidationMatrix(raw)
	if err != nil {
		return nil, err
	}
	if err := validateDeliveryMatrixContract(matrix); err != nil {
		return nil, err
	}
	return matrix.DeliveryProfiles, nil
}

// loadDeliveryProfiles reads and writes the filesystem directly; loadDeliveryProfilesIn takes the
// operation's files.
func loadDeliveryProfiles(root string) (map[string]posemodel.DeliveryProfile, error) {
	return loadDeliveryProfilesIn(posemodel.NativeFiles(), root)
}

func collectDeliveryTargetsIn(files posemodel.Files, root string, specs []posemodel.Spec, profiles map[string]posemodel.DeliveryProfile) ([]posemodel.Spec, []posemodel.DeliveryTarget, error) {
	return collectDeliveryTargetsWith(files, root, specs, profiles, posemodel.Specs(posemodel.Store{Root: root, FS: files}).Get)
}

// collectDeliveryTargetsWith is collectDeliveryTargetsIn reading each spec
// through getSpec, so a caller that lints many specs lists the catalogue once.
func collectDeliveryTargetsWith(files posemodel.Files, root string, specs []posemodel.Spec, profiles map[string]posemodel.DeliveryProfile, getSpec func(string) (*posemodel.Spec, error)) ([]posemodel.Spec, []posemodel.DeliveryTarget, error) {
	fullSpecs := make([]posemodel.Spec, 0, len(specs))
	targets := []posemodel.DeliveryTarget{}
	for _, summary := range specs {
		full, err := getSpec(summary.Slug)
		if err != nil {
			return nil, nil, fmt.Errorf("spec:%s: %w", summary.Slug, err)
		}
		parsed, _, err := posemodel.ParseDeliveryTargets(*full)
		if err != nil {
			return nil, nil, fmt.Errorf("spec:%s: %w", summary.Slug, err)
		}
		if err := posemodel.ValidateDeliveryTargetsIn(files, root, parsed, profiles); err != nil {
			return nil, nil, fmt.Errorf("spec:%s: %w", summary.Slug, err)
		}
		fullSpecs = append(fullSpecs, *full)
		targets = append(targets, parsed...)
	}
	return fullSpecs, targets, nil
}

// collectDeliveryTargets reads and writes the filesystem directly; collectDeliveryTargetsIn takes the
// operation's files.
func collectDeliveryTargets(root string, specs []posemodel.Spec, profiles map[string]posemodel.DeliveryProfile) ([]posemodel.Spec, []posemodel.DeliveryTarget, error) {
	return collectDeliveryTargetsIn(posemodel.NativeFiles(), root, specs, profiles)
}

func loadDeliveryValidationResultsIn(files posemodel.Files, root, relative string) ([]posemodel.DeliveryValidationResult, error) {
	if relative == "" {
		return []posemodel.DeliveryValidationResult{}, nil
	}
	if posemodel.ValidateArtifactPathIn(posemodel.NativeFiles(), root, relative, false) != nil || !confinedRelativePath(relative) {
		return nil, fmt.Errorf("validation result path must remain inside project")
	}
	raw, err := files.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if os.IsNotExist(err) {
		return []posemodel.DeliveryValidationResult{}, nil
	}
	if err != nil {
		return nil, err
	}
	return posemodel.ParseDeliveryValidationRunAt(root, raw, relative)
}

// loadSmokeResults reads the verified smoke documents of root; tests replace
// it to exercise the surface check over results they choose.
var loadSmokeResults = func(root string) ([]posemodel.SmokeResult, error) {
	return posemodel.Verdicts(posemodel.Store{Root: root}).SmokeResults()
}

// withSmokeResults adds the results of every verified smoke observation a
// delegated smoke run recorded: evidence of class smoke for the delivery
// targets it exercised (spec pose-delegated-verdict-destinations R2). A
// document that does not verify yields nothing.
func withSmokeResults(root string, results []posemodel.DeliveryValidationResult) []posemodel.DeliveryValidationResult {
	smoke, err := loadSmokeResults(root)
	if err != nil {
		return results
	}
	return appendVerifiedSmokeResults(results, smoke)
}

// withSmokeResultsIn keeps delegated smoke evidence on the same operation
// filesystem as the rest of the delivery projection.
func withSmokeResultsIn(files posemodel.Files, root string, results []posemodel.DeliveryValidationResult) []posemodel.DeliveryValidationResult {
	smoke, err := posemodel.LoadSmokeResultsIn(posemodel.Store{Root: root, FS: files}, root)
	if err != nil {
		return results
	}
	return appendVerifiedSmokeResults(results, smoke)
}

func appendVerifiedSmokeResults(results []posemodel.DeliveryValidationResult, smoke []posemodel.SmokeResult) []posemodel.DeliveryValidationResult {
	for _, doc := range smoke {
		if doc.Verified {
			results = append(results, doc.Results...)
		}
	}
	return results
}

// loadDeliveryValidationResults reads and writes the filesystem directly; loadDeliveryValidationResultsIn takes the
// operation's files.
func loadDeliveryValidationResults(root, relative string) ([]posemodel.DeliveryValidationResult, error) {
	return loadDeliveryValidationResultsIn(posemodel.NativeFiles(), root, relative)
}

func extendCurrentDeliveryGraphIn(files posemodel.Files, root string, base posemodel.DeliveryIntegrityGraph) (posemodel.DeliveryIntegrityGraph, error) {
	policy, err := posemodel.LoadDeliveryPolicyIn(files, root)
	if err != nil {
		return base, err
	}
	// An absent profile index or specs directory used to return here, before a
	// single roadmap was loaded — so `pose roadmap-check` reported zero cut
	// criteria and exited 0 on a repository whose roadmap declared several. A
	// gate that cannot evaluate its criteria was reading as a gate that passed
	// them (spec pose-roadmap-check-reaches-its-gate).
	//
	// Neither absence is a reason to skip the evaluation. Without profiles there
	// are no delivery targets, so a criterion naming one is unresolved — which
	// the criteria loop already reports as `unknown delivery ref`, and which is
	// the honest answer. `check:` and `manual-review:` refs need neither.
	profiles, err := loadDeliveryProfilesIn(files, root)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return base, err
		}
		profiles = map[string]posemodel.DeliveryProfile{}
	}
	store := posemodel.Store{Root: root, FS: files}
	specs, err := posemodel.Specs(store).List("", "")
	if err != nil {
		// errors.Is, not os.IsNotExist: the store wraps the cause, and
		// os.IsNotExist does not unwrap. Reaching this at all is new — the
		// profiles branch above used to return before it.
		if !errors.Is(err, fs.ErrNotExist) {
			return base, err
		}
		specs = nil
	}
	fullSpecs, targets, err := collectDeliveryTargetsIn(files, root, specs, profiles)
	if err != nil {
		return base, err
	}
	results, err := loadDeliveryValidationResultsIn(files, root, policy.ResultsPath)
	results = withSmokeResultsIn(files, root, results)
	if err != nil {
		return base, err
	}
	roadmapSummaries, err := posemodel.Roadmaps(store.Root, store.FS).List()
	if err != nil {
		return base, err
	}
	roadmaps := []posemodel.Roadmap{}
	for _, summary := range roadmapSummaries {
		full, err := posemodel.Roadmaps(store.Root, store.FS).Get(summary.Slug)
		if err != nil {
			return base, err
		}
		roadmaps = append(roadmaps, *full)
	}
	return posemodel.BuildDeliverySurface(base, fullSpecs, targets, results, roadmaps, profiles, policy), nil
}

// extendCurrentDeliveryGraph reads and writes the filesystem directly; extendCurrentDeliveryGraphIn takes the
// operation's files.
func extendCurrentDeliveryGraph(root string, base posemodel.DeliveryIntegrityGraph) (posemodel.DeliveryIntegrityGraph, error) {
	return extendCurrentDeliveryGraphIn(posemodel.NativeFiles(), root, base)
}

func cmdSurfaceCheck(root string, args []string, stdout, stderr io.Writer) int {
	var spec, resultsPath string
	strict, jsonOutput := true, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--spec", "--results":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose surface-check [--spec slug] [--results path] [--strict|--tolerant] [--json]")
			}
			i++
			if args[i-1] == "--spec" {
				spec = args[i]
			} else {
				resultsPath = args[i]
			}
		case "--strict":
			strict = true
		case "--tolerant":
			strict = false
		case "--json":
			jsonOutput = true
		default:
			return usageError(stderr, "Usage: pose surface-check [--spec slug] [--results path] [--strict|--tolerant] [--json]")
		}
	}
	if spec != "" && posemodel.ValidateSlug(spec) != nil {
		fmt.Fprintln(stderr, "pose surface-check: invalid spec slug")
		return 2
	}
	policy, err := posemodel.LoadDeliveryPolicy(root)
	if err != nil {
		fmt.Fprintf(stderr, "pose surface-check: %v\n", err)
		return 1
	}
	if resultsPath != "" {
		if !confinedRelativePath(resultsPath) {
			fmt.Fprintln(stderr, "pose surface-check: results path escapes project")
			return 2
		}
		policy.ResultsPath = filepath.ToSlash(filepath.Clean(resultsPath))
	}
	var op patchRead
	baseSpecs, claims, sets, tracked, artifactPolicy, gaps, err := op.collectArtifactGraphInputsWithGapsIn(posemodel.NativeFiles(), root)
	warnUnverifiedPatch(stderr, op.warnings(), spec)
	if err != nil {
		fmt.Fprintf(stderr, "pose surface-check: %v\n", err)
		return 1
	}
	base := posemodel.BuildDeliveryIntegrityWithJournalIn(posemodel.NativeFiles(), baseSpecs, claims, sets, tracked, artifactPolicy, posemodel.LoadArchivedFragments(root), artifactRemovals(root, claims, sets, tracked, gaps), posemodel.LoadRelocationsIn(posemodel.NativeFiles(), root))
	profiles, err := loadDeliveryProfiles(root)
	if err != nil {
		fmt.Fprintf(stderr, "pose surface-check: %v\n", err)
		return 1
	}
	fullSpecs, targets, err := collectDeliveryTargets(root, baseSpecs, profiles)
	if err != nil {
		fmt.Fprintf(stderr, "pose surface-check: %v\n", err)
		return 1
	}
	results, err := loadDeliveryValidationResults(root, policy.ResultsPath)
	results = withSmokeResults(root, results)
	if err != nil {
		fmt.Fprintf(stderr, "pose surface-check: %v\n", err)
		return 1
	}
	graph := posemodel.BuildDeliverySurface(base, fullSpecs, targets, results, nil, profiles, policy)
	if spec != "" {
		graph = focusSurfaceGraph(graph, spec)
	}
	if jsonOutput {
		_ = writeJSON(stdout, graph)
	} else {
		fmt.Fprintf(stdout, "surface.spec=%s\nsurface.targets=%d\nsurface.results=%d\nsurface.findings=%d\nsurface.provenance_digest=%s\n", spec, len(graph.Deliveries), len(graph.ValidationResults), len(graph.Findings), graph.ProvenanceDigest)
		for _, finding := range graph.Findings {
			render(stdout, stderr).Finding(cliout.Finding{
				State: cliout.StateFromKey(finding.Severity), Code: finding.Code, Path: finding.Path,
				Message: finding.Message, Remediation: finding.Remediation,
			})
		}
	}
	return deliveryFindingExit(graph.Findings, strict)
}

func cmdRoadmapCheck(root string, args []string, stdout, stderr io.Writer) int {
	return cmdRoadmapCheckWithMemoHits(root, args, stdout, stderr, nil)
}

func cmdRoadmapCheckWithMemoHits(root string, args []string, stdout, stderr io.Writer, hits *atomic.Int64) int {
	if len(args) == 0 {
		return usageError(stderr, "Usage: pose roadmap-check <slug> [--strict|--tolerant] [--json]")
	}
	slug := args[0]
	strict, jsonOutput := true, false
	for _, arg := range args[1:] {
		switch arg {
		case "--strict":
			strict = true
		case "--tolerant":
			strict = false
		case "--json":
			jsonOutput = true
		default:
			return usageError(stderr, "Usage: pose roadmap-check <slug> [--strict|--tolerant] [--json]")
		}
	}
	if posemodel.ValidateSlug(slug) != nil {
		fmt.Fprintln(stderr, "pose roadmap-check: invalid roadmap slug")
		return 2
	}
	gate, err := roadmapGateWithMemoHits(root, slug, "", hits)
	if err != nil {
		render(stdout, stderr).Failure("pose roadmap-check: " + err.Error())
		return 1
	}
	roadmap, criteria, federated, blockers, graph := gate.roadmap, gate.criteria, gate.federated, gate.blockers, gate.graph
	warnings := []string{}
	if len(criteria) == 0 {
		warnings = append(warnings, "roadmap declares no cut criteria; this result evaluates member acceptance only")
	}
	result := map[string]any{"schema_version": 1, "roadmap": slug, "status": roadmap.Status, "criteria": criteria, "federated_acceptance": federated, "terminal": len(blockers) == 0, "blockers": uniqueCLIStrings(blockers), "graph_digest": graph.InputDigest, "warnings": warnings}
	if jsonOutput {
		_ = writeJSON(stdout, result)
	} else {
		fmt.Fprintf(stdout, "roadmap.slug=%s\nroadmap.criteria=%d\nroadmap.terminal=%t\n", slug, len(criteria), len(blockers) == 0)
		for _, warning := range warnings {
			render(stdout, stderr).Finding(cliout.Finding{State: cliout.StateWarning, Message: warning})
		}
		for _, blocker := range uniqueCLIStrings(blockers) {
			fmt.Fprintln(stdout, "[BLOCKER] "+blocker)
		}
	}
	if strict && len(blockers) > 0 {
		return 1
	}
	return 0
}

// roadmapGateResult is what a roadmap or milestone gate evaluated.
type roadmapGateResult struct {
	roadmap   *posemodel.Roadmap
	criteria  []posemodel.RoadmapCriterion
	federated posemodel.FederatedRoadmapAcceptanceReport
	blockers  []string
	graph     posemodel.DeliveryIntegrityGraph
}

// roadmapGate evaluates the closeout gate of a roadmap, or of one of its
// milestones when milestone is set. A milestone gate uses the milestone's own
// federated acceptance and members and leaves the roadmap's cut criteria to
// the roadmap, so an open member of a later milestone does not block an
// earlier one. Members owned by another project are judged by federated
// acceptance, which carries their source proof; local closeout cannot read
// them.
func roadmapGate(root, slug, milestone string) (roadmapGateResult, error) {
	return roadmapGateWithMemoHits(root, slug, milestone, nil)
}

func roadmapGateWithMemoHits(root, slug, milestone string, hits *atomic.Int64) (roadmapGateResult, error) {
	result := roadmapGateResult{}
	graph, err := buildCurrentDeliveryGraph(root)
	if err != nil {
		return result, err
	}
	store := posemodel.WithMemoHits(posemodel.Store{Root: root}, hits)
	roadmap, err := posemodel.Roadmaps(store.Root, store.FS).Get(slug)
	if err != nil {
		return result, err
	}
	resolver, project, err := posemodel.EnvironmentArtifactResolver(root, "")
	if err != nil {
		return result, fmt.Errorf("invalid project configuration")
	}
	var federated posemodel.FederatedRoadmapAcceptanceReport
	if milestone == "" {
		federated, err = posemodel.AcceptanceFor(store).FederatedRoadmapAcceptance(project, slug, resolver)
	} else {
		federated, err = posemodel.AcceptanceFor(store).FederatedMilestoneAcceptance(project, slug, milestone, resolver)
	}
	if err != nil {
		return result, fmt.Errorf("federated acceptance: %v", err)
	}
	criteria := []posemodel.RoadmapCriterion{}
	if milestone == "" {
		for _, item := range graph.RoadmapCriteria {
			if item.Roadmap == slug {
				criteria = append(criteria, item)
			}
		}
	}
	blockers := []string{}
	blockers = append(blockers, federated.Blockers...)
	if milestone == "" {
		_, problems := posemodel.ParseRoadmapCriteria(*roadmap)
		blockers = append(blockers, problems...)
	}
	for _, criterion := range criteria {
		if !criterion.Passed {
			blockers = append(blockers, criterion.ID+": "+strings.Join(criterion.Reasons, "; "))
		}
		for _, ref := range criterion.Refs {
			if !strings.HasPrefix(ref, "manual-review:") {
				continue
			}
			relative := strings.TrimPrefix(ref, "manual-review:")
			if posemodel.ValidateArtifactPathIn(posemodel.NativeFiles(), root, relative, false) != nil || !confinedRelativePath(relative) {
				blockers = append(blockers, criterion.ID+": manual review escapes project")
				continue
			}
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(relative))); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				blockers = append(blockers, criterion.ID+": manual review does not resolve: "+relative)
			}
		}
	}
	for _, finding := range graph.Findings {
		if finding.Path == slug && (finding.Severity == "error" || finding.Severity == "critical") {
			blockers = append(blockers, finding.Code+": "+finding.Message)
		}
	}
	found := milestone == ""
	for _, candidate := range roadmap.Milestones {
		if milestone != "" && candidate.ID != milestone {
			continue
		}
		found = true
		for _, member := range candidate.Specs {
			// The member as the closeout review policy counts it: a local
			// member a transfer moved is judged at its destination, and an
			// external one by federated acceptance (review round 6, N24).
			local, external, unresolved := posemodel.AggregateFor(store).CloseoutMemberTarget(member)
			if unresolved != "" {
				blockers = append(blockers, "member spec is not resolvable: "+unresolved)
				continue
			}
			if external {
				continue
			}
			state, err := posemodel.Closeouts(store).GetCloseoutState("spec:" + local)
			if err != nil || !state.Terminal {
				blockers = append(blockers, "member spec is not terminal: "+member)
			}
		}
	}
	if !found {
		return result, fmt.Errorf("milestone %s not found in roadmap %s", milestone, slug)
	}
	result.roadmap, result.criteria, result.federated, result.blockers, result.graph = roadmap, criteria, federated, blockers, graph
	return result, nil
}

// focusSurfaceGraph narrows a graph to one spec without consuming it.
//
// It used to filter into `graph.Deliveries[:0]` and `graph.Findings[:0]`. The graph
// arrives by value, which reads as a copy and is not one for a slice: those writes
// went through the caller's backing array, so focusing truncated the graph the
// caller still held and a second focus saw the residue of the first. That is why
// the graph could only ever be built for one spec at a time, and rebuilding it per
// spec is what made `check --strict` spend 600 of its 635 seconds in
// checkDeliveryContracts on this repository.
func focusSurfaceGraph(graph posemodel.DeliveryIntegrityGraph, spec string) posemodel.DeliveryIntegrityGraph {
	deliveries := []posemodel.DeliveryTarget{}
	refs := map[string]bool{}
	for _, target := range graph.Deliveries {
		if target.Spec == spec {
			deliveries = append(deliveries, target)
			refs[target.Ref] = true
		}
	}
	graph.Deliveries = deliveries
	findings := []posemodel.DeliveryIntegrityFinding{}
	for _, finding := range graph.Findings {
		if finding.Spec == spec || refs[finding.Path] {
			findings = append(findings, finding)
		}
	}
	graph.Findings = findings
	paths := map[string][]string{}
	for ref := range refs {
		paths[ref] = graph.Paths[ref]
	}
	graph.Paths = paths
	return graph
}

func deliveryFindingExit(findings []posemodel.DeliveryIntegrityFinding, strict bool) int {
	if strict {
		for _, finding := range findings {
			if finding.Severity == "error" || finding.Severity == "critical" {
				return 1
			}
		}
	}
	return 0
}

func deliverySpecBlockers(root, slug string) []string {
	graph, err := buildCurrentDeliveryGraph(root)
	if err != nil {
		return []string{err.Error()}
	}
	return deliverySpecBlockersFromGraph(graph, slug)
}

// deliverySpecBlockersFromGraph is the same check over a graph the caller already
// built. A caller looping over specs builds once and focuses many times; the graph
// depends on the repository, never on the slug.
func deliverySpecBlockersFromGraph(graph posemodel.DeliveryIntegrityGraph, slug string) []string {
	graph = focusSurfaceGraph(graph, slug)
	blockers := []string{}
	for _, finding := range graph.Findings {
		if finding.Severity == "error" || finding.Severity == "critical" {
			msg := finding.Code
			if finding.Path != "" {
				msg += " [" + finding.Path + "]"
			}
			msg += ": " + finding.Message
			if finding.Remediation != "" {
				msg += " (" + finding.Remediation + ")"
			}
			blockers = append(blockers, msg)
		}
	}
	return uniqueCLIStrings(blockers)
}
func uniqueCLIStrings(values []string) []string {
	sort.Strings(values)
	out := []string{}
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}

// lintDeliveryTargetProblems checks one spec's delivery targets with the code
// pose index runs: the profiles of the validation matrix, an empty catalog
// when the matrix is absent, and the spec read as the index reads it, so lint
// and index agree on every target (spec
// pose-lint-spec-validates-delivery-profiles). A root without specs is not a
// project, and nothing is checked.
func lintDeliveryTargetProblems(root, slug string) []string {
	return lintDeliveryTargetProblemsWith(root, slug, lintCatalogFor(root).getSpec)
}

func lintDeliveryTargetProblemsWith(root, slug string, lookup func(string) (*posemodel.Spec, error)) []string {
	files := posemodel.NativeFiles()
	if _, err := os.Stat(posemodel.InstancePath(root, "specs")); err != nil {
		return nil
	}
	profiles, err := loadDeliveryProfilesIn(files, root)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return []string{fmt.Sprintf("delivery profiles: %v", err)}
		}
		profiles = map[string]posemodel.DeliveryProfile{}
	}
	if _, _, err := collectDeliveryTargetsWith(files, root, []posemodel.Spec{{Slug: slug}}, profiles, lookup); err != nil {
		return []string{fmt.Sprintf("delivery targets: %v", err)}
	}
	return nil
}
