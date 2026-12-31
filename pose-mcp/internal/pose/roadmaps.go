package pose

import (
	specapi "github.com/harne8/pose-mcp/internal/specs"

	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"sort"
	"strings"
	"time"
)

type Roadmap = specapi.Roadmap
type Milestone = specapi.Milestone

// Progress binds roadmap queries to this operation's review and federation policies.
func Progress[S readInput](input S) specapi.Progress {
	return progressInWalk(projectRead(input), proofWalk{})
}

func progressInWalk(s ProjectRead, walk proofWalk) specapi.Progress {
	members := closeoutMembersInWalk(s, walk)
	return specapi.Progress{
		Roadmaps: Roadmaps(s.Root, s.FS), Specs: Specs(s), Adopted: func() (bool, error) { return closeoutReviewPolicyAdopted(s.Root, FilesOrNative(s.FS)) },
		Closed:   receiptLookupInWalk(s, walk).closed,
		Approved: func(ref string) (bool, error) { return scopeApproved(reviewChecksInWalk(s, walk).ReviewCheck, ref) },
		Refused: func(scope string) bool {
			return milestoneReviewRefused(ReviewArchiveFor(s), ReviewRecordsFor(s.Root, s.FS), scope)
		},
		Canonical: members.canonicalMember, ExternalDone: func(raw string) bool { return externalMemberDone(s.Federation.Resolver, s.Federation.ProjectID, raw) }, Terminal: terminalStatuses,
		Historical: func(slug string) bool {
			return closeoutPolicyInWalk(s, walk).closeoutScopeHistorical(ScopeRef{Kind: "roadmap", Slug: slug})
		},
		SoleMember: func(ref string) (string, bool) {
			parsed, err := ParseScopeRef(ref)
			if err != nil {
				return "", false
			}
			return members.soleMemberOf(parsed)
		},
		LocalMilestone: func(raw string) bool {
			ref, err := ParseArtifactRef(raw)
			return err == nil && ref.Kind == "milestone" && ref.Project == ""
		},
	}
}

// soleMemberOf names the spec a milestone is made of, when it is made of one local spec.
func (s closeoutMembers) soleMemberOf(scope ScopeRef) (string, bool) {
	if scope.Kind != "milestone" {
		return "", false
	}
	rm, err := s.roadmap(scope.Roadmap)
	if err != nil {
		return "", false
	}
	for _, milestone := range rm.Milestones {
		if milestone.ID != scope.Milestone || len(milestone.Specs) != 1 {
			continue
		}
		if slug, external := s.canonicalMember(milestone.Specs[0]); !external {
			return strings.TrimPrefix(slug, "spec:"), true
		}
	}
	return "", false
}

// declaredUnreviewed returns the reason a roadmap gives for a milestone standing with no
// review: it applies to a milestone whose members are all terminal.
func (s scopeLifecycle) declaredUnreviewed(scope ScopeRef) string {
	if scope.Kind != "milestone" {
		return ""
	}
	rm, err := s.roadmap(scope.Roadmap)
	if err != nil || rm.UnreviewedMilestones == "" {
		return ""
	}
	specs, err := s.list("", "")
	if err != nil {
		return ""
	}
	statuses := map[string]string{}
	for _, sp := range specs {
		statuses[sp.Slug] = sp.Status
	}
	for _, milestone := range rm.Milestones {
		if milestone.ID == scope.Milestone && specapi.MembersTerminal(milestone, statuses, "", s.canonicalMember, func(raw string) bool { return externalMemberDone(s.resolver, s.project, raw) }, terminalStatuses) {
			return rm.UnreviewedMilestones
		}
	}
	return ""
}

func scopeApproved(checkReview func(string) (ReviewEvaluation, error), ref string) (bool, error) {
	eval, err := checkReview(ref)
	if err != nil {
		return false, err
	}
	return eval.Approved || !eval.Required, nil
}

// milestonesWithRecordedApproval says which of refs stand approved on file: the
// latest bundle of the scope, whose latest attestation approves it. It goes through
// the canonical readers and verifies nothing, since `pose state --attention` asks this
// about every candidate of the repository, where a review each costs minutes: an
// approval gone stale is for the milestone's own close to refuse. A record that cannot
// be read is an error, never an absence.
func (s reviewHistoryReader) milestonesWithRecordedApproval(refs []string) (recorded, refused map[string]bool, err error) {
	recorded, refused = map[string]bool{}, map[string]bool{}
	if len(refs) == 0 {
		return recorded, refused, nil
	}
	attestations, err := s.readAttestations("")
	if err != nil {
		return nil, nil, err
	}
	latest, err := s.latestBundlesOf(refs)
	if err != nil {
		return nil, nil, err
	}
	attempts, err := s.readAttempts("")
	if err != nil {
		return nil, nil, err
	}
	decided := map[string]ReviewAttestation{}
	for _, att := range attestations.Attestations {
		if current, seen := decided[att.BundleID]; !seen || attestationLess(current, att) {
			decided[att.BundleID] = att
		}
	}
	for ref, bundles := range latest {
		approved := true
		for _, bundle := range bundles {
			if !attestations.Coverage.CompleteFor(bundle) {
				return nil, nil, fmt.Errorf("pose: the attestations of %s could not all be read", ref)
			}
			decision := decided[bundle].Decision
			approved = approved && reviewDecisionApproves(decision)
			refused[ref] = refused[ref] || decision == "rejected" || decision == "changes-requested"
		}
		recorded[ref] = approved
	}
	// The same veto as milestoneReviewRefused, from one read of the attempts.
	latestAttempt := map[string]string{}
	for _, attempt := range attempts.Attempts {
		latestAttempt[attempt.Scope] = attempt.Decision
	}
	for _, ref := range refs {
		decision := latestAttempt[ref]
		refused[ref] = refused[ref] || decision == "rejected" || decision == "changes-requested" || !attempts.Coverage.CompleteFor(ref)
	}
	return recorded, refused, nil
}

// Milestone queries visit the same legacy ledger for every receipt. Cache
// only the prefix parser's answer, including ambiguity. Each producer
// reads the governed bytes and validates the requested seal time.
type bundleScopePrefix struct {
	ref              string
	found, ambiguous bool
}

var bundleScopePrefixes = newKeptCache[bundleScopePrefix](8192)

func readBundleScopePrefix(raw []byte) (string, bool, bool) {
	digest := sha256.Sum256(raw)
	p := bundleScopePrefixes.get(string(digest[:]), func() (bundleScopePrefix, bool) {
		ref, found, ambiguous := sniffJSONString(raw, "payload", "scope", "ref")
		return bundleScopePrefix{ref, found, ambiguous}, len(ref) <= 1024
	})
	return p.ref, p.found, p.ambiguous
}

// Read the prefix once per file and producer in an audited operation.
// Return the bytes only to the first caller. A later caller needing the
// seal time reads the same captured bytes, without retaining another copy.
func bundleScopeIn(files Files, file string) (bundleScopePrefix, []byte, error) {
	var raw []byte
	prefix, _, err := memoizedLedgerRead(files, "bundle-scope\x00"+file, func() (bundleScopePrefix, error) {
		var err error
		raw, err = files.ReadFile(file)
		if err != nil {
			return bundleScopePrefix{}, err
		}
		ref, found, ambiguous := readBundleScopePrefix(raw)
		return bundleScopePrefix{ref, found, ambiguous}, nil
	})
	return prefix, raw, err
}

// latestBundlesOf names the bundles sealed last for each of refs, more than one when
// they share the instant: seal times have a resolution of a second, so all of them
// have to approve, as attestationLess reads a tie. It takes scope and seal time from
// each record without materializing it, which would take most of a minute here. A
// record that does not settle them may be any scope's, so it is an error.
func (s reviewHistoryReader) latestBundlesOf(refs []string) (map[string][]string, error) {
	wanted := map[string]bool{}
	for _, ref := range refs {
		wanted[ref] = true
	}
	dir := reviewBundlesDir(s.root)
	entries, err := s.files.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	type bundleRecord struct{ id, file string }
	records := []bundleRecord{}
	for _, entry := range entries {
		if id, isBundle := strings.CutSuffix(entry.Name(), ".json"); isBundle {
			records = append(records, bundleRecord{id, filepath.Join(dir, entry.Name())})
		}
	}
	// A bundle kept by scope is read only for a wanted scope: its
	// directory names it (spec pose-evidence-ledgers-keyed-by-scope R1).
	index, err := s.keyedEvidence()
	if err != nil {
		return nil, err
	}
	for id, b := range index.Bundles {
		if wanted[b.Scope] {
			records = append(records, bundleRecord{id, filepath.Join(s.root, filepath.FromSlash(path.Join(b.Rel, keyedBundleFile)))})
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].id < records[j].id })
	latest, sealed := map[string][]string{}, map[string]time.Time{}
	for _, record := range records {
		id := record.id
		prefix, raw, err := bundleScopeIn(s.files, record.file)
		if err != nil {
			return nil, err
		}
		ref := prefix.ref
		if !prefix.found || prefix.ambiguous {
			return nil, fmt.Errorf("pose: bundle %s names no single scope", id)
		}
		if !wanted[ref] {
			continue
		}
		if raw == nil {
			raw, err = s.files.ReadFile(record.file)
			if err != nil {
				return nil, err
			}
		}
		text, found, ambiguous := sniffJSONString(raw, "sealed_at")
		at, valid := reviewInstant(text)
		if !found || ambiguous || !valid {
			return nil, fmt.Errorf("pose: bundle %s has no valid sealed_at", id)
		}
		switch current, seen := sealed[ref]; {
		case !seen || at.After(current):
			latest[ref], sealed[ref] = []string{id}, at
		case at.Equal(current):
			latest[ref] = append(latest[ref], id)
		}
	}
	return latest, nil
}

func Roadmaps(root string, fs Files) specapi.RoadmapCatalogue {
	return specapi.RoadmapCatalogue{Files: FilesOrNative(fs), Dir: InstancePath(root, "roadmaps"), ValidateSlug: ValidateSlug}
}

func closeoutReviewPolicyAdopted(projectRoot string, sourceFS Files) (bool, error) {
	policy, _, err := loadReviewPolicy(projectRoot, sourceFS)
	return policy.CloseoutReviewAdopted(), err
}

type reviewHistoryReader struct {
	loadBundle       func(string) (ReviewBundle, error)
	readAttempts     func(scope string) (ReviewAttemptsRead, error)
	readAttestations func(bundleID string) (ReviewAttestationsRead, error)
	root             string
	files            Files
	keyedEvidence    func() (keyedEvidenceIndex, error)
}

func reviewHistoryReaderFor(s ProjectRead) reviewHistoryReader {
	return reviewHistoryReader{
		loadBundle:       Evidence(s).LoadReviewBundle,
		readAttempts:     ReviewRecordsFor(s.Root, s.FS).ReadReviewAttempts,
		readAttestations: ReviewArchiveFor(s).ReadReviewAttestations,
		root:             s.Root,
		files:            FilesOrNative(s.FS),
		keyedEvidence:    Evidence(s).keyedEvidence,
	}
}
