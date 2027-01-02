package federation

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// Preview plans a transfer without writing anything.
func (t Transfers) Preview(request SpecTransferRequest, effectiveDate string) (SpecTransferPlan, error) {
	plan := SpecTransferPlan{SchemaVersion: SpecTransferSchemaVersion, Request: request}
	terminal := request.Mode == SpecTransferModeReconcileTerminal
	if request.Mode != "" && !terminal {
		return plan, transferError("unsupported-transfer-mode")
	}
	if terminal {
		plan.SchemaVersion = SpecReconcileSchemaVersion
	} else {
		for _, mapping := range request.Mappings {
			if mapping.DestinationRef != "" || mapping.Rationale != "" {
				return plan, transferError("requirement-map-fields-need-reconcile-terminal")
			}
		}
	}
	if t.Open == nil {
		return plan, transferError("project-registry-unavailable")
	}
	if err := validateTransferIdentity(request.Source); err != nil {
		return plan, err
	}
	if err := validateTransferIdentity(request.Destination); err != nil {
		return plan, err
	}
	if request.Source == request.Destination || request.Source.Project == request.Destination.Project {
		return plan, transferError("source-and-destination-must-be-distinct-projects")
	}
	if effectiveDate == "" {
		effectiveDate = t.Now().UTC().Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, effectiveDate); err != nil {
		return plan, transferError("invalid-effective-date")
	}
	plan.EffectiveDate = effectiveDate
	plan.Request.Mappings = canonicalRequirementMappings(request.Mappings)
	plan.Mappings = append([]SpecTransferRequirementMapping{}, plan.Request.Mappings...)

	projectRoots := map[string]TransferProject{}
	registryBlockers := []string{}
	projectIDs := t.Projects()
	if len(projectIDs) > maxSpecTransferProjects {
		registryBlockers = append(registryBlockers, "project-registry-limit:256")
		projectIDs = projectIDs[:maxSpecTransferProjects]
	}
	for _, id := range projectIDs {
		if !t.authorized(id) {
			registryBlockers = append(registryBlockers, "unresolved-project:"+id)
			continue
		}
		project, err := t.Open(id)
		if err != nil {
			registryBlockers = append(registryBlockers, "unavailable-project:"+id)
			continue
		}
		projectRoots[id] = project
	}
	for _, id := range []string{request.Source.Project, request.Destination.Project} {
		if !t.authorized(id) {
			return plan, transferError("unauthorized-project")
		}
		project, err := t.Open(id)
		if err != nil {
			return plan, transferError("unavailable-project")
		}
		projectRoots[id] = project
	}

	sourceProject := projectRoots[request.Source.Project]
	destinationProject := projectRoots[request.Destination.Project]
	if core.SameRoot(osFiles{}, sourceProject.Root, destinationProject.Root) {
		return plan, transferError("source-and-destination-must-be-distinct-projects")
	}
	if err := sourceProject.Capable(); err != nil {
		return plan, err
	}
	if err := destinationProject.Capable(); err != nil {
		return plan, err
	}
	sourceSpec, err := sourceProject.Spec(request.Source.Slug)
	if err != nil {
		return plan, transferError("source-spec-unavailable")
	}
	if sourceSpec.Status != "draft" && sourceSpec.Status != "in-progress" && sourceSpec.Status != "blocked" {
		return plan, transferError("source-spec-not-transferable")
	}
	sourcePath, sourceRaw, err := transferSpecFile(sourceProject.Root, sourceSpec)
	if err != nil {
		return plan, err
	}
	if err := t.identityPath(sourceProject.Root, request.Source.Slug, sourcePath); err != nil {
		return plan, err
	}
	if err := transferPathClean(osFiles{}, sourceProject.Root, sourcePath); err != nil {
		return plan, err
	}
	if t.records(sourceProject).redirected(request.Source.Slug) {
		return plan, transferError("source-already-redirected")
	}
	if _, active := t.records(sourceProject).Incomplete(request.Source); active {
		return plan, transferError("transfer-in-progress")
	}

	destinationSpec, destErr := destinationProject.Spec(request.Destination.Slug)
	destinationExists := destErr == nil
	if destErr != nil {
		if errors.Is(destErr, ErrSpecConflict) {
			return plan, transferError("destination-identity-conflict")
		}
		if !errors.Is(destErr, ErrSpecAbsent) {
			return plan, transferError("destination-spec-unavailable")
		}
	}
	var destinationPath, destinationRaw string
	if terminal {
		if !destinationExists || destinationSpec.Status != "done" {
			return plan, transferError("destination-spec-not-terminal")
		}
		if !destinationProject.Terminal(request.Destination.Slug) {
			return plan, transferError("destination-closeout-not-terminal")
		}
	}
	if destinationExists {
		if !terminal && !validTransferLifecycle(destinationSpec.Status) {
			return plan, transferError("destination-spec-not-reconcilable")
		}
		destinationPath, destinationRaw, err = transferSpecFile(destinationProject.Root, destinationSpec)
		if err != nil {
			return plan, err
		}
		if err := t.identityPath(destinationProject.Root, request.Destination.Slug, destinationPath); err != nil {
			return plan, err
		}
		if err := transferPathClean(osFiles{}, destinationProject.Root, destinationPath); err != nil {
			return plan, err
		}
		if _, active := t.records(destinationProject).Incomplete(request.Destination); active {
			return plan, transferError("transfer-in-progress")
		}
	} else {
		if err := t.identityAbsent(destinationProject.Root, request.Destination.Slug); err != nil {
			return plan, err
		}
		destinationPath = t.Layout.Rel(destinationProject.Root, "specs/"+effectiveDate+"-"+request.Destination.Slug+".md")
		destinationRaw, err = t.renderSpec(sourceRaw, sourceSpec, request.Source.Project, request.Destination.Slug, "blocked")
		if err != nil {
			return plan, err
		}
	}

	sourceReqs := RequirementIDs(sourceSpec.Body)
	var destinationReqs []string
	if destinationExists {
		destinationReqs = RequirementIDs(destinationSpec.Body)
	} else {
		destinationReqs = append([]string{}, sourceReqs...)
	}
	if terminal {
		if err := t.validateTerminalMap(sourceReqs, destinationReqs, plan.Mappings); err != nil {
			return plan, err
		}
	} else if err := validateRequirementMap(sourceReqs, destinationReqs, plan.Mappings); err != nil {
		return plan, err
	}

	finalStatus := sourceSpec.Status
	if destinationExists {
		finalStatus = destinationSpec.Status
	}
	for _, mapping := range plan.Mappings {
		if !terminal && (mapping.Disposition == "reformulated" || mapping.Disposition == "pending") {
			plan.RequiresFreshEvidence = true
		}
	}
	// `blocked` here is a technical guard, not an outcome: the destination
	// cannot proceed until fresh evidence exists, and it leaves the state
	// when it does. That is the operational meaning the lifecycle gives the
	// status everywhere (spec pose-blocked-semantics-alignment); removing it
	// needs a replacement guard first.
	if plan.RequiresFreshEvidence {
		finalStatus = "blocked"
	}

	sourceRevision, err := sourceProject.Revision()
	if err != nil {
		return plan, transferError("source-revision-unavailable")
	}
	destinationRevision, err := destinationProject.Revision()
	if err != nil {
		return plan, transferError("destination-revision-unavailable")
	}
	plan.Source, plan.Destination = request.Source, request.Destination
	plan.SourceRevision, plan.DestinationRevision = sourceRevision, destinationRevision
	plan.SourceDigest, plan.DestinationExists = core.DigestHex([]byte(sourceRaw)), destinationExists
	plan.DestinationDigest = core.DigestHex([]byte(destinationRaw))
	plan.SourcePath, plan.DestinationPath = filepath.ToSlash(sourcePath), filepath.ToSlash(destinationPath)
	plan.SourceStatus = sourceSpec.Status
	plan.DestinationStatus = ""
	if destinationExists {
		plan.DestinationStatus = destinationSpec.Status
	}
	plan.FinalDestinationStatus = finalStatus
	plan.DestinationStageDigest = core.DigestHex([]byte(t.Text.SetLifecycle(destinationRaw, request.Destination.Slug, "blocked")))
	plan.DestinationFinalDigest = core.DigestHex([]byte(t.Text.SetLifecycle(destinationRaw, request.Destination.Slug, finalStatus)))
	if terminal {
		// The executor is never written: staging and activation only prove
		// it is still the reviewed, closed file the plan was made against.
		plan.DestinationStageDigest, plan.DestinationFinalDigest = plan.DestinationDigest, plan.DestinationDigest
	}
	plan.SourceStubDigest = core.DigestHex([]byte(RedirectStub(request.Source, request.Destination)))
	plan.SourceRedirectDigest = core.DigestHex(redirectBytes(request.Source, request.Destination, ""))

	actions, err := transferActionDispositions(sourceProject, request.Source)
	if err != nil {
		return plan, err
	}
	plan.ActionRequests = actions

	impacts, blockers, err := t.impacts(projectRoots, request.Source, request.Destination)
	if err != nil {
		return plan, err
	}
	plan.ImpactedReferences, plan.Blockers = impacts, uniqueStrings(append(blockers, registryBlockers...))
	projects := map[string]bool{request.Source.Project: true, request.Destination.Project: true}
	for _, impact := range impacts {
		projects[impact.ProjectID] = true
	}
	for projectID := range projects {
		project := projectRoots[projectID]
		if project.Root == "" {
			plan.Blockers = append(plan.Blockers, "unresolved-project:"+projectID)
			continue
		}
		revision, err := project.Revision()
		if err != nil {
			plan.Blockers = append(plan.Blockers, "revision-unavailable:"+projectID)
			continue
		}
		plan.ProjectRevisions = append(plan.ProjectRevisions, SpecTransferProjectRevision{ProjectID: projectID, Revision: revision})
		if err := project.Capable(); err != nil {
			plan.Blockers = append(plan.Blockers, "capability-not-adopted:"+projectID)
		}
	}
	if len(projects) > maxSpecTransferProjects {
		return plan, transferError("affected-project-limit")
	}
	plan.AffectedProjects = make([]string, 0, len(projects))
	for projectID := range projects {
		plan.AffectedProjects = append(plan.AffectedProjects, projectID)
	}
	sort.Strings(plan.AffectedProjects)
	sort.Slice(plan.ProjectRevisions, func(i, j int) bool { return plan.ProjectRevisions[i].ProjectID < plan.ProjectRevisions[j].ProjectID })
	sort.Slice(plan.ImpactedReferences, func(i, j int) bool {
		a, b := plan.ImpactedReferences[i], plan.ImpactedReferences[j]
		if a.ProjectID != b.ProjectID {
			return a.ProjectID < b.ProjectID
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Owner.String() < b.Owner.String()
	})
	sort.Strings(plan.Blockers)
	plan.OperationID = OperationID(plan)
	plan.SourceRedirectDigest = core.DigestHex(PlanRedirect(plan))
	plan.Digest = PlanDigest(plan)
	return plan, nil
}

func transferSpecFile(root string, spec TransferSpec) (string, string, error) {
	if spec.Path == "" {
		return "", "", transferError("spec-path-unavailable")
	}
	if !pathWithin(osFiles{}, root, spec.Path) {
		return "", "", transferError("path-escape")
	}
	info, err := os.Lstat(spec.Path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() || info.Size() > maxSpecTransferArtifactBytes {
		return "", "", transferError("unsupported-spec-layout")
	}
	raw, err := os.ReadFile(spec.Path)
	if err != nil {
		return "", "", transferError("spec-content-unavailable")
	}
	rel, err := filepath.Rel(root, spec.Path)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", transferError("path-escape")
	}
	return filepath.ToSlash(rel), string(raw), nil
}

func (t Transfers) identityPath(root, slug, selectedPath string) error {
	candidates, err := t.identityCandidates(root, slug)
	if err != nil {
		return err
	}
	if len(candidates) != 1 || candidates[0] != selectedPath {
		return transferError("spec-identity-conflict")
	}
	return nil
}

func (t Transfers) identityAbsent(root, slug string) error {
	candidates, err := t.identityCandidates(root, slug)
	if err != nil {
		return err
	}
	if len(candidates) != 0 {
		return transferError("destination-identity-conflict")
	}
	return nil
}

func (t Transfers) identityCandidates(root, slug string) ([]string, error) {
	entries, err := os.ReadDir(t.path(root, "specs"))
	if err != nil {
		return nil, transferError("spec-index-unavailable")
	}
	candidates := []string{}
	for _, entry := range entries {
		name := entry.Name()
		candidateSlug := name
		if strings.HasSuffix(strings.ToLower(name), ".md") {
			candidateSlug = strings.TrimSuffix(name, filepath.Ext(name))
		}
		if core.SpecFileSlug(candidateSlug) != slug {
			continue
		}
		path := filepath.Join(t.path(root, "specs"), name)
		if entry.IsDir() {
			if _, statErr := os.Lstat(filepath.Join(path, "spec.md")); statErr == nil {
				path = filepath.Join(path, "spec.md")
			}
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil, transferError("path-escape")
		}
		candidates = append(candidates, filepath.ToSlash(rel))
	}
	return candidates, nil
}

func (t Transfers) impacts(projects map[string]TransferProject, source, destination core.ArtifactRef) ([]SpecTransferImpact, []string, error) {
	byFile := map[string]*SpecTransferImpact{}
	blockers := []string{}
	add := func(projectID string, owner core.ArtifactRef, path string, refs []string) error {
		if len(refs) == 0 {
			return nil
		}
		key := projectID + "\x00" + path
		impact := byFile[key]
		if impact == nil {
			rel, err := filepath.Rel(projects[projectID].Root, path)
			if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return transferError("path-escape")
			}
			info, err := os.Lstat(path)
			if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > maxSpecTransferArtifactBytes {
				blockers = append(blockers, "reference-unavailable:"+owner.String())
				return nil
			}
			before, err := os.ReadFile(path)
			if err != nil {
				blockers = append(blockers, "reference-unavailable:"+owner.String())
				return nil
			}
			if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, projects[projectID].Root, path) {
				return transferError("path-escape")
			}
			impact = &SpecTransferImpact{ProjectID: projectID, Owner: owner, Path: filepath.ToSlash(rel), BeforeDigest: core.DigestHex(before), To: destination.String()}
			byFile[key] = impact
			if len(byFile) > maxSpecTransferImpacts {
				blockers = append(blockers, "reference-inventory-limit:10000")
				delete(byFile, key)
				return nil
			}
		}
		impact.From = append(impact.From, refs...)
		return nil
	}
	projectIDs := make([]string, 0, len(projects))
	for projectID := range projects {
		projectIDs = append(projectIDs, projectID)
	}
	sort.Strings(projectIDs)
	for _, projectID := range projectIDs {
		project := projects[projectID]
		if _, err := os.Stat(filepath.Join(project.Root, core.InstanceDirectory)); err != nil {
			blockers = append(blockers, "unavailable-project:"+projectID)
			continue
		}
		specs, err := project.Specs()
		if err != nil {
			blockers = append(blockers, "unreadable-spec-index:"+projectID)
			continue
		}
		for _, spec := range specs {
			refs := MatchingTransferRefs(projectID, spec.DependsOn, source)
			if len(refs) == 0 {
				continue
			}
			if len(byFile) >= maxSpecTransferImpacts {
				blockers = append(blockers, "reference-inventory-limit:10000")
				break
			}
			if info, err := os.Stat(spec.Path); err != nil || info.IsDir() {
				blockers = append(blockers, "unreadable-reference:"+(core.ArtifactRef{Project: projectID, Kind: "spec", Slug: spec.Slug}).String())
				continue
			}
			if err := add(projectID, core.ArtifactRef{Project: projectID, Kind: "spec", Slug: spec.Slug}, spec.Path, refs); err != nil {
				return nil, nil, err
			}
		}
		roadmaps, err := project.Roadmaps()
		if err != nil {
			blockers = append(blockers, "unreadable-roadmap-index:"+projectID)
			continue
		}
		for _, roadmap := range roadmaps {
			refs := MatchingTransferRefs(projectID, roadmap.Refs, source)
			if len(refs) == 0 {
				continue
			}
			if len(byFile) >= maxSpecTransferImpacts {
				blockers = append(blockers, "reference-inventory-limit:10000")
				break
			}
			path := t.path(project.Root, "roadmaps/"+roadmap.Slug+".md")
			if err := add(projectID, core.ArtifactRef{Project: projectID, Kind: "roadmap", Slug: roadmap.Slug}, path, refs); err != nil {
				return nil, nil, err
			}
		}
	}
	impacts := make([]SpecTransferImpact, 0, len(byFile))
	for _, impact := range byFile {
		sort.Strings(impact.From)
		impact.From = uniqueStrings(impact.From)
		root := projects[impact.ProjectID].Root
		before, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(impact.Path)))
		if err != nil {
			blockers = append(blockers, "reference-unavailable:"+impact.Owner.String())
			continue
		}
		after := t.Text.RewriteReferences(string(before), impact.From, impact.To, impact.Owner.Kind == "roadmap")
		impact.AfterDigest = core.DigestHex([]byte(after))
		if impact.BeforeDigest == impact.AfterDigest {
			continue
		}
		impacts = append(impacts, *impact)
	}
	sort.Strings(blockers)
	return impacts, uniqueStrings(blockers), nil
}

func (t Transfers) renderSpec(sourceRaw string, spec TransferSpec, sourceProject, destinationSlug, status string) (string, error) {
	if _, body := t.Text.Frontmatter(sourceRaw); body == sourceRaw {
		return "", transferError("unsupported-spec-layout")
	}
	lines := strings.Split(sourceRaw, "\n")
	frontmatterEnd := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			frontmatterEnd = i
			break
		}
	}
	if frontmatterEnd < 0 {
		return "", transferError("unsupported-spec-layout")
	}
	transferred := t.Text.SetLifecycle(sourceRaw, destinationSlug, status)
	fm, _ := t.Text.Frontmatter(transferred)
	if fm["slug"] != destinationSlug || fm["status"] != status {
		return "", transferError("unsupported-spec-layout")
	}
	lines = strings.Split(transferred, "\n")
	for i := 1; i < frontmatterEnd; i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok || strings.TrimSpace(key) != "depends_on" {
			continue
		}
		if strings.TrimSpace(value) == "" {
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			for j := i + 1; j < frontmatterEnd; j++ {
				child := strings.TrimSpace(lines[j])
				if child == "" || strings.HasPrefix(child, "#") {
					continue
				}
				childIndent := len(lines[j]) - len(strings.TrimLeft(lines[j], " \t"))
				if childIndent <= indent {
					break
				}
				return "", transferError("unsupported-spec-layout")
			}
			continue
		}
		if len(spec.DependsOn) == 0 {
			continue
		}
		qualified := strings.Join(QualifyTransferredDependencies(spec.DependsOn, sourceProject), ", ")
		if strings.HasPrefix(strings.TrimSpace(value), "[") && strings.HasSuffix(strings.TrimSpace(value), "]") {
			qualified = "[" + qualified + "]"
		}
		colon := strings.Index(line, ":")
		lines[i] = line[:colon+1] + " " + qualified
	}
	return strings.Join(lines, "\n"), nil
}

// validateTerminalMap checks a reconcile-terminal map. Unlike a
// transfer it is N:M: a source requirement may carry several dispositions,
// and the executor may hold requirements the coordinator never asked for.
// Every source requirement must be disposed, every target must resolve, and
// an owed requirement must name an open spec that carries it.
func (t Transfers) validateTerminalMap(source, destination []string, mappings []SpecTransferRequirementMapping) error {
	sourceSet, destinationSet := map[string]bool{}, map[string]bool{}
	for _, id := range source {
		sourceSet[id] = true
	}
	for _, id := range destination {
		destinationSet[id] = true
	}
	covered, seen := map[string]bool{}, map[string]bool{}
	for _, mapping := range mappings {
		key := mapping.SourceRequirement + "\x00" + mapping.Disposition + "\x00" + mapping.DestinationRequirement + "\x00" + mapping.DestinationRef
		if seen[key] {
			return transferError("requirement-map-duplicate")
		}
		seen[key] = true
		if !sourceSet[mapping.SourceRequirement] {
			return transferError("requirement-map-source-mismatch")
		}
		covered[mapping.SourceRequirement] = true
		if mapping.DestinationRequirement != "" && mapping.DestinationRef != "" {
			return transferError("requirement-map-ambiguous-target")
		}
		if mapping.DestinationRequirement != "" && !destinationSet[mapping.DestinationRequirement] {
			return transferError("requirement-map-destination-mismatch")
		}
		if mapping.DestinationRef != "" {
			if err := t.validateTarget(mapping.DestinationRef, mapping.Disposition == "pending"); err != nil {
				return err
			}
		}
		switch mapping.Disposition {
		case "equivalent", "reformulated":
			if mapping.DestinationRequirement == "" && mapping.DestinationRef == "" {
				return transferError("requirement-map-incomplete")
			}
		case "withdrawn":
			if mapping.DestinationRequirement != "" || mapping.DestinationRef != "" || strings.TrimSpace(mapping.Rationale) == "" {
				return transferError("requirement-map-incomplete")
			}
		case "pending":
			if mapping.DestinationRef == "" || strings.TrimSpace(mapping.Rationale) == "" {
				return transferError("requirement-map-incomplete")
			}
		default:
			return transferError("invalid-requirement-disposition")
		}
	}
	for _, id := range source {
		if !covered[id] {
			return transferError("requirement-map-incomplete")
		}
	}
	return nil
}

// validateTarget resolves a qualified spec target. An owed
// requirement must land in a spec that is still open, or it would vanish.
func (t Transfers) validateTarget(raw string, mustBeOpen bool) error {
	target, requirement, _ := strings.Cut(raw, "#")
	ref, err := core.ParseArtifactRef(target)
	if err != nil || ref.Project == "" || ref.Kind != "spec" || ref.Milestone != "" {
		return transferError("requirement-map-invalid-target")
	}
	if requirement != "" && !regexp.MustCompile(`^R[0-9]+$`).MatchString(requirement) {
		return transferError("requirement-map-invalid-target")
	}
	if !t.authorized(ref.Project) {
		return transferError("requirement-map-target-unauthorized")
	}
	project, err := t.Open(ref.Project)
	if err != nil {
		return transferError("requirement-map-target-unavailable")
	}
	spec, err := project.Spec(ref.Slug)
	if err != nil {
		return transferError("requirement-map-target-unavailable")
	}
	if requirement != "" && !slices.Contains(RequirementIDs(spec.Body), requirement) {
		return transferError("requirement-map-target-unavailable")
	}
	if mustBeOpen && !validTransferLifecycle(spec.Status) {
		return transferError("requirement-map-obligation-target-closed")
	}
	return nil
}

// Apply runs a previewed plan whose digest the caller approved.
func (t Transfers) Apply(plan SpecTransferPlan, expectedDigest string, authorizedProjects map[string]bool, failAfter SpecTransferFailureHook) (SpecTransferStatus, error) {
	if err := t.Layout.ValidatePlan(plan); err != nil {
		return SpecTransferStatus{}, err
	}
	if expectedDigest == "" || expectedDigest != plan.Digest {
		return SpecTransferStatus{}, transferError("plan-digest-mismatch")
	}
	var status SpecTransferStatus
	err := t.Guard(plan, authorizedProjects, "spec.transfer.apply", func(guarded Transfers) error {
		current, err := guarded.Preview(plan.Request, plan.EffectiveDate)
		if err != nil {
			return err
		}
		if current.Digest != plan.Digest {
			return transferError("stale-plan")
		}
		status, err = guarded.advance(plan, authorizedProjects, failAfter)
		return err
	})
	return status, err
}

// Resume finishes an interrupted operation from its records.
func (t Transfers) Resume(projectID, operationID string, authorizedProjects map[string]bool, failAfter SpecTransferFailureHook) (SpecTransferStatus, error) {
	if t.Open == nil || !IsTransferID(operationID) {
		return SpecTransferStatus{}, transferError("invalid-operation-id")
	}
	if !t.authorized(projectID) {
		return SpecTransferStatus{}, transferError("unauthorized-project")
	}
	selected, err := t.Open(projectID)
	if err != nil {
		return SpecTransferStatus{}, transferError("unavailable-project")
	}
	records := t.records(selected)
	if err := transferPathClean(osFiles{}, selected.Root, records.planRel(operationID)); err != nil {
		return SpecTransferStatus{}, transferError("operation-not-found")
	}
	plan, err := records.Plan(operationID)
	if err != nil {
		return SpecTransferStatus{}, transferError("operation-not-found")
	}
	if !slices.Contains(plan.AffectedProjects, projectID) {
		return SpecTransferStatus{}, transferError("operation-not-found")
	}
	if err := t.Layout.ValidatePlan(plan); err != nil {
		return SpecTransferStatus{}, transferError("operation-not-found")
	}
	var result SpecTransferStatus
	err = t.Guard(plan, authorizedProjects, "spec.transfer.resume", func(guarded Transfers) error {
		selected, err := guarded.Open(projectID)
		if err != nil {
			return transferError("unavailable-project")
		}
		currentPlan, err := guarded.Layout.RecordsIn(selected.Files, selected.Root).Plan(operationID)
		if err != nil || currentPlan.Digest != plan.Digest {
			return transferError("operation-record-conflict")
		}
		plan = currentPlan
		if err := t.Layout.ValidatePlan(plan); err != nil {
			return transferError("operation-record-conflict")
		}
		for _, id := range plan.AffectedProjects {
			if !guarded.authorized(id) {
				return transferError("unauthorized-project")
			}
			project, err := guarded.Open(id)
			if err != nil {
				return transferError("unavailable-project")
			}
			records := guarded.Layout.RecordsIn(project.Files, project.Root)
			if err := transferPathClean(osFiles{}, project.Root, records.planRel(operationID)); err != nil {
				return transferError("operation-record-conflict")
			}
			if _, err := os.Lstat(records.PlanFile(operationID)); os.IsNotExist(err) {
				continue
			}
			other, err := records.Plan(operationID)
			if err != nil || other.Digest != plan.Digest {
				return transferError("operation-record-conflict")
			}
		}
		if completed, completedStatus := guarded.completed(plan); completed {
			// A completed operation is reported, not replayed: later operations
			// may have rewritten the files it touched, and re-checking them
			// against this plan would call a finished transfer a conflict.
			result = completedStatus
			return nil
		}
		result, err = guarded.advance(plan, authorizedProjects, failAfter)
		return err
	})
	return result, err
}

// completed reports whether every affected project journaled
// activation for this plan.
func (t Transfers) completed(plan SpecTransferPlan) (bool, SpecTransferStatus) {
	if t.Layout.ValidatePlan(plan) != nil {
		return false, SpecTransferStatus{}
	}
	var destination SpecTransferStatus
	for _, id := range plan.AffectedProjects {
		project, err := t.Open(id)
		if err != nil {
			return false, SpecTransferStatus{}
		}
		status, err := t.records(project).Status(plan.OperationID, id)
		if err != nil || status.Phase != "activated" || status.PlanDigest != plan.Digest {
			return false, SpecTransferStatus{}
		}
		if id == plan.Destination.Project {
			destination = status
		}
	}
	return true, destination
}

func (t Transfers) validateRoots(plan SpecTransferPlan, affected map[string]TransferProject) error {
	sourceProject, destinationProject := affected[plan.Source.Project], affected[plan.Destination.Project]
	if sourceProject.Root == "" || destinationProject.Root == "" || core.SameRoot(osFiles{}, sourceProject.Root, destinationProject.Root) {
		return transferError("invalid-plan")
	}
	source, err := sourceProject.Spec(plan.Source.Slug)
	if err != nil {
		return transferError("source-spec-unavailable")
	}
	sourcePath, _, err := transferSpecFile(sourceProject.Root, source)
	if err != nil || sourcePath != plan.SourcePath {
		return transferError("invalid-plan")
	}
	if err := t.identityPath(sourceProject.Root, plan.Source.Slug, sourcePath); err != nil {
		return err
	}
	if plan.DestinationExists {
		destination, err := destinationProject.Spec(plan.Destination.Slug)
		if err != nil {
			return transferError("destination-spec-unavailable")
		}
		destinationPath, _, err := transferSpecFile(destinationProject.Root, destination)
		if err != nil || destinationPath != plan.DestinationPath {
			return transferError("invalid-plan")
		}
		if err := t.identityPath(destinationProject.Root, plan.Destination.Slug, destinationPath); err != nil {
			return err
		}
	} else {
		expected := t.Layout.Rel(destinationProject.Root, "specs/"+plan.EffectiveDate+"-"+plan.Destination.Slug+".md")
		if plan.DestinationPath != expected {
			return transferError("invalid-plan")
		}
		candidates, err := t.identityCandidates(destinationProject.Root, plan.Destination.Slug)
		if err != nil {
			return err
		}
		// An interrupted run leaves the destination it created; only those
		// exact bytes at the planned path are this operation's own.
		if len(candidates) != 0 && (len(candidates) != 1 || candidates[0] != expected || !transferCreatedDestination(plan, destinationProject.Root)) {
			return transferError("destination-identity-conflict")
		}
	}
	for _, impact := range plan.ImpactedReferences {
		project := affected[impact.ProjectID]
		if err := transferPathClean(osFiles{}, project.Root, impact.Path); err != nil {
			return err
		}
		if impact.Owner.Kind == "spec" {
			owner, err := project.Spec(impact.Owner.Slug)
			if err != nil {
				return transferError("reference-unavailable")
			}
			path, _, err := transferSpecFile(project.Root, owner)
			if err != nil || path != impact.Path {
				return transferError("invalid-plan")
			}
		} else if impact.Owner.Kind != "roadmap" || impact.Path != t.Layout.Rel(project.Root, "roadmaps/"+impact.Owner.Slug+".md") {
			return transferError("invalid-plan")
		}
	}
	return nil
}

func transferCreatedDestination(plan SpecTransferPlan, root string) bool {
	if transferPathClean(osFiles{}, root, plan.DestinationPath) != nil {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(plan.DestinationPath)))
	if err != nil {
		return false
	}
	digest := core.DigestHex(raw)
	return digest == plan.DestinationStageDigest || digest == plan.DestinationFinalDigest
}

func (t Transfers) validateInventory(projects map[string]TransferProject, plan SpecTransferPlan) error {
	current, blockers, err := t.impacts(projects, plan.Source, plan.Destination)
	if err != nil {
		return err
	}
	if len(blockers) > 0 {
		return transferError("reference-inventory-unresolved")
	}
	planned := make(map[string]SpecTransferImpact, len(plan.ImpactedReferences))
	for _, impact := range plan.ImpactedReferences {
		planned[impact.ProjectID+"\x00"+impact.Path] = impact
	}
	for _, impact := range current {
		prior, ok := planned[impact.ProjectID+"\x00"+impact.Path]
		if !ok {
			return transferError("source-reference-inventory-changed")
		}
		for _, ref := range impact.From {
			if !slices.Contains(prior.From, ref) {
				return transferError("source-reference-inventory-changed")
			}
		}
	}
	return nil
}

func (t Transfers) advance(plan SpecTransferPlan, authorizedProjects map[string]bool, failAfter SpecTransferFailureHook) (SpecTransferStatus, error) {
	status := SpecTransferStatus{SchemaVersion: SpecTransferSchemaVersion, OperationID: plan.OperationID, PlanDigest: plan.Digest}
	if err := t.Layout.ValidatePlan(plan); err != nil {
		return status, err
	}
	if len(plan.Blockers) != 0 {
		return status, transferError("unresolved-impact-blockers")
	}
	affected := map[string]TransferProject{}
	for _, id := range plan.AffectedProjects {
		if !authorizedProjects[id] {
			return status, transferError("write-authorization-required")
		}
		if !t.authorized(id) {
			return status, transferError("unauthorized-project")
		}
		project, err := t.Open(id)
		if err != nil {
			return status, transferError("unavailable-project")
		}
		if err := project.Capable(); err != nil {
			return status, err
		}
		poseDir := filepath.Join(project.Root, core.InstanceDirectory)
		info, err := os.Lstat(poseDir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, project.Root, poseDir) {
			return status, transferError("path-escape")
		}
		affected[id] = project
	}
	inventory := map[string]TransferProject{}
	projectIDs := t.Projects()
	if len(projectIDs) > maxSpecTransferProjects {
		return status, transferError("project-registry-limit")
	}
	for _, id := range projectIDs {
		if !t.authorized(id) {
			return status, transferError("unresolved-impact-blockers")
		}
		project, err := t.Open(id)
		if err != nil {
			return status, transferError("unresolved-impact-blockers")
		}
		poseDir := filepath.Join(project.Root, core.InstanceDirectory)
		info, err := os.Lstat(poseDir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, project.Root, poseDir) {
			return status, transferError("unresolved-impact-blockers")
		}
		inventory[id] = project
	}
	// A transfer moves a spec between lifecycles: it holds the same
	// per-spec lock start and close take, in the source and the destination
	// (spec pose-writer-coordination-and-atomic-publication R3).
	release, err := t.Lock(plan)
	if err != nil {
		return status, err
	}
	defer release()
	if err := t.validateRoots(plan, affected); err != nil {
		return status, err
	}
	if err := t.validateInventory(inventory, plan); err != nil {
		return status, err
	}
	for _, snapshot := range plan.ProjectRevisions {
		project := affected[snapshot.ProjectID]
		revision, err := project.Revision()
		if err != nil || revision != snapshot.Revision {
			return status, transferError("compare-and-swap-conflict")
		}
	}
	for _, id := range plan.AffectedProjects {
		if err := t.records(affected[id]).EnsureOperation(plan.OperationID); err != nil {
			return status, transferError("operation-store-unavailable")
		}
		if err := WriteExclusive(t.records(affected[id]).PlanFile(plan.OperationID), core.CanonicalJSON(plan)); err != nil {
			return status, err
		}
	}
	if failAfter != nil {
		if err := failAfter("planned"); err != nil {
			return status, err
		}
	}

	filesByProject := map[string][]string{}
	for _, impact := range plan.ImpactedReferences {
		project := affected[impact.ProjectID]
		path := filepath.Join(project.Root, filepath.FromSlash(impact.Path))
		if err := transferPathClean(osFiles{}, project.Root, impact.Path); err != nil {
			return status, err
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return status, transferError("reference-unavailable")
		}
		currentDigest := core.DigestHex(current)
		if currentDigest == impact.AfterDigest {
			filesByProject[impact.ProjectID] = append(filesByProject[impact.ProjectID], impact.Path)
			continue
		}
		if currentDigest != impact.BeforeDigest {
			return status, transferError("compare-and-swap-conflict")
		}
		after := []byte(t.Text.RewriteReferences(string(current), impact.From, impact.To, impact.Owner.Kind == "roadmap"))
		if core.DigestHex(after) != impact.AfterDigest {
			return status, transferError("plan-digest-mismatch")
		}
		if err := WriteFile(path, after, impact.BeforeDigest); err != nil {
			return status, err
		}
		filesByProject[impact.ProjectID] = append(filesByProject[impact.ProjectID], impact.Path)
	}
	destinationProject := affected[plan.Destination.Project]
	destinationPath := filepath.Join(destinationProject.Root, filepath.FromSlash(plan.DestinationPath))
	if err := transferPathClean(osFiles{}, destinationProject.Root, plan.DestinationPath); err != nil {
		return status, err
	}
	destinationCurrent, err := os.ReadFile(destinationPath)
	if err == nil {
		currentDigest := core.DigestHex(destinationCurrent)
		sourceRetired := t.records(affected[plan.Source.Project]).sourceRetired(plan)
		if currentDigest == plan.DestinationStageDigest {
			// A previous run has already made the destination non-executable.
		} else if currentDigest == plan.DestinationFinalDigest && sourceRetired {
			// The source retirement receipt proves this is an idempotent replay after activation.
		} else if currentDigest == plan.DestinationDigest {
			if currentDigest == plan.DestinationFinalDigest && sourceRetired {
				// The intended final status already matched the original executor status.
			} else {
				staged := []byte(t.Text.SetLifecycle(string(destinationCurrent), plan.Destination.Slug, "blocked"))
				if core.DigestHex(staged) != plan.DestinationStageDigest {
					return status, transferError("plan-digest-mismatch")
				}
				if err := WriteFile(destinationPath, staged, plan.DestinationDigest); err != nil {
					return status, err
				}
			}
		} else {
			return status, transferError("compare-and-swap-conflict")
		}
	} else if os.IsNotExist(err) && !plan.DestinationExists {
		sourceProject := affected[plan.Source.Project]
		sourcePath := filepath.Join(sourceProject.Root, filepath.FromSlash(plan.SourcePath))
		sourceRaw, err := os.ReadFile(sourcePath)
		if err != nil || core.DigestHex(sourceRaw) != plan.SourceDigest {
			return status, transferError("source-changed-before-stage")
		}
		sourceSpec, err := sourceProject.Spec(plan.Source.Slug)
		if err != nil {
			return status, transferError("source-spec-unavailable")
		}
		stagedBody, err := t.renderSpec(string(sourceRaw), sourceSpec, plan.Source.Project, plan.Destination.Slug, "blocked")
		if err != nil {
			return status, err
		}
		staged := []byte(stagedBody)
		if core.DigestHex(staged) != plan.DestinationStageDigest {
			return status, transferError("plan-digest-mismatch")
		}
		if err := WriteFile(destinationPath, staged, ""); err != nil {
			return status, err
		}
	} else if err != nil {
		return status, transferError("destination-spec-unavailable")
	}
	terminal := plan.Request.Mode == SpecTransferModeReconcileTerminal
	if !terminal {
		filesByProject[plan.Destination.Project] = append(filesByProject[plan.Destination.Project], plan.DestinationPath)
	}
	for _, id := range plan.AffectedProjects {
		files := uniqueStrings(filesByProject[id])
		if err := t.records(affected[id]).Record(plan, id, "prepared", files, t.Now()); err != nil {
			return status, err
		}
	}
	if failAfter != nil {
		if err := failAfter("prepared"); err != nil {
			return status, err
		}
	}

	sourceProject := affected[plan.Source.Project]
	sourcePath := filepath.Join(sourceProject.Root, filepath.FromSlash(plan.SourcePath))
	archivePath := filepath.Join(t.records(sourceProject).OperationDir(plan.OperationID), "source-spec.md")
	if err := transferPathClean(osFiles{}, sourceProject.Root, filepath.ToSlash(strings.TrimPrefix(archivePath, sourceProject.Root+string(filepath.Separator)))); err != nil {
		return status, err
	}
	sourceCurrent, err := os.ReadFile(sourcePath)
	if err != nil {
		return status, transferError("source-spec-unavailable")
	}
	if core.DigestHex(sourceCurrent) == plan.SourceDigest {
		if err := WriteFile(archivePath, sourceCurrent, ""); err != nil {
			return status, err
		}
		stub := []byte(RedirectStub(plan.Source, plan.Destination))
		if core.DigestHex(stub) != plan.SourceStubDigest {
			return status, transferError("plan-digest-mismatch")
		}
		if err := WriteFile(sourcePath, stub, plan.SourceDigest); err != nil {
			return status, err
		}
	} else if core.DigestHex(sourceCurrent) != plan.SourceStubDigest {
		return status, transferError("compare-and-swap-conflict")
	} else {
		archive, err := os.ReadFile(archivePath)
		if err != nil || core.DigestHex(archive) != plan.SourceDigest {
			return status, transferError("source-history-unavailable")
		}
	}
	redirectPath := t.records(sourceProject).RedirectPath(plan.Source.Slug)
	redirectRel, _ := filepath.Rel(sourceProject.Root, redirectPath)
	if err := transferPathClean(osFiles{}, sourceProject.Root, filepath.ToSlash(redirectRel)); err != nil {
		return status, err
	}
	redirect := PlanRedirect(plan)
	if core.DigestHex(redirect) != plan.SourceRedirectDigest {
		return status, transferError("plan-digest-mismatch")
	}
	if err := WriteFile(redirectPath, redirect, ""); err != nil {
		return status, err
	}
	// The source no longer answers for the spec, so its requests stop
	// answering for it too. Idempotent per operation: a resumed transfer
	// re-records nothing.
	if err := t.invalidateActions(sourceProject, plan); err != nil {
		return status, err
	}
	if err := t.records(sourceProject).Record(plan, plan.Source.Project, "source-retired", []string{plan.SourcePath, t.Layout.Rel(sourceProject.Root, "transfers/"+plan.OperationID+"/source-spec.md"), t.Layout.Rel(sourceProject.Root, "transfers/redirects/"+plan.Source.Slug+".json")}, t.Now()); err != nil {
		return status, err
	}
	if failAfter != nil {
		if err := failAfter("source-retired"); err != nil {
			return status, err
		}
	}

	staged, err := os.ReadFile(destinationPath)
	if err != nil {
		return status, transferError("destination-spec-unavailable")
	}
	stagedDigest := core.DigestHex(staged)
	if terminal {
		if stagedDigest != plan.DestinationDigest {
			return status, transferError("compare-and-swap-conflict")
		}
	} else if stagedDigest == plan.DestinationStageDigest {
		final := []byte(t.Text.SetLifecycle(string(staged), plan.Destination.Slug, plan.FinalDestinationStatus))
		if core.DigestHex(final) != plan.DestinationFinalDigest {
			return status, transferError("plan-digest-mismatch")
		}
		if err := WriteFile(destinationPath, final, plan.DestinationStageDigest); err != nil {
			return status, err
		}
	} else if stagedDigest != plan.DestinationFinalDigest {
		return status, transferError("compare-and-swap-conflict")
	}
	for _, id := range plan.AffectedProjects {
		if err := t.records(affected[id]).Record(plan, id, "activated", filesByProject[id], t.Now()); err != nil {
			return status, err
		}
	}
	if failAfter != nil {
		if err := failAfter("activated"); err != nil {
			return status, err
		}
	}
	return t.records(destinationProject).Status(plan.OperationID, plan.Destination.Project)
}

// transferActionDispositions lists the source spec's requests in id order.
func transferActionDispositions(project TransferProject, source core.ArtifactRef) ([]SpecTransferAction, error) {
	views, err := project.Requests()
	if err != nil {
		return nil, transferError("action-requests-unreadable")
	}
	origin := source
	origin.Kind = "spec"
	var out []SpecTransferAction
	for _, view := range views {
		if view.Origin != origin.String() || view.Project != source.Project {
			continue
		}
		disposition := "history-only"
		if view.Live {
			disposition = "invalidate-in-source"
		}
		out = append(out, SpecTransferAction{ID: view.ID, State: view.State, Disposition: disposition})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// invalidateActions appends an invalidation to every request the
// plan marks invalidate-in-source.
func (t Transfers) invalidateActions(source TransferProject, plan SpecTransferPlan) error {
	// A request opened after the preview is not in the plan; moving the spec
	// would leave it answering for a spec the source no longer owns.
	planned := map[string]bool{}
	for _, action := range plan.ActionRequests {
		planned[action.ID] = true
	}
	current, err := transferActionDispositions(source, plan.Source)
	if err != nil {
		return err
	}
	for _, action := range current {
		if action.Disposition == "invalidate-in-source" && !planned[action.ID] {
			return transferError("action-requests-changed-since-preview")
		}
	}
	for _, action := range plan.ActionRequests {
		if action.Disposition != "invalidate-in-source" {
			continue
		}
		reason := "spec transferred to " + plan.Destination.String() + "; this request and any answer stay with the source project and grant nothing in the destination"
		if err := source.Invalidate(action.ID, plan.OperationID, reason, "transfer:"+plan.OperationID+":"+action.ID); err != nil {
			return transferError("action-request-invalidation-failed")
		}
	}
	return nil
}
