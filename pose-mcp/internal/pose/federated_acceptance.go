package pose

import (
	fedcap "github.com/harne8/pose-mcp/internal/federation"

	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const FederatedRoadmapPolicySchemaVersion = 1

const (
	maxFederatedPolicyBytes = 256 << 10
)

type FederatedProjectTrust = fedcap.FederatedProjectTrust
type FederatedRoadmapPolicy = fedcap.FederatedRoadmapPolicy
type FederatedDependencyEvidence = fedcap.FederatedDependencyEvidence
type FederatedDependency = fedcap.FederatedDependency
type FederatedRoadmapManifest = fedcap.FederatedRoadmapManifest
type FederatedRoadmapAcceptanceReport = fedcap.FederatedRoadmapAcceptanceReport

type federatedRoadmapEdge struct {
	project      string
	raw          string
	relationship string
}

type federatedQueuedRef struct {
	project      string
	parent       string
	raw          string
	relationship string
}

// FederatedProjectTrustFor computes the exact governance inputs a consumer
// must accept for one source project. It is read-only: callers still have to
// record the returned digests in their own policy.
func FederatedProjectTrustForIn(files Files, root, projectID string) (FederatedProjectTrust, error) {
	if ValidateSlug(projectID) != nil {
		return FederatedProjectTrust{}, fmt.Errorf("pose: invalid federated project id")
	}
	revision := gitHeadAtRootIn(files, root, federatedAcceptanceProducer)
	if !isGitRevision(revision) {
		return FederatedProjectTrust{}, fmt.Errorf("pose: federated-project-revision-unavailable")
	}
	contractFiles := []string{InstanceRel(root, "schema-version"), InstanceRel(root, "indexes/validation-matrix.json")}
	policyFiles := []string{InstanceRel(root, "policy/artifacts.json"), InstanceRel(root, "policy/delivery.json"), InstanceRel(root, "policy/review.json")}
	contracts, err := committedFederatedInputs(files, root, contractFiles)
	if err != nil {
		return FederatedProjectTrust{}, err
	}
	policies, err := committedFederatedInputs(files, root, policyFiles)
	if err != nil {
		return FederatedProjectTrust{}, err
	}
	return FederatedProjectTrust{ContractDigest: canonicalFederatedDigest(contracts), PolicyDigest: canonicalFederatedDigest(policies), Revision: revision}, nil
}

// FederatedProjectTrustFor reads and writes the filesystem directly; FederatedProjectTrustForIn takes the
// operation's files.
func FederatedProjectTrustFor(root, projectID string) (FederatedProjectTrust, error) {
	return FederatedProjectTrustForIn(NativeFiles(), root, projectID)
}

func LoadFederatedRoadmapPolicyIn(files Files, root string) (FederatedRoadmapPolicy, string, error) {
	rel := InstanceRel(root, "policy/federation.json")
	if err := ValidateArtifactPathIn(files, root, rel, false); err != nil {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: invalid-federation-policy-path")
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := files.Stat(path)
	if os.IsNotExist(err) {
		return FederatedRoadmapPolicy{}, "", nil
	}
	if err != nil {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: federation-policy-unavailable")
	}
	if !info.Mode().IsRegular() {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: federation-policy-unavailable")
	}
	file, err := files.Open(path)
	if err != nil {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: federation-policy-unavailable")
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, maxFederatedPolicyBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: federation-policy-unavailable")
	}
	if len(raw) > maxFederatedPolicyBytes {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: federation-policy-too-large")
	}
	var policy FederatedRoadmapPolicy
	if rejectDuplicateJSONKeysAndControls(raw) != nil || strictJSONBytes(raw, &policy) != nil || policy.SchemaVersion != FederatedRoadmapPolicySchemaVersion {
		return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: unsupported-federation-contract")
	}
	if policy.Enabled {
		if _, err := time.Parse(time.DateOnly, policy.AdoptedAt); err != nil {
			return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: invalid-federation-adoption-date")
		}
	}
	for projectID, pin := range policy.TrustedProjects {
		if ValidateSlug(projectID) != nil || !isSHA256(pin.ContractDigest) || !isSHA256(pin.PolicyDigest) || !isGitRevision(pin.Revision) {
			return FederatedRoadmapPolicy{}, "", fmt.Errorf("pose: invalid-federated-project-trust")
		}
	}
	return policy, digestBytes(raw), nil
}

// LoadFederatedRoadmapPolicy reads and writes the filesystem directly; LoadFederatedRoadmapPolicyIn takes the
// operation's files.
func LoadFederatedRoadmapPolicy(root string) (FederatedRoadmapPolicy, string, error) {
	return LoadFederatedRoadmapPolicyIn(NativeFiles(), root)
}

func strictJSONBytes(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON content")
		}
		return err
	}
	return nil
}

func isSHA256(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil
}

func isGitRevision(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func committedFederatedInputs(files Files, root string, paths []string) (map[string]string, error) {
	source := fedcap.GovernanceSource{
		Files:    files,
		Validate: func(path string) error { return ValidateArtifactPathIn(files, root, path, false) },
		Within:   func(path string) bool { return artifactPathWithin(files, root, path) },
		SameRoot: func(path string) bool { return sameProjectRoot(files, root, path) },
		Git:      func(args ...string) ([]byte, error) { return captureFederatedGit(files, root, args...) },
		Digest:   digestBytes,
	}
	return source.CommittedInputs(root, paths)
}

func canonicalFederatedDigest(value any) string { return fedcap.CanonicalDigest(value) }

func (s AcceptanceReader) FederatedRoadmapAcceptance(projectID, slug string, resolver ArtifactResolver) (FederatedRoadmapAcceptanceReport, error) {
	rm, err := s.roadmap(slug)
	if err != nil {
		return FederatedRoadmapAcceptanceReport{}, err
	}
	if resolver.Roots == nil {
		return FederatedRoadmapAcceptanceReport{}, fmt.Errorf("pose: project roots are unavailable")
	}
	return s.federatedAcceptance(projectID, ArtifactRef{Project: projectID, Kind: "roadmap", Slug: slug}, collectFederatedRoadmapEdges(projectID, rm), resolver)
}

// FederatedMilestoneAcceptance restricts roadmap acceptance to one milestone:
// the roadmap's consumed outcomes, plus that milestone's predecessors, member
// specs and consumed outcomes. Members of a later milestone do not gate an
// earlier one, matching local milestone closeout, and the depends_on of the
// roadmap binds the close of the roadmap alone (ADR
// a-milestone-answers-to-its-own-edges).
func (s AcceptanceReader) FederatedMilestoneAcceptance(projectID, slug, milestone string, resolver ArtifactResolver) (FederatedRoadmapAcceptanceReport, error) {
	return s.milestoneAcceptance(projectID, slug, milestone, resolver, false)
}

// milestoneAcceptance builds the acceptance of one milestone. roadmapDependencies
// keeps the depends_on of the roadmap, which is how a bundle sealed before that
// edge moved to the roadmap reads.
func (s AcceptanceReader) milestoneAcceptance(projectID, slug, milestone string, resolver ArtifactResolver, roadmapDependencies bool) (FederatedRoadmapAcceptanceReport, error) {
	rm, err := s.roadmap(slug)
	if err != nil {
		return FederatedRoadmapAcceptanceReport{}, err
	}
	if resolver.Roots == nil {
		return FederatedRoadmapAcceptanceReport{}, fmt.Errorf("pose: project roots are unavailable")
	}
	selected := *rm
	selected.Milestones = nil
	if !roadmapDependencies {
		selected.DependsOn = nil
	}
	for _, candidate := range rm.Milestones {
		if candidate.ID == milestone {
			selected.Milestones = append(selected.Milestones, candidate)
		}
	}
	if len(selected.Milestones) == 0 {
		return FederatedRoadmapAcceptanceReport{}, fmt.Errorf("pose: milestone %s not found in roadmap %s", milestone, slug)
	}
	coordinator := ArtifactRef{Project: projectID, Kind: "milestone", Slug: slug, Milestone: milestone}
	return s.federatedAcceptance(projectID, coordinator, collectFederatedRoadmapEdges(projectID, &selected), resolver)
}

// FederatedSpecAcceptance applies roadmap acceptance to the external
// dependencies of one spec. It reports applies=false for a spec whose
// depends_on names no other project, so its review and closeout keep their
// previous contract. Local dependencies stay governed by lifecycle checks.
func (s AcceptanceReader) FederatedSpecAcceptance(projectID, slug string, resolver ArtifactResolver) (FederatedRoadmapAcceptanceReport, bool, error) {
	sp, err := s.spec(slug)
	if err != nil {
		return FederatedRoadmapAcceptanceReport{}, false, err
	}
	edges := []federatedRoadmapEdge{}
	for _, raw := range sp.DependsOn {
		ref, err := ParseArtifactRef(raw)
		if err != nil || ref.Project == "" || ref.Project == projectID {
			continue
		}
		edges = append(edges, federatedRoadmapEdge{project: projectID, raw: raw, relationship: "prerequisite"})
	}
	if len(edges) == 0 {
		return FederatedRoadmapAcceptanceReport{}, false, nil
	}
	coordinator := ArtifactRef{Project: projectID, Kind: "spec", Slug: slug}
	if resolver.Roots == nil {
		// Fail closed without failing the command: a checkout with no roots
		// can still read the spec but can never close it.
		return s.blocked(coordinator, "project-roots-unavailable"), true, nil
	}
	report, err := s.federatedAcceptance(projectID, coordinator, edges, resolver)
	return report, true, err
}

func (s AcceptanceReader) blocked(coordinator ArtifactRef, blocker string) FederatedRoadmapAcceptanceReport {
	manifest := FederatedRoadmapManifest{SchemaVersion: 1, Coordinator: coordinator, CoordinatorRevision: s.lastChange(s.files, coordinator), Dependencies: []FederatedDependency{}, Blockers: []string{blocker}}
	manifest.Digest = canonicalFederatedDigest(manifest)
	return FederatedRoadmapAcceptanceReport{Manifest: manifest, Blockers: []string{blocker}}
}

func (s AcceptanceReader) federatedAcceptance(projectID string, coordinator ArtifactRef, edges []federatedRoadmapEdge, resolver ArtifactResolver) (FederatedRoadmapAcceptanceReport, error) {
	policy, policyDigest, err := LoadFederatedRoadmapPolicyIn(s.files, s.root)
	if err != nil {
		return FederatedRoadmapAcceptanceReport{}, err
	}
	revision := gitHeadAtRootIn(s.files, s.root, federatedAcceptanceProducer)
	coordinatorRevision := revision
	if stable := s.lastChange(s.files, coordinator); stable != "" {
		coordinatorRevision = stable
	}
	report := FederatedRoadmapAcceptanceReport{Manifest: FederatedRoadmapManifest{
		SchemaVersion: 1, Coordinator: coordinator, CoordinatorRevision: coordinatorRevision,
		TrustPolicyDigest: policyDigest, Dependencies: []FederatedDependency{},
	}, Blockers: []string{}}
	queue := []federatedQueuedRef{}
	for _, edge := range edges {
		queue = append(queue, federatedQueuedRef{project: edge.project, parent: edge.project, raw: edge.raw, relationship: edge.relationship})
	}
	visited := map[string]bool{}
	dependencyIndexes := map[string]int{}
	projectRoots := map[string]ownershipSource{projectID: {root: s.root, list: Roadmaps(s.root, s.files).List}}
	snapshotRevisions := map[string]string{}
	if revision != "" {
		snapshotRevisions[projectID] = revision
	}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		resolved := resolver.Resolve(item.project, item.raw)
		identity := resolved.Identity
		if identity.Project == "" {
			identity.Project = item.project
		}
		key := identity.String()
		if visited[key] {
			if index, ok := dependencyIndexes[key]; ok {
				entry := &report.Manifest.Dependencies[index]
				found := item.relationship == entry.Relationship
				for _, relationship := range entry.Relationships {
					found = found || relationship == item.relationship
				}
				if !found {
					entry.Relationships = append(entry.Relationships, item.relationship)
					sort.Strings(entry.Relationships)
					entry.Relationship = entry.Relationships[0]
				}
			}
			continue
		}
		if len(visited) >= 256 {
			report.Blockers = append(report.Blockers, "resolution-limit")
			break
		}
		visited[key] = true
		entry := FederatedDependency{Ref: key, Relationship: item.relationship, Relationships: []string{item.relationship}, Identity: identity, ResolutionState: resolved.State, Status: resolved.Status, SourceRevision: resolved.Revision, SourceDigest: resolved.Digest}
		// The dependency keeps the identity it was named by, as the manifest
		// records it; a transferred artifact is proven at its canonical
		// destination: its store, revision, trust and closeout (review
		// round 7, N25). The resolver authorized the redirect chain.
		proven := identity
		if resolved.CanonicalIdentity != nil {
			proven = *resolved.CanonicalIdentity
		}
		dependencyIndexes[key] = len(report.Manifest.Dependencies)
		if !resolved.Resolved {
			report.Blockers = append(report.Blockers, key+":"+resolved.State)
			report.Manifest.Dependencies = append(report.Manifest.Dependencies, entry)
			continue
		}
		if selected, exists := snapshotRevisions[proven.Project]; exists && selected != "" && resolved.Revision != selected {
			report.Blockers = append(report.Blockers, key+":source-revision-changed-during-resolution")
		} else if _, exists := snapshotRevisions[proven.Project]; !exists && resolved.Revision != "" {
			snapshotRevisions[proven.Project] = resolved.Revision
		}
		graphValid := true
		if reason := resolver.ValidateGraph(item.project, item.raw); reason != "" {
			graphValid = false
			entry.ResolutionState = reason
			report.Blockers = append(report.Blockers, key+":"+reason)
		}
		statusDone := resolved.Status == "done"
		if !statusDone {
			report.Blockers = append(report.Blockers, key+":not-done")
		}
		source, sourceErr := resolver.Roots.StoreFor(proven.Project)
		if sourceErr != nil {
			entry.ResolutionState = projectResolutionState(sourceErr)
			report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
			report.Manifest.Dependencies = append(report.Manifest.Dependencies, entry)
			continue
		}
		source = resolver.withSpecSnapshot(proven.Project, source)
		projectRoots[proven.Project] = ownershipSource{root: source.Root, list: Roadmaps(source.Root, source.FS).List}
		source.Federation.ProjectID = proven.Project
		source.Federation.Resolver = &resolver
		catalogue := acceptanceCatalogueFor(source)
		artifactValid := true
		if err := catalogue.verifyAtRevision(s.files, proven, resolved); err != nil {
			artifactValid = false
			entry.ResolutionState = err.Error()
			blocker := key + ":" + err.Error()
			if err.Error() == federatedSourceUncommitted {
				blocker += ": commit the artifact, its working file differs from its revision"
			}
			report.Blockers = append(report.Blockers, blocker)
		}
		// Same-project dependencies need the revision of their own artifact.
		// Using repository HEAD makes every unrelated evidence commit stale a
		// sealed milestone or roadmap. External dependencies retain the explicit
		// whole-repository pin checked below.
		if proven.Project == projectID {
			if stable := catalogue.lastChange(s.files, proven); stable != "" {
				entry.SourceRevision = stable
			}
			// Under an adopted closeout review policy a local milestone or
			// roadmap is closed by its explicit close, never by the status
			// its members give it: the edge asks the terminal projection,
			// along a chain that stops at a cycle (review round 6, N22).
			if statusDone && graphValid && !s.indexMaterial && (proven.Kind == "milestone" || proven.Kind == "roadmap") {
				if adopted, err := closeoutReviewPolicyAdopted(s.root, s.files); err != nil || adopted && !s.closed(localFederatedScope(proven)) {
					report.Blockers = append(report.Blockers, key+":closeout-not-terminal")
				}
			}
		}
		if proven.Project != projectID {
			// Do not recurse into source closeout when graph traversal has already
			// found a cycle or stale artifact. The blocker is conclusive, and
			// recursively asking each side of a cycle for its review would never
			// converge.
			gitlinkValid := true
			pin, pinErr := FederatedProjectTrustForIn(s.files, source.Root, proven.Project)
			if pinErr != nil {
				entry.ResolutionState = pinErr.Error()
				report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
			} else {
				entry.SourceContractDigest, entry.SourcePolicyDigest = pin.ContractDigest, pin.PolicyDigest
			}
			if !policy.Enabled {
				entry.ResolutionState = "consumer-trust-not-adopted"
				report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
			} else {
				accepted, exists := policy.TrustedProjects[proven.Project]
				if pinErr != nil {
					// The pin error was recorded above; retain the stable state.
				} else if !exists {
					entry.ResolutionState = "consumer-trust-not-adopted"
					report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
				} else if accepted != pin {
					entry.ResolutionState = "consumer-trust-stale"
					report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
				} else {
					if proven.Project == item.parent {
						// This edge remains inside the selected source repository;
						// its local artifacts inherit that repository's pin.
					} else if parentStore, parentErr := resolver.Roots.StoreFor(item.parent); parentErr != nil || !federatedGitlinkMatchesIn(s.files, parentStore.Root, source.Root, resolved.Revision) {
						gitlinkValid = false
						if parentErr != nil {
							entry.ResolutionState = projectResolutionState(parentErr)
						} else {
							entry.ResolutionState = "gitlink-revision-mismatch"
						}
						report.Blockers = append(report.Blockers, key+":"+entry.ResolutionState)
					}
				}
			}
			accepted, trusted := policy.TrustedProjects[proven.Project]
			proofInputsReady := graphValid && statusDone && artifactValid && pinErr == nil && policy.Enabled && trusted && accepted == pin && gitlinkValid
			if proofInputsReady {
				bundleID, bundleDigest, subjectDigest, planDigest, contracts, evidence, proofBlockers := federatedProofFor(source).prove(s.files, proven, resolved.Revision)
				entry.ReviewBundleID, entry.ReviewBundleDigest = bundleID, bundleDigest
				entry.ImplementationDigest, entry.PlanDigest = subjectDigest, planDigest
				entry.GoverningContracts, entry.Evidence = contracts, evidence
				report.Blockers = append(report.Blockers, proofBlockers...)
				if len(proofBlockers) > 0 {
					entry.ResolutionState = "source-evidence-incomplete"
				}
			}
		}
		report.Manifest.Dependencies = append(report.Manifest.Dependencies, entry)
		for _, dep := range resolved.Dependencies {
			queue = append(queue, federatedQueuedRef{project: dep.Project, parent: proven.Project, raw: dep.String(), relationship: "prerequisite"})
		}
	}
	for project, selected := range snapshotRevisions {
		if selected == "" {
			continue
		}
		root, ok := projectRoots[project]
		if ok && gitHeadAtRootIn(s.files, root.root, federatedAcceptanceProducer) != selected {
			report.Blockers = append(report.Blockers, "source-snapshot-changed-during-resolution:"+project)
		}
	}
	report.Blockers = append(report.Blockers, federatedOwnershipConflicts(projectRoots, resolver)...)
	report = fedcap.Finalize(report)
	return report, nil
}

func (source acceptanceCatalogue) artifactPath(files Files, identity ArtifactRef) string {
	var path string
	if identity.Kind == "spec" {
		sp, err := source.spec(identity.Slug)
		if err != nil {
			return ""
		}
		path = sp.Path
	} else {
		rm, err := source.roadmap(identity.Slug)
		if err != nil {
			return ""
		}
		path = rm.Path
	}
	rel, err := filepath.Rel(source.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if err := ValidateArtifactPathIn(files, source.root, rel, false); err != nil {
		return ""
	}
	return rel
}

func (source acceptanceCatalogue) lastChange(files Files, identity ArtifactRef) string {
	rel := source.artifactPath(files, identity)
	if rel == "" {
		return ""
	}
	out, err := captureFederatedGit(files, source.root, "log", "-1", "--format=%H", "--", rel)
	if err != nil {
		markFederatedGitReadUnknown(files, source.root, "federated artifact history could not be read")
		return ""
	}
	return strings.TrimSpace(string(out))
}

func collectFederatedRoadmapEdges(project string, rm *Roadmap) []federatedRoadmapEdge {
	edges := []federatedRoadmapEdge{}
	add := func(raw, kind, relationship string) {
		if raw == "" {
			return
		}
		if !strings.Contains(raw, ":") {
			if kind == "milestone" {
				raw = "milestone:" + rm.Slug + "/" + raw
			} else {
				raw = kind + ":" + raw
			}
		}
		edges = append(edges, federatedRoadmapEdge{project: project, raw: raw, relationship: relationship})
	}
	for _, ref := range rm.DependsOn {
		add(ref, "roadmap", "prerequisite")
	}
	for _, ref := range rm.Consumes {
		add(ref, "roadmap", "outcome-consumption")
	}
	for _, milestone := range rm.Milestones {
		for _, ref := range milestone.After {
			add(ref, "milestone", "prerequisite")
		}
		for _, ref := range milestone.Specs {
			add(ref, "spec", "ownership")
		}
		for _, ref := range milestone.Consumes {
			add(ref, "roadmap", "outcome-consumption")
		}
	}
	return edges
}

const federatedSourceUncommitted = "source-artifact-uncommitted"

func (source acceptanceCatalogue) verifyAtRevision(files Files, identity ArtifactRef, resolved ArtifactResolution) error {
	if resolved.Revision == "" {
		return fmt.Errorf("source-revision-unavailable")
	}
	rel := source.artifactPath(files, identity)
	if rel == "" {
		return fmt.Errorf("unavailable-artifact")
	}
	committed, err := captureFederatedGit(files, source.root, "show", resolved.Revision+":"+rel)
	if err != nil {
		return fmt.Errorf("source-revision-unavailable")
	}
	sum := sha256.Sum256(committed)
	if hex.EncodeToString(sum[:]) != resolved.Digest {
		return errors.New(federatedSourceUncommitted)
	}
	return nil
}

func federatedGitlinkMatchesIn(files Files, parent, child string, revision string) bool {
	top, err := captureFederatedGit(files, child, "rev-parse", "--show-toplevel")
	if err != nil {
		markFederatedGitReadUnknown(files, child, "federated child Git root could not be identified")
		return true // sibling checkouts have no consumer gitlink to compare.
	}
	if !sameProjectRoot(files, child, strings.TrimSpace(string(top))) {
		return true // sibling checkouts have no consumer gitlink to compare.
	}
	parentTop, err := captureFederatedGit(files, parent, "rev-parse", "--show-toplevel")
	if err != nil {
		markFederatedGitReadUnknown(files, parent, "federated parent Git root could not be identified")
		return true
	}
	if !sameProjectRoot(files, parent, strings.TrimSpace(string(parentTop))) {
		return true
	}
	parentReal, err1 := files.EvalSymlinks(parent)
	childReal, err2 := files.EvalSymlinks(child)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(parentReal, childReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true // sibling project, explicitly selected in Roots.
	}
	listing, err := captureFederatedGit(files, parent, "ls-tree", "HEAD", "--", filepath.ToSlash(rel))
	if err != nil {
		return false
	}
	fields := strings.Fields(string(listing))
	if len(fields) < 3 || fields[0] != "160000" || fields[1] != "commit" {
		return false
	}
	return fields[2] == revision
}

// federatedGitlinkMatches reads the filesystem directly; federatedGitlinkMatchesIn reads the operation's files.
func federatedGitlinkMatches(parent, child string, revision string) bool {
	return federatedGitlinkMatchesIn(NativeFiles(), parent, child, revision)
}

// federatedSourceProofResult is what the source proof reader returns.
type federatedSourceProofResult struct {
	BundleID, BundleDigest, SubjectDigest, PlanDigest string
	Contracts                                         []string
	Evidence                                          []FederatedDependencyEvidence
	Blockers                                          []string
}

type federatedProofReader struct {
	root     string
	closeout func(string) (CloseoutState, error)
	verify   func(string) (ReviewBundleVerification, error)
	sealed   func(*ReviewBundle) bool
	spec     func(string) (*Spec, error)
}

func federatedProofFor(s ProjectRead) federatedProofReader {
	return federatedProofReader{root: s.Root, closeout: Closeouts(s).GetCloseoutState,
		verify: Verification(s).VerifyReviewBundle, sealed: closeoutMembersFor(s).sealedDeclarationHolds, spec: Specs(s).Get}
}

// prove verifies one federated dependency from its source's
// review. A closeout asks it for the same dependency from several roadmaps
// (64 proofs, 39 distinct, in one harne8 closeout); within one read-view
// operation the answer is a function of that operation's reads, so it is
// computed once per operation and producer, like the review ledger (spec
// pose-federated-source-proof-is-computed-once-per-operation).
func (source federatedProofReader) prove(files Files, identity ArtifactRef, pinnedRevision string) (string, string, string, string, []string, []FederatedDependencyEvidence, []string) {
	// The key holds the whole identity, every field of it, so two scopes that
	// differ in any field (two milestones of one roadmap) are proved apart
	// (review F2).
	key := "federated-source-proof\x00" + filepath.Clean(source.root) + "\x00" + fmt.Sprintf("%#v", identity) + "\x00" + pinnedRevision
	result, _, memoErr := memoizedLedgerRead(files, key, func() (federatedSourceProofResult, error) {
		bundleID, bundleDigest, subjectDigest, planDigest, contracts, evidence, blockers := source.compute(files, identity, pinnedRevision)
		return federatedSourceProofResult{bundleID, bundleDigest, subjectDigest, planDigest, contracts, evidence, blockers}, nil
	})
	if memoErr != nil {
		return "", "", "", "", nil, nil, []string{localFederatedScope(identity) + ":source-proof-unavailable"}
	}
	result = deepCopyValue(result)
	return result.BundleID, result.BundleDigest, result.SubjectDigest, result.PlanDigest, result.Contracts, result.Evidence, result.Blockers
}

// compute reads the source's closeout state and review
// and proves the dependency from them.
func (source federatedProofReader) compute(files Files, identity ArtifactRef, pinnedRevision string) (string, string, string, string, []string, []FederatedDependencyEvidence, []string) {
	scope := localFederatedScope(identity)
	state, err := source.closeout(scope)
	if err != nil || !state.Terminal {
		return "", "", "", "", nil, nil, []string{scope + ":source-closeout-not-terminal"}
	}
	// A milestone or roadmap the source closed without its own review, under
	// its adopted closeout review policy, is proven by the receipt of that
	// close: the source's policy decides, never the consumer's. Its members
	// are federated with their own reviews (spec
	// pose-closeout-review-policy-by-cost-benefit).
	if receipt := state.CloseoutReceipt; receipt != nil && !receipt.Decision.Required && (identity.Kind == "milestone" || identity.Kind == "roadmap") {
		raw, err := json.Marshal(receipt)
		if err != nil {
			return "", "", "", "", nil, nil, []string{scope + ":source-closeout-receipt-unreadable"}
		}
		return "closeout-receipt:" + scope, "sha256:" + digestHex(raw), receipt.SubjectDigest, receipt.PolicyDigest, nil, nil, nil
	}
	verification, err := source.verify(scope)
	// A milestone its roadmap declares has no review of its own: what a consumer can
	// hold is the review of that roadmap, which sealed the declaration.
	if err == nil && identity.Kind == "milestone" && strings.HasPrefix(verification.ApprovalOrigin, "declared:") {
		verification, err = source.verify("roadmap:" + identity.Slug)
	}
	if err != nil || !verification.Fresh || !verification.Approved || verification.Bundle == nil || verification.Attestation == nil || !source.sealed(verification.Bundle) {
		return "", "", "", "", nil, nil, []string{scope + ":source-review-not-approved"}
	}
	bundle := verification.Bundle
	eligible := federatedSourceEvidenceEligibilityIn(files, source.root, pinnedRevision, bundle.Payload.Subject.Head)
	if identity.Kind == "spec" {
		spec, err := source.spec(identity.Slug)
		if err != nil {
			return "", "", "", "", nil, nil, []string{scope + ":unavailable-artifact"}
		}
		targets, _, err := ParseDeliveryTargets(*spec)
		if err != nil || len(targets) == 0 {
			return bundle.BundleID, bundle.BundleDigest, bundle.Payload.Subject.ImplementationDigest, bundle.Payload.Plan.PlanDigest, bundle.Payload.GoverningContracts, nil, []string{scope + ":source-delivery-target-missing"}
		}
		profiles, err := loadFederatedDeliveryProfiles(files, source.root)
		if err != nil {
			return bundle.BundleID, bundle.BundleDigest, bundle.Payload.Subject.ImplementationDigest, bundle.Payload.Plan.PlanDigest, bundle.Payload.GoverningContracts, nil, []string{scope + ":source-delivery-profile-unavailable"}
		}
		blockers := []string{}
		for _, target := range targets {
			profile, ok := profiles[target.Profile]
			if !ok || profile.Kind != target.Kind {
				blockers = append(blockers, scope+":source-delivery-profile-unsupported")
				continue
			}
			seen := map[string]bool{}
			for _, evidence := range bundle.Payload.Evidence {
				if eligible(evidence) && moduleMatchesTarget(evidence.Module, target.Module) {
					seen[evidence.EvidenceClass] = true
				}
			}
			for _, required := range profile.RequiredEvidenceClasses {
				if !seen[required] {
					blockers = append(blockers, scope+":source-delivery-evidence-missing:"+target.Ref+":"+required)
				}
			}
			if len(profile.AnyEvidenceClasses) > 0 {
				found := false
				for _, class := range profile.AnyEvidenceClasses {
					found = found || seen[class]
				}
				if !found {
					blockers = append(blockers, scope+":source-delivery-evidence-missing:"+target.Ref+":one-of")
				}
			}
		}
		proof := federatedBundleEvidence(files, bundle, eligible)
		return bundle.BundleID, bundle.BundleDigest, bundle.Payload.Subject.ImplementationDigest, bundle.Payload.Plan.PlanDigest, bundle.Payload.GoverningContracts, proof, uniqueSorted(blockers)
	}
	return bundle.BundleID, bundle.BundleDigest, bundle.Payload.Subject.ImplementationDigest, bundle.Payload.Plan.PlanDigest, bundle.Payload.GoverningContracts, federatedBundleEvidence(files, bundle, eligible), nil
}

// A fresh approved source bundle already checked provenance. A carried result
// can additionally prove delivery only if it ran after the reviewed subject
// and belongs to the pinned source history. An earlier or unknown result never
// observed the implementation being federated.
func federatedSourceEvidenceEligibility(root, pinnedHead, subjectHead string) func(ReviewBundleEvidence) bool {
	return federatedSourceEvidenceEligibilityIn(NativeFiles(), root, pinnedHead, subjectHead)
}

func federatedSourceEvidenceEligibilityIn(files Files, root, pinnedHead, subjectHead string) func(ReviewBundleEvidence) bool {
	ancestry := map[string]bool{}
	return func(evidence ReviewBundleEvidence) bool {
		if evidence.Outcome != "pass" {
			return false
		}
		if evidence.SubjectObservation == "observed" {
			return true
		}
		if evidence.SubjectObservation != "carried-forward" || evidence.SubjectDigest != "" || evidence.ProvenanceDigest == "" ||
			!isGitRevision(subjectHead) || !isGitRevision(evidence.GitHead) || !isGitRevision(pinnedHead) {
			return false
		}
		if allowed, ok := ancestry[evidence.GitHead]; ok {
			return allowed
		}
		allowed := federatedGitAncestorIn(files, root, subjectHead, evidence.GitHead) &&
			federatedGitAncestorIn(files, root, evidence.GitHead, pinnedHead)
		ancestry[evidence.GitHead] = allowed
		return allowed
	}
}

func localFederatedScope(identity ArtifactRef) string {
	if identity.Kind == "milestone" {
		return "milestone:" + identity.Slug + "/" + identity.Milestone
	}
	return identity.Kind + ":" + identity.Slug
}

func federatedBundleEvidence(files Files, bundle *ReviewBundle, eligible func(ReviewBundleEvidence) bool) []FederatedDependencyEvidence {
	evidence := []FederatedDependencyEvidence{}
	for _, item := range bundle.Payload.Evidence {
		if eligible(item) {
			evidence = append(evidence, FederatedDependencyEvidence{ID: item.ID, Check: item.Check, EvidenceClass: item.EvidenceClass, SubjectObservation: item.SubjectObservation})
		}
	}
	sort.Slice(evidence, func(i, j int) bool {
		if evidence[i].EvidenceClass != evidence[j].EvidenceClass {
			return evidence[i].EvidenceClass < evidence[j].EvidenceClass
		}
		return evidence[i].ID < evidence[j].ID
	})
	return evidence
}

func loadFederatedDeliveryProfiles(files Files, root string) (map[string]DeliveryProfile, error) {
	raw, err := files.ReadFile(InstancePath(root, "indexes/validation-matrix.json"))
	if err != nil {
		return nil, err
	}
	var matrix struct {
		DeliveryProfiles map[string]DeliveryProfile `json:"deliveryProfiles"`
	}
	if err := json.Unmarshal(raw, &matrix); err != nil || len(matrix.DeliveryProfiles) == 0 {
		return nil, fmt.Errorf("unsupported delivery profile contract")
	}
	return matrix.DeliveryProfiles, nil
}

type ownershipSource struct {
	root string
	list func() ([]Roadmap, error)
}

func federatedOwnershipConflicts(projectRoots map[string]ownershipSource, resolver ArtifactResolver) []string {
	owners := map[string]string{}
	blockers := []string{}
	for project, source := range projectRoots {
		roadmaps, err := source.list()
		if err != nil {
			blockers = append(blockers, "federated-ownership-unavailable:"+project)
			continue
		}
		for _, roadmap := range roadmaps {
			if roadmap.Status != "active" {
				continue
			}
			for _, milestone := range roadmap.Milestones {
				for _, raw := range milestone.Specs {
					if !strings.Contains(raw, ":") {
						raw = "spec:" + raw
					}
					resolved := resolver.Resolve(project, raw)
					if !resolved.Resolved || resolved.Identity.Kind != "spec" {
						continue
					}
					key := resolved.Identity.String()
					owner := (ArtifactRef{Project: project, Kind: "roadmap", Slug: roadmap.Slug}).String()
					if previous := owners[key]; previous != "" && previous != owner {
						blockers = append(blockers, "conflicting-roadmap-ownership:"+key)
					} else {
						owners[key] = owner
					}
				}
			}
		}
	}
	return uniqueSorted(blockers)
}

func gitHeadAtRoot(root string) string {
	return gitHeadAtRootIn(NativeFiles(), root, federatedAcceptanceProducer)
}

func gitHeadAtRootIn(files Files, root, producer string) string {
	top, err := captureFederatedGitAs(files, root, producer, "rev-parse", "--show-toplevel")
	if err != nil || !sameProjectRoot(files, root, strings.TrimSpace(string(top))) {
		markFederatedGitReadUnknown(files, root, "federated Git root could not be identified")
		return ""
	}
	if head, err := captureFederatedGitAs(files, root, producer, "rev-parse", "--verify", "HEAD"); err == nil {
		return strings.TrimSpace(string(head))
	} else {
		markFederatedGitReadUnknown(files, root, "federated source revision could not be read")
	}
	return ""
}

const federatedAcceptanceProducer = "federated-acceptance"

func captureFederatedGit(files Files, root string, args ...string) ([]byte, error) {
	return captureFederatedGitAs(files, root, federatedAcceptanceProducer, args...)
}

func captureFederatedGitAs(files Files, root, fallbackProducer string, args ...string) ([]byte, error) {
	producer := governanceProducerFromFiles(files, fallbackProducer)
	return CaptureGovernanceRawHistoryGitIn(files, root, producer, fedcap.MaxGovernanceInputBytes, args...)
}

func markFederatedGitReadUnknown(files Files, root, reason string) {
	view, _ := governanceReadViewFromFiles(files)
	if view == nil || !hasGitMetadataIn(FilesOrNative(files), root) {
		return
	}
	if view.operation != nil && view.operation.mayOmitPrimaryRevision(root) {
		return
	}
	producer := governanceProducerFromFiles(files, federatedAcceptanceProducer)
	markGovernanceReadUnknownForProject(files, root, "", producer, reason)
}

func federatedGitAncestorIn(files Files, root, older, newer string) bool {
	producer := governanceProducerFromFiles(files, federatedAcceptanceProducer)
	_, err := CaptureGovernanceRawHistoryGitIn(files, root, producer, fedcap.MaxGovernanceInputBytes, "merge-base", "--is-ancestor", older, newer)
	if err == nil {
		return true
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false
	}
	markFederatedGitReadUnknown(files, root, "federated evidence ancestry could not be verified")
	return false
}

func projectResolutionState(err error) string {
	var conflict ProjectBindingConflictError
	var ambiguous ProjectAmbiguousError
	if strings.Contains(err.Error(), "unknown project") {
		return "unknown-project"
	}
	if strings.Contains(err.Error(), "unavailable") {
		return "unavailable-project"
	}
	if errors.As(err, &conflict) || errors.As(err, &ambiguous) {
		return "conflicting-project-binding"
	}
	return "unavailable-project"
}
