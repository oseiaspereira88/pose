package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func cmdArtifactCheck(root string, args []string, stdout, stderr io.Writer) int {
	var spec, from, to string
	strict, jsonOutput := true, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--spec", "--from", "--to":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose artifact-check --spec <slug> [--from rev --to rev] [--strict|--tolerant] [--json]")
			}
			i++
			switch args[i-1] {
			case "--spec":
				spec = args[i]
			case "--from":
				from = args[i]
			case "--to":
				to = args[i]
			}
		case "--strict":
			strict = true
		case "--tolerant":
			strict = false
		case "--json":
			jsonOutput = true
		default:
			return usageError(stderr, "Usage: pose artifact-check --spec <slug> [--from rev --to rev] [--strict|--tolerant] [--json]")
		}
	}
	store := posemodel.Store{Root: root}
	full, err := posemodel.Specs(store).Get(spec)
	if err != nil {
		writeContractLine(stderr, fmt.Sprintf("pose artifact-check: %v", err))
		return 1
	}
	policy, err := posemodel.LoadArtifactPolicy(root)
	if err != nil {
		writeContractLine(stderr, fmt.Sprintf("pose artifact-check: %v", err))
		return 1
	}
	claims, found, err := posemodel.ParseArtifactClaims(*full, policy)
	if err != nil || !found || len(claims) == 0 {
		fmt.Fprintf(stderr, "pose artifact-check: spec %s has no valid artifact declaration: %v\n", spec, err)
		return 1
	}
	repo := deliveryRepository(nil, root)
	var sets []posemodel.ChangeSet
	if from != "" || to != "" {
		set, err := repo.ResolveChangeSet(spec, from, to)
		if err != nil {
			fmt.Fprintf(stderr, "pose artifact-check: %v\n", err)
			return 1
		}
		sets = append(sets, set)
	} else {
		resolved := delivery.Collector{Repository: deliveryRepository(posemodel.NativeFiles(), root)}
		sets, err = resolved.SpecChangeSets(spec)
		warnUnverifiedPatch(stderr, resolved.Warnings(), spec)
		var changed *delivery.SourceChanged
		if errors.As(err, &changed) {
			render(stdout, stderr).Failure(err.Error())
			return 1
		}
		if err != nil {
			render(stdout, stderr).Failure("pose artifact-check: " + err.Error())
			return 1
		}
		if len(sets) == 0 {
			fmt.Fprintf(stderr, "pose artifact-check: no commits carry POSE-Spec: %s\n", spec)
			return 1
		}
	}
	set := sets[0]
	tracked, err := repo.TrackedPaths()
	if err != nil {
		fmt.Fprintf(stderr, "pose artifact-check: %v\n", err)
		return 1
	}
	// A later removal by another spec is read from every spec's claims and
	// change sets (spec pose-delivery-later-removal R4).
	var op patchRead
	_, all, err := op.collect(posemodel.NativeFiles(), root)
	if err != nil {
		render(stdout, stderr).Failure("pose artifact-check: " + err.Error())
		return 1
	}
	removals := repo.Removals(all.Claims, all.ChangeSets, tracked, all.Gaps, sets...)
	graph := posemodel.BuildDeliveryIntegrityWithJournalIn(posemodel.NativeFiles(), []posemodel.Spec{*full}, claims, sets, tracked, policy, posemodel.LoadArchivedFragments(root), removals, posemodel.LoadRelocationsIn(posemodel.NativeFiles(), root))
	for _, claim := range claims {
		if claim.Action == "none" {
			continue
		}
		paths := []string{claim.Path}
		if claim.Action == "renamed" {
			paths = []string{claim.OldPath, claim.NewPath}
		}
		for _, path := range paths {
			if err := posemodel.ValidateArtifactPath(root, path, false); err != nil {
				severity := policy.Severities["resolvability"]
				if severity == "" {
					severity = "warning"
				}
				graph.Findings = append(graph.Findings, posemodel.NewDeliveryIntegrityFinding("resolvability", severity, spec, path, set.ID, err.Error(), "declare an exact confined tracked file path"))
			}
		}
	}
	sort.Slice(graph.Findings, func(i, j int) bool { return graph.Findings[i].ID < graph.Findings[j].ID })
	if jsonOutput {
		_ = writeJSON(stdout, graph)
	} else {
		// The change set's provenance is what an operator needs first when
		// `observed` exceeds `claims`: which revisions were attributed, and how
		// many commits they span. Hiding it behind --json leaves the default
		// output advising "narrow the attributed change set" without saying what
		// the change set is (spec pose-diagnose-invisible-governance-failures).
		fmt.Fprintf(stdout, "artifact.spec=%s\nartifact.change_set=%s\nartifact.change_set.base=%s\nartifact.change_set.head=%s\nartifact.change_set.commits=%d\nartifact.diff_digest=%s\nartifact.claims=%d\nartifact.observed=%d\nartifact.findings=%d\n",
			spec, set.ID, set.ResolvedBase, set.ResolvedHead, len(set.Commits), set.DiffDigest, len(claims), len(set.Paths), len(graph.Findings))
		// A claim resolved through a release names a path that is no longer
		// there; say where it went, or the pass reads as magic (spec
		// pose-release-archival-attested-by-the-ledger).
		for _, a := range graph.Archivals {
			fmt.Fprintf(stdout, "artifact.archived=%s -> %s (release %s)\n", a.Pending, a.Archived, a.Version)
		}
		for _, finding := range graph.Findings {
			render(stdout, stderr).Finding(cliout.Finding{
				State: cliout.StateFromKey(finding.Severity), Code: finding.Code, Path: finding.Path,
				Message: finding.Message, Remediation: finding.Remediation,
			})
		}
	}
	if strict {
		for _, finding := range graph.Findings {
			if finding.Severity == "error" || finding.Severity == "critical" {
				if !jsonOutput {
					PrintContributorFailureHint(root, stderr, cliLocaleValue())
				}
				return 1
			}
		}
	}
	if deliveryGraph, err := buildCurrentDeliveryGraph(root); err == nil {
		if raw, err := deliveryGraph.IndexJSON(); err == nil {
			refreshDeliveryIndex(root, append(raw, '\n'), stderr)
		}
	}
	return 0
}

type artifactBackfillProposal struct {
	SchemaVersion int                                 `json:"schema_version"`
	DryRun        bool                                `json:"dry_run"`
	Specs         map[string][]posemodel.ObservedPath `json:"specs"`
	Confidence    map[string]string                   `json:"confidence"`
	Conflicts     map[string][]string                 `json:"conflicts"`
}

func cmdArtifactBackfill(root string, args []string, stdout, stderr io.Writer) int {
	apply, confirm, fromGit := false, false, false
	for _, arg := range args {
		switch arg {
		case "--from-git":
			fromGit = true
		case "--apply":
			apply = true
		case "--confirm-spec-edits":
			confirm = true
		default:
			return usageError(stderr, "Usage: pose artifact-backfill --from-git [--apply --confirm-spec-edits]")
		}
	}
	if !fromGit {
		return usageError(stderr, "Usage: pose artifact-backfill --from-git [--apply --confirm-spec-edits]")
	}
	if apply && !confirm {
		fmt.Fprintln(stderr, "pose artifact-backfill: --apply requires --confirm-spec-edits")
		return 2
	}
	store, repo := posemodel.Store{Root: root}, deliveryRepository(nil, root)
	specs, err := posemodel.Specs(store).List("", "")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	proposal := artifactBackfillProposal{SchemaVersion: 1, DryRun: !apply, Specs: map[string][]posemodel.ObservedPath{}, Confidence: map[string]string{}, Conflicts: map[string][]string{}}
	pathOwners := map[string][]string{}
	for _, spec := range specs {
		set, err := repo.ResolveChangeSet(spec.Slug, "", "")
		if err != nil {
			continue
		}
		proposal.Specs[spec.Slug] = set.Paths
		for _, path := range set.Paths {
			value := path.Path
			if path.Action == "renamed" {
				value = path.NewPath
			}
			pathOwners[value] = appendUniqueArtifactString(pathOwners[value], spec.Slug)
		}
	}
	for path, owners := range pathOwners {
		if len(owners) > 1 {
			sort.Strings(owners)
			proposal.Conflicts[path] = owners
		}
	}
	for slug, paths := range proposal.Specs {
		proposal.Confidence[slug] = "high"
		for _, observed := range paths {
			if len(proposal.Conflicts[firstObservedCLIPath(observed)]) > 0 {
				proposal.Confidence[slug] = "ambiguous"
				break
			}
		}
	}
	if !apply {
		return writeJSON(stdout, proposal)
	}
	for slug, paths := range proposal.Specs {
		full, err := posemodel.Specs(store).Get(slug)
		if err != nil {
			return 1
		}
		_, found, parseErr := posemodel.ParseArtifactClaims(*full, posemodel.ArtifactPolicy{})
		if parseErr != nil || found {
			continue
		}
		lines := []string{"\n### Artifacts"}
		for _, observed := range paths {
			value := observed.Path
			if observed.Action == "renamed" {
				value = observed.OldPath + " -> " + observed.NewPath
			}
			if len(proposal.Conflicts[firstObservedCLIPath(observed)]) == 0 {
				lines = append(lines, "- "+observed.Action+": "+value)
			}
		}
		if len(lines) == 1 {
			continue
		}
		// A spec is the lifecycle record: the backfill takes its lifecycle
		// lock and publishes over the bytes it read, so it never reverts a
		// transition or an edit made meanwhile (spec
		// pose-writer-coordination-and-atomic-publication R2/R3).
		unlock, err := posemodel.LockSpecLifecycle(root, slug, "artifact-backfill")
		if err != nil {
			render(io.Discard, stderr).Failure("pose artifact-backfill: " + err.Error())
			return 1
		}
		raw, err := os.ReadFile(full.Path)
		if err != nil {
			unlock()
			return 1
		}
		text := string(raw)
		marker := "\n## 4. Tasks"
		if !strings.Contains(text, marker) {
			unlock()
			continue
		}
		text = strings.Replace(text, marker, strings.Join(lines, "\n")+"\n"+marker, 1)
		err = posemodel.PublishFile(full.Path, []byte(text), 0o644, posemodel.PublishAuthoritative, posemodel.ExpectBytes(raw, true))
		unlock()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	proposal.DryRun = false
	return writeJSON(stdout, proposal)
}

func firstObservedCLIPath(path posemodel.ObservedPath) string {
	if path.Action == "renamed" {
		return path.NewPath
	}
	return path.Path
}

func appendUniqueArtifactString(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// warnUnverifiedPatch says on stderr that spec's own set stands unverified,
// for the commands that judge one spec. Without a spec, every set is named.
func warnUnverifiedPatch(stderr io.Writer, entries []string, spec string) {
	for _, entry := range entries {
		if owner, paths, _ := strings.Cut(entry, "\x00"); strings.HasPrefix(paths, "\x00") && (spec == "" || owner == spec) {
			message, _ := delivery.PatchDriftMessage(entry)
			cliout.NewPlain(stderr, stderr).Hint(message)
		}
	}
}

// closeoutDeliveryGraph is the delivery graph a closeout of spec judges, with
// the warning its own unverified set needs.
func closeoutDeliveryGraph(files posemodel.Files, root, spec string, stderr io.Writer) (posemodel.DeliveryIntegrityGraph, error) {
	var op patchRead
	graph, err := op.buildCurrentDeliveryGraphIn(files, root)
	warnUnverifiedPatch(stderr, op.Warnings(), spec)
	return graph, err
}
