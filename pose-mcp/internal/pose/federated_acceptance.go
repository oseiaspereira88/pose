package pose

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"crypto/sha256"
	fedcap "github.com/harne8/pose-mcp/internal/federation"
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

func isGitRevision(value string) bool { return fedcap.IsRevision(value) }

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
	return s.federatedAcceptance(projectID, ArtifactRef{Project: projectID, Kind: "roadmap", Slug: slug}, fedcap.RoadmapEdges(projectID, acceptanceRoadmap(*rm)), resolver)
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
	return s.federatedAcceptance(projectID, coordinator, fedcap.RoadmapEdges(projectID, acceptanceRoadmap(selected)), resolver)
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
	edges := fedcap.ForeignEdges(projectID, sp.DependsOn)
	if len(edges) == 0 {
		return FederatedRoadmapAcceptanceReport{}, false, nil
	}
	coordinator := ArtifactRef{Project: projectID, Kind: "spec", Slug: slug}
	if resolver.Roots == nil {
		// Fail closed without failing the command: a checkout with no roots
		// can still read the spec but can never close it.
		return fedcap.Blocked(coordinator, s.lastChange(s.files, coordinator), "project-roots-unavailable"), true, nil
	}
	report, err := s.federatedAcceptance(projectID, coordinator, edges, resolver)
	return report, true, err
}

func (s AcceptanceReader) federatedAcceptance(projectID string, coordinator ArtifactRef, edges []fedcap.Edge, resolver ArtifactResolver) (FederatedRoadmapAcceptanceReport, error) {
	policy, policyDigest, err := LoadFederatedRoadmapPolicyIn(s.files, s.root)
	if err != nil {
		return FederatedRoadmapAcceptanceReport{}, err
	}
	acceptance := fedcap.Acceptance{
		Project: projectID, Coordinator: coordinator, Policy: policy, PolicyDigest: policyDigest,
		Local: fedcap.Source{
			Root: s.root, Roadmaps: acceptanceRoadmaps(s.root, s.files),
			LastChange: func(identity ArtifactRef) string { return s.lastChange(s.files, identity) },
		},
		Resolve: func(project, raw string) fedcap.Resolution {
			return federationResolution(resolver.Resolve(project, raw))
		},
		Graph: resolver.ValidateGraph,
		Open: func(project string) (fedcap.Source, error) {
			source, err := resolver.Roots.StoreFor(project)
			if err != nil {
				return fedcap.Source{}, fedcap.StateError(projectResolutionState(err))
			}
			source = resolver.withSpecSnapshot(project, source)
			source.Federation.ProjectID = project
			source.Federation.Resolver = &resolver
			return s.acceptanceSource(source), nil
		},
		Gitlink: func(parent string, source fedcap.Source, revision string) error {
			store, err := resolver.Roots.StoreFor(parent)
			if err != nil {
				return fedcap.StateError(projectResolutionState(err))
			}
			if !federatedGitlinkMatchesIn(s.files, store.Root, source.Root, revision) {
				return fedcap.StateError("gitlink-revision-mismatch")
			}
			return nil
		},
		Head: func(root string) string { return gitHeadAtRootIn(s.files, root, federatedAcceptanceProducer) },
	}
	if !s.indexMaterial {
		acceptance.ClosedLocally = func(identity ArtifactRef) bool {
			adopted, err := closeoutReviewPolicyAdopted(s.root, s.files)
			return err == nil && (!adopted || s.closed(localFederatedScope(identity)))
		}
	}
	return acceptance.Report(edges), nil
}

// acceptanceSource reads another project through the coordinator's files.
func (s AcceptanceReader) acceptanceSource(source ProjectRead) fedcap.Source {
	catalogue := acceptanceCatalogueFor(source)
	return fedcap.Source{
		Root: source.Root, Roadmaps: acceptanceRoadmaps(source.Root, source.FS),
		AtRevision: func(identity ArtifactRef, resolved fedcap.Resolution) error {
			return catalogue.verifyAtRevision(s.files, identity, resolved.Revision, resolved.Digest)
		},
		LastChange: func(identity ArtifactRef) string { return catalogue.lastChange(s.files, identity) },
		Trust: func() (FederatedProjectTrust, error) {
			return FederatedProjectTrustForIn(s.files, source.Root, source.Federation.ProjectID)
		},
		Prove: func(identity ArtifactRef, revision string) fedcap.SourceProof {
			return federatedProofFor(source).prove(s.files, identity, revision)
		},
	}
}

func federationResolution(v ArtifactResolution) fedcap.Resolution {
	return fedcap.Resolution{Identity: v.Identity, Status: v.Status, Revision: v.Revision, Digest: v.Digest, Resolved: v.Resolved, State: v.State,
		Dependencies: v.Dependencies, CanonicalIdentity: v.CanonicalIdentity, RedirectCrossings: v.redirectCrossings}
}

func acceptanceRoadmap(roadmap Roadmap) fedcap.Roadmap {
	out := fedcap.Roadmap{Slug: roadmap.Slug, Active: roadmap.Status == "active", DependsOn: roadmap.DependsOn, Consumes: roadmap.Consumes}
	for _, milestone := range roadmap.Milestones {
		out.Milestones = append(out.Milestones, fedcap.Milestone{After: milestone.After, Specs: milestone.Specs, Consumes: milestone.Consumes})
	}
	return out
}

func acceptanceRoadmaps(root string, files Files) func() ([]fedcap.Roadmap, error) {
	return func() ([]fedcap.Roadmap, error) {
		listed, err := Roadmaps(root, files).List()
		out := make([]fedcap.Roadmap, 0, len(listed))
		for _, roadmap := range listed {
			out = append(out, acceptanceRoadmap(roadmap))
		}
		return out, err
	}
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

const federatedSourceUncommitted = fedcap.UncommittedSource

func (source acceptanceCatalogue) verifyAtRevision(files Files, identity ArtifactRef, revision, digest string) error {
	if revision == "" {
		return fmt.Errorf("source-revision-unavailable")
	}
	rel := source.artifactPath(files, identity)
	if rel == "" {
		return fmt.Errorf("unavailable-artifact")
	}
	committed, err := captureFederatedGit(files, source.root, "show", revision+":"+rel)
	if err != nil {
		return fmt.Errorf("source-revision-unavailable")
	}
	sum := sha256.Sum256(committed)
	if hex.EncodeToString(sum[:]) != digest {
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
func (source federatedProofReader) prove(files Files, identity ArtifactRef, pinnedRevision string) fedcap.SourceProof {
	// The key holds the whole identity, every field of it, so two scopes that
	// differ in any field (two milestones of one roadmap) are proved apart
	// (review F2).
	key := "federated-source-proof\x00" + filepath.Clean(source.root) + "\x00" + fmt.Sprintf("%#v", identity) + "\x00" + pinnedRevision
	result, _, err := memoizedLedgerRead(files, key, func() (fedcap.SourceProof, error) {
		return source.reader(files).Prove(identity, pinnedRevision), nil
	})
	if err != nil {
		return fedcap.SourceProof{Blockers: []string{localFederatedScope(identity) + ":source-proof-unavailable"}}
	}
	return deepCopyValue(result)
}

func (source federatedProofReader) reader(files Files) fedcap.SourceReader {
	return fedcap.SourceReader{
		Close: func(scope string) (fedcap.SourceClose, error) {
			state, err := source.closeout(scope)
			out := fedcap.SourceClose{Terminal: state.Terminal}
			if receipt := state.CloseoutReceipt; receipt != nil && !receipt.Decision.Required {
				out.Receipt, out.ReceiptSubject, out.ReceiptPlan = receipt, receipt.SubjectDigest, receipt.PolicyDigest
			}
			return out, err
		},
		Review: func(scope string) fedcap.SourceReview {
			v, err := source.verify(scope)
			if err != nil {
				return fedcap.SourceReview{}
			}
			out := fedcap.SourceReview{Declared: strings.HasPrefix(v.ApprovalOrigin, "declared:")}
			if !v.Fresh || !v.Approved || v.Bundle == nil || v.Attestation == nil || !source.sealed(v.Bundle) {
				return out
			}
			payload := v.Bundle.Payload
			out.Approved, out.SubjectHead = true, payload.Subject.Head
			out.SourceProof = fedcap.SourceProof{BundleID: v.Bundle.BundleID, BundleDigest: v.Bundle.BundleDigest, SubjectDigest: payload.Subject.ImplementationDigest, PlanDigest: payload.Plan.PlanDigest, Contracts: payload.GoverningContracts}
			for _, item := range payload.Evidence {
				out.Evidence = append(out.Evidence, federatedEvidence(item))
			}
			return out
		},
		Targets: func(slug string) ([]fedcap.DeliveryTarget, error) {
			spec, err := source.spec(slug)
			if err != nil {
				return nil, err
			}
			targets, _, err := ParseDeliveryTargets(*spec)
			if err != nil || len(targets) == 0 {
				return nil, fedcap.ErrNoTargets
			}
			out := make([]fedcap.DeliveryTarget, 0, len(targets))
			for _, target := range targets {
				out = append(out, fedcap.DeliveryTarget{Ref: target.Ref, Kind: target.Kind, Module: target.Module, Profile: target.Profile})
			}
			return out, nil
		},
		Profiles: func() (map[string]fedcap.DeliveryProfile, error) {
			return loadFederatedDeliveryProfiles(files, source.root)
		},
		Ancestor: func(older, newer string) bool { return federatedGitAncestorIn(files, source.root, older, newer) },
		Covers:   moduleMatchesTarget,
	}
}

func federatedEvidence(item ReviewBundleEvidence) fedcap.EvidenceRecord {
	return fedcap.EvidenceRecord{
		FederatedDependencyEvidence: FederatedDependencyEvidence{ID: item.ID, Check: item.Check, EvidenceClass: item.EvidenceClass, SubjectObservation: item.SubjectObservation},
		Module:                      item.Module, Outcome: item.Outcome, SubjectDigest: item.SubjectDigest, ProvenanceDigest: item.ProvenanceDigest, GitHead: item.GitHead,
	}
}

func localFederatedScope(identity ArtifactRef) string { return fedcap.LocalScope(identity) }

func loadFederatedDeliveryProfiles(files Files, root string) (map[string]fedcap.DeliveryProfile, error) {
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
	profiles := make(map[string]fedcap.DeliveryProfile, len(matrix.DeliveryProfiles))
	for id, profile := range matrix.DeliveryProfiles {
		profiles[id] = fedcap.DeliveryProfile{Kind: profile.Kind, Required: profile.RequiredEvidenceClasses, Any: profile.AnyEvidenceClasses}
	}
	return profiles, nil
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
