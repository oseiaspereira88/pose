package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	jsoncheck "github.com/harne8/pose-mcp/internal/core/jsoncheck"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// SealReviewBundle writes a prepared, unblocked bundle atomically. Replaying
// the same payload is idempotent.
func (s Store) SealReviewBundle(ref string, now time.Time) (ReviewBundle, error) {
	return s.SealReviewBundleLead(ref, "", now)
}

// SealReviewBundleLead seals with the implementation identity lead declares,
// or the one detected from the sealing session when lead is empty (spec
// pose-delegation-routing R1–R3). Sealing content that a sealed bundle of the
// scope already holds returns that bundle, which keeps the identity it was
// sealed with: a reviewer resealing to close out never becomes the
// implementation. Only a declared lead that names another identity seals anew.
func (s Store) SealReviewBundleLead(ref, lead string, now time.Time) (ReviewBundle, error) {
	var result ReviewBundle
	err := reviewWritesFor(s).withReviewBundleWriteGuard("review.bundle.seal", ref, func(guarded Store, _ ReviewBundle) error {
		var err error
		result, err = sealReviewBundleLead(guarded, ref, lead, now)
		return err
	})
	return result, err
}

type leadBundlePublisher interface {
	SealingIdentity(lead string) (ReviewBundleImplementation, string, error)
	bundlePublisher
}

func sealReviewBundleLead(s leadBundlePublisher, ref, lead string, now time.Time) (ReviewBundle, error) {
	identity, warning, err := s.SealingIdentity(lead)
	if err != nil {
		return ReviewBundle{}, err
	}
	if identity.Vendor == ImplementationUnknown {
		warning = joinWarnings(warning, "the seal records an unknown implementation vendor: no agent session was detected; seal from the implementing session or declare it with --lead")
	} else if identity.ExecutionDigest == "" {
		warning = joinWarnings(warning, "the seal names no implementation execution (no "+identity.Vendor+" session reference in the environment), so a review that must prove a different actor cannot be attested against it")
	}
	return sealReviewBundle(s, ref, &identity, lead != "", warning, now)
}

type bundlePublisher interface {
	recordActivityAt(kind, spec, at string, payload map[string]string, identity ...string) error
	sealReviewBundleOnce(ref string, identity *ReviewBundleImplementation, declared bool, warning string, now time.Time) (ReviewBundle, error)
}

// sealReviewBundle seals ref recording identity; declared reseals content a
// bundle already holds when that bundle records another identity. A nil
// identity seals the way bundles were sealed before they recorded one, which
// only the tests of the legacy reading need.
// sealReviewBundle seals ref and records the seal as an activity event
// (spec pose-activity-events-journal R2).
func sealReviewBundle(s bundlePublisher, ref string, identity *ReviewBundleImplementation, declared bool, warning string, now time.Time) (ReviewBundle, error) {
	bundle, err := s.sealReviewBundleOnce(ref, identity, declared, warning, now)
	if err == nil {
		emitActivityAt(s.recordActivityAt, settingapi.ActivityBundleSealed, activitySpecOf(bundle.Payload.Scope.Ref), bundle.Payload.Subject.Head, map[string]string{"bundle": bundle.BundleID, "scope": bundle.Payload.Scope.Ref}, bundle.BundleID)
	}
	return bundle, err
}

// GoverningSealedReviewBundle is the sealed bundle that governs the content
// of a prepared one, the bundle a seal would hand back, or nil when none
// does (batch round 31, N801).
func (s ReviewArchive) GoverningSealedReviewBundle(prepared ReviewBundle) (*ReviewBundle, error) {
	sealed, err := s.ListReviewBundles(prepared.Payload.Scope.Ref)
	if err != nil {
		return nil, err
	}
	return governingSealedBundle(sealed, prepared), nil
}

func (s Store) sealReviewBundleOnce(ref string, identity *ReviewBundleImplementation, declared bool, warning string, now time.Time) (ReviewBundle, error) {
	bundle, err := s.PrepareReviewBundle(ref)
	if err != nil {
		return ReviewBundle{}, err
	}
	if len(bundle.Blockers) > 0 {
		return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", strings.Join(bundle.Blockers, "; "))
	}
	sealed, err := ReviewArchiveFor(s).ListReviewBundles(bundle.Payload.Scope.Ref)
	if err != nil {
		return ReviewBundle{}, err
	}
	// Content a sealed bundle already holds keeps the bundle that governs it,
	// unless a declared identity names another: then the new seal replaces
	// that bundle's identity by name, so it governs whatever the seal instants
	// say, and a historical identity declared again is a new seal, never the
	// historical bundle handed back (spec pose-delegation-routing D3).
	if governing := governingSealedBundle(sealed, bundle); governing != nil {
		if !declared || identity == nil || governing.Payload.Implementation != nil && sameImplementation(*governing.Payload.Implementation, *identity) {
			return *governing, nil
		}
		replaced := *identity
		replaced.Replaces = governing.BundleID
		identity = &replaced
	}
	if blockers := sealReadinessBlockers(s.Root, s.fsys(), closeoutMembersFor(s).reviewScopeSpecs, s.GetDeliveryIntegrity, bundle); len(blockers) > 0 {
		return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", strings.Join(blockers, "; "))
	}
	// A bundle already sealed reads as it was; a new seal holds a validation result,
	// whatever the lifecycle of the scope says.
	if !holdsValidationResult(bundle.Payload.Evidence) {
		scope, err := ParseScopeRef(bundle.Payload.Scope.Ref)
		if err != nil {
			return ReviewBundle{}, err
		}
		graph, err := s.GetDeliveryIntegrity("")
		if err != nil {
			return ReviewBundle{}, err
		}
		if reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph) {
			return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", noValidationEvidenceBlocker)
		}
	}
	if identity != nil {
		bundle.Payload.Implementation = identity
		digest, err := reviewBundlePayloadDigest(bundle.Payload)
		if err != nil {
			return ReviewBundle{}, err
		}
		bundle.BundleDigest = digest
		bundle.BundleID = "rvb-" + strings.TrimPrefix(digest, "sha256:")[:16]
	}
	if warning != "" {
		bundle.Warnings = uniqueSorted(append(bundle.Warnings, warning))
	}
	bundle.State = "sealed"
	bundle.SealedAt = now.UTC().Truncate(time.Second).Format(time.RFC3339)
	bundle.Path = filepath.ToSlash(filepath.Join(".pose", "review-bundles", bundle.BundleID+".json"))
	bundleDirRel, bundleFile := filepath.ToSlash(filepath.Join(".pose", "review-bundles")), bundle.BundleID+".json"
	if Evidence(s).WritesKeyedEvidence() {
		// A new bundle starts its keyed directory (spec
		// pose-evidence-ledgers-keyed-by-scope R1).
		keyedRel, err := EvidenceBundleRel(bundle.Payload.Scope.Ref, bundle.BundleID)
		if err != nil {
			return ReviewBundle{}, err
		}
		bundleDirRel, bundleFile = keyedRel, keyedBundleFile
		bundle.Path = path.Join(keyedRel, keyedBundleFile)
	}
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, bundleDirRel, true)
	if err != nil {
		return ReviewBundle{}, err
	}
	path := filepath.Join(dir, bundleFile)
	if existing, readErr := Evidence(s).LoadReviewBundle(bundle.BundleID); readErr == nil {
		if existing.BundleDigest != bundle.BundleDigest {
			return ReviewBundle{}, fmt.Errorf("pose: review bundle identity collision for %s", bundle.BundleID)
		}
		return existing, nil
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return ReviewBundle{}, err
	}
	raw = append(raw, '\n')
	if err := writeImmutableJSONIn(s.fsys(), path, raw); err != nil {
		var durability *PublishDurabilityError
		if errors.As(err, &durability) {
			// The publisher reports this error only after the immutable name is
			// visible. Return the committed identity with the error so operation
			// receipts can distinguish it from a failed publication.
			return bundle, err
		}
		return ReviewBundle{}, err
	}
	return bundle, nil
}

func joinWarnings(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// sealedBundleMatches reports whether sealed holds the content prepared
// holds: equal digests once prepared carries the implementation sealed
// recorded, which a preparation never has (spec pose-delegation-routing D3).
func sealedBundleMatches(sealed, prepared ReviewBundle) bool {
	return matchesReviewInputs(sealed, prepared.Payload, prepared.BundleDigest)
}
func matchesReviewInputs(sealed ReviewBundle, current ReviewBundlePayload, currentDigest string) bool {
	if sealed.Payload.Implementation == nil || current.Implementation != nil {
		return sealed.BundleDigest == currentDigest
	}
	payload := current
	payload.Implementation = sealed.Payload.Implementation
	digest, err := reviewBundlePayloadDigest(payload)
	return err == nil && digest == sealed.BundleDigest
}

// governingSealedBundle is the sealed bundle that governs prepared's content:
// among the bundles holding it, the newest whose identity no other of them
// replaced. Bundles are in seal order.
func governingSealedBundle(bundles []ReviewBundle, prepared ReviewBundle) *ReviewBundle {
	return governingReviewInputs(bundles, prepared.Payload, prepared.BundleDigest)
}
func governingReviewInputs(bundles []ReviewBundle, current ReviewBundlePayload, digest string) *ReviewBundle {
	matching := []ReviewBundle{}
	for i := range bundles {
		if matchesReviewInputs(bundles[i], current, digest) {
			matching = append(matching, bundles[i])
		}
	}
	if len(matching) == 0 {
		return nil
	}
	bundle := reviewBundleLineage(matching)[0]
	return &bundle
}

// replacementHolds says whether successor really replaced predecessor's
// identity: the same content, under another identity. A sealed `replaces` is
// data and names anything, so an edge between different content counts for no
// selection (spec pose-review-approval-follows-children R4).
func replacementHolds(successor, predecessor ReviewBundle) bool {
	payload := predecessor.Payload
	payload.Implementation = successor.Payload.Implementation
	digest, err := reviewBundlePayloadDigest(payload)
	return err == nil && digest == successor.BundleDigest
}

// reviewBundleReplacements maps each bundle's index to the index of the bundle
// it holds a replacement of.
func reviewBundleReplacements(bundles []ReviewBundle) map[int]int {
	position := make(map[string]int, len(bundles))
	for i := range bundles {
		position[bundles[i].BundleID] = i
	}
	replacements := map[int]int{}
	for i := range bundles {
		impl := bundles[i].Payload.Implementation
		if impl == nil || impl.Replaces == "" {
			continue
		}
		if at, ok := position[impl.Replaces]; ok && at != i && replacementHolds(bundles[i], bundles[at]) {
			replacements[i] = at
		}
	}
	return replacements
}

func replacedReviewBundles(bundles []ReviewBundle) map[string]bool {
	replaced := map[string]bool{}
	for _, at := range reviewBundleReplacements(bundles) {
		replaced[bundles[at].BundleID] = true
	}
	return replaced
}

// reviewBundleLineage orders bundles, given oldest first, newest first by
// lineage: every replacement before what it replaces, and each bundle in the
// newest place of the chain it replaced, since it was sealed after them
// whatever its seal time says. Bundles in a replacement cycle follow newest
// first. Every selection reads this one order, so none can disagree with
// another (spec pose-review-approval-follows-children R4, D3).
func reviewBundleLineage(bundles []ReviewBundle) []ReviewBundle {
	replacements := reviewBundleReplacements(bundles)
	successors := make([]int, len(bundles))
	newest := make([]int, len(bundles))
	for i := range bundles {
		newest[i] = i
		seen := map[int]bool{i: true}
		for at, ok := replacements[i]; ok && !seen[at]; at, ok = replacements[at] {
			seen[at] = true
			newest[i] = max(newest[i], at)
		}
	}
	for _, at := range replacements {
		successors[at]++
	}
	placed := make([]bool, len(bundles))
	ordered := make([]ReviewBundle, 0, len(bundles))
	better := func(a, b int) bool {
		return b < 0 || newest[a] > newest[b] || newest[a] == newest[b] && a > b
	}
	for len(ordered) < len(bundles) {
		next, cycle := -1, -1
		for i := range bundles {
			if placed[i] {
				continue
			}
			if successors[i] == 0 && better(i, next) {
				next = i
			}
			if better(i, cycle) {
				cycle = i
			}
		}
		if next < 0 {
			next = cycle
		}
		placed[next] = true
		ordered = append(ordered, bundles[next])
		if at, ok := replacements[next]; ok && !placed[at] {
			successors[at]--
		}
	}
	return ordered
}

func sameImplementation(a, b ReviewBundleImplementation) bool {
	return a.Vendor == b.Vendor && a.Model == b.Model && a.Source == b.Source && a.Principal == b.Principal
}

// SealingIdentity is the identity a seal records: lead when declared, the
// session's otherwise, with the model from routing.lead_models (R2, R3).
func (s Store) SealingIdentity(lead string) (ReviewBundleImplementation, string, error) {
	var leadModels map[string]string
	if policy, _, found, err := (DelegationSettings{Root: s.Root}).LoadDelegationPolicy(); err == nil && found && policy.Routing != nil {
		leadModels = policy.Routing.LeadModels
	}
	return EnvironmentSessionIdentity(lead, leadModels)
}

func writeImmutableJSON(path string, raw []byte) error {
	return writeImmutableJSONIn(NativeFiles(), path, raw)
}

func writeImmutableJSONIn(files Files, path string, raw []byte) error {
	if len(raw) > maxReviewBundleBytes {
		return fmt.Errorf("pose: review artifact exceeds %d bytes", maxReviewBundleBytes)
	}
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if _, err := publishProof(files, "review-seal", path, raw, PublishExpectation{Mode: ExpectAbsent}); err != nil {
		if errors.Is(err, ErrPublishConflict) {
			return fmt.Errorf("pose: immutable review artifact already exists: %s", filepath.Base(path))
		}
		return err
	}
	return nil
}

func strictJSONFileIn(files Files, path string, target any) error {
	file, err := files.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := readEvidencePayload(file, maxReviewBundleBytes, fmt.Errorf("review artifact exceeds %d bytes", maxReviewBundleBytes))
	if err != nil {
		return err
	}

	if err := rejectDuplicateJSONKeysAndControls(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON content")
		}
		return fmt.Errorf("trailing JSON content: %w", err)
	}
	return nil
}

// strictJSONFile reads the filesystem directly; strictJSONFileIn reads the operation's files.
func strictJSONFile(path string, target any) error {
	return strictJSONFileIn(NativeFiles(), path, target)
}

func rejectDuplicateJSONKeysAndControls(raw []byte) error {
	return rejectDuplicateJSONKeys(raw, true, false)
}

// rejectDuplicateJSONKeys refuses a JSON document with a duplicate object
// field or trailing content; with controls it also refuses control
// characters in strings and keys. With fold, two keys that differ only in
// case are duplicates too, because encoding/json matches a field
// case-insensitively and the later one would silently replace the first.
func rejectDuplicateJSONKeys(raw []byte, controls, fold bool) error {
	return jsoncheck.RejectDuplicateKeys(raw, controls, fold)
}

func (s EvidenceLedger) LoadReviewBundle(id string) (ReviewBundle, error) {
	if !strings.HasPrefix(id, "rvb-") || len(id) != 20 {
		return ReviewBundle{}, fmt.Errorf("pose: invalid review bundle id %q", id)
	}
	// A keyed bundle is read in its directory, and must belong to the scope
	// the directory names (spec pose-evidence-ledgers-keyed-by-scope R1, R3).
	if keyed, ok, err := s.keyedBundleRel(id); err != nil {
		return ReviewBundle{}, err
	} else if ok {
		return s.loadKeyedReviewBundle(keyed)
	}
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, filepath.ToSlash(filepath.Join(".pose", "review-bundles")), false)
	if err != nil {
		return ReviewBundle{}, err
	}
	return s.loadReviewBundleFile(id, filepath.Join(dir, id+".json"), filepath.ToSlash(filepath.Join(".pose", "review-bundles", id+".json")))
}

// loadKeyedReviewBundle reads the bundle of a keyed directory.
func (s EvidenceLedger) loadKeyedReviewBundle(keyed keyedBundle) (ReviewBundle, error) {
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, keyed.Rel, false)
	if err != nil {
		return ReviewBundle{}, err
	}
	bundle, err := s.loadReviewBundleFile(keyed.ID, filepath.Join(dir, keyedBundleFile), path.Join(keyed.Rel, keyedBundleFile))
	if err != nil {
		return ReviewBundle{}, err
	}
	if bundle.Payload.Scope.Ref != keyed.Scope {
		return ReviewBundle{}, &misplacedEvidenceError{Record: keyed.ID, KeptUnder: keyed.Scope, BelongsTo: bundle.Payload.Scope.Ref}
	}
	return bundle, nil
}

// misplacedEvidenceError: a keyed record is in the directory of another
// scope or bundle than its own (spec pose-evidence-ledgers-keyed-by-scope R3).
type misplacedEvidenceError struct{ Record, KeptUnder, BelongsTo string }

func (e *misplacedEvidenceError) Error() string {
	return fmt.Sprintf("pose: review record %s is kept under %s but belongs to %s", e.Record, e.KeptUnder, e.BelongsTo)
}

// loadReviewBundleFile reads and verifies the bundle id at file, recorded as rel.
func (s EvidenceLedger) loadReviewBundleFile(id, file, rel string) (ReviewBundle, error) {
	path := file
	var bundle ReviewBundle
	if err := strictJSONFileIn(s.files, path, &bundle); err != nil {
		return ReviewBundle{}, fmt.Errorf("pose: reading review bundle %s: %w", id, err)
	}
	if bundle.SchemaVersion != ReviewBundleSchemaVersion || bundle.BundleID != id || bundle.State != "sealed" {
		return ReviewBundle{}, fmt.Errorf("pose: malformed review bundle %s", id)
	}
	digest, err := reviewBundlePayloadDigest(bundle.Payload)
	if err != nil || digest != bundle.BundleDigest || id != "rvb-"+strings.TrimPrefix(digest, "sha256:")[:16] {
		return ReviewBundle{}, fmt.Errorf("pose: review bundle %s digest mismatch", id)
	}
	if impl := bundle.Payload.Implementation; impl != nil {
		if err := validateBundleImplementation(*impl); err != nil {
			return ReviewBundle{}, fmt.Errorf("pose: review bundle %s: %w", id, err)
		}
	}
	// The order of bundles is by the instant they were sealed: a bundle without a valid one
	// has no known place in the history, and is not read as the oldest.
	if _, ok := reviewInstant(bundle.SealedAt); !ok {
		return ReviewBundle{}, fmt.Errorf("pose: review bundle %s has no valid sealed_at", id)
	}
	bundle.Path = rel
	return bundle, nil
}

func (s ReviewArchive) ListReviewBundles(scope string) ([]ReviewBundle, error) {
	read, err := s.ReadReviewBundles(scope)
	return read.Bundles, err
}

// ReviewBundlesRead is the sealed bundles a read found and the records it could not
// read (spec pose-source-coverage-integrity). A bundle that is lost is not absent.
type ReviewBundlesRead struct {
	Bundles  []ReviewBundle
	Coverage SourceCoverage
}

// attributeLoss names, from the readable prefix of a record that could not be read
// whole, the scope or bundle it belongs to: the string at one structural path, once.
// A prefix that never reaches it, reaches it twice or crosses an array attributes
// nothing, and the loss then concerns any scope.
func attributeLoss(loss SourceLoss, raw []byte, path ...string) SourceLoss {
	if value, found, ambiguous := sniffJSONString(raw, path...); found && !ambiguous && value != "" {
		loss.Scope, loss.AttributedBy = value, "header"
	}
	return loss
}

// ReadReviewBundles lists sealed bundles and reports the records it could not read. A
// record that does not parse is attributed to the scope its readable prefix names; one
// that names none is unattributed, and may be a bundle of any scope.
func (s ReviewArchive) ReadReviewBundles(scope string) (ReviewBundlesRead, error) {
	var err error
	s, err = s.prepare()
	if err != nil {
		return ReviewBundlesRead{}, err
	}
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	bundles := []ReviewBundle{}
	if err := s.readLegacyReviewBundles(scope, &bundles, &coverage); err != nil {
		return ReviewBundlesRead{}, err
	}
	if err := s.readKeyedReviewBundles(scope, &bundles, &coverage); err != nil {
		return ReviewBundlesRead{}, err
	}
	sortReviewBundles(s.ReadReviewAttestations, bundles)
	coverage.Normalize()
	return ReviewBundlesRead{Bundles: bundles, Coverage: coverage}, nil
}

// readKeyedReviewBundles adds the keyed bundles of scope, or every keyed
// bundle when scope is empty. A scope read lists only the scope's directory;
// a bundle kept under a scope it does not belong to is a loss, never the
// other scope's (spec pose-evidence-ledgers-keyed-by-scope R2, R3).
func (s ReviewArchive) readKeyedReviewBundles(scope string, bundles *[]ReviewBundle, coverage *SourceCoverage) error {
	var keyed []keyedBundle
	if scope == "" {
		index, err := s.evidence.keyedEvidence()
		if err != nil {
			return err
		}
		for _, loss := range index.Losses {
			coverage.Add(loss)
		}
		for _, b := range index.Bundles {
			keyed = append(keyed, b)
		}
		sort.Slice(keyed, func(i, j int) bool { return keyed[i].Rel < keyed[j].Rel })
	} else {
		if _, err := ParseScopeRef(scope); err != nil {
			// A scope no keyed directory can name has no keyed bundles.
			return nil
		}
		list, losses, err := s.evidence.keyedBundlesOf(scope)
		if err != nil {
			if s.headers.view != nil {
				s.headers.view.observeDirectoryError(s.headers, err)
			}
			return err
		}
		for _, loss := range losses {
			coverage.Add(loss)
		}
		keyed = list
	}
	for _, b := range keyed {
		bundle, err := s.evidence.loadKeyedReviewBundle(b)
		if err != nil {
			loss := SourceLoss{Producer: "review-bundles", Artifact: path.Join(b.Rel, keyedBundleFile), Kind: LossInvalid, Detail: err.Error()}
			var misplaced *misplacedEvidenceError
			if scope != "" && !errors.As(err, &misplaced) {
				// The scope's own directory holds what cannot be read: its
				// history is not known (as for a legacy bundle naming it).
				return err
			}
			coverage.Add(loss)
			continue
		}
		*bundles = append(*bundles, bundle)
	}
	return nil
}

// readLegacyReviewBundles adds the bundles of the ledger directory of
// before, as every reader did before the keyed layout.
func (s ReviewArchive) readLegacyReviewBundles(scope string, bundles *[]ReviewBundle, coverage *SourceCoverage) error {
	dir, err := ensureReviewArtifactDirIn(s.evidence.files, s.evidence.root, filepath.ToSlash(filepath.Join(".pose", "review-bundles")), false)
	if err != nil && scope != "" && s.headers.view != nil {
		s.headers.view.observeDirectoryError(s.headers, err)
	}
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := s.evidence.files.ReadDir(dir)
	if err != nil && scope != "" && s.headers.view != nil {
		s.headers.view.observeDirectoryError(s.headers, err)
	}
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var headers map[string]reviewHeaderObservation
	if scope != "" {
		headers, err = s.headers.reviewBundleHeaders(dir, entries)
		if err != nil {
			return err
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		rel := filepath.ToSlash(filepath.Join(".pose", "review-bundles", entry.Name()))
		if scope != "" {
			var observation reviewHeaderObservation
			if headers != nil {
				observation = headers[entry.Name()]
			} else {
				observation = readReviewBundleHeader(s.evidence.files, dir, entry.Name())
			}
			if observation.loss != nil {
				coverage.Add(*observation.loss)
				continue
			}
			if observation.owner != scope {
				continue
			}
		}
		bundle, loadErr := s.evidence.LoadReviewBundle(id)
		if loadErr != nil {
			if scope != "" {
				return loadErr
			}
			loss := SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossParseError, Detail: loadErr.Error()}
			if raw, readErr := s.evidence.files.ReadFile(filepath.Join(dir, entry.Name())); readErr == nil {
				if futureSchema(raw) {
					// Well-formed JSON of a format this engine does not read.
					loss.Kind, loss.Detail = LossUnsupported, "the record has a schema_version this engine does not read"
				}
				loss = attributeLoss(loss, raw, "payload", "scope", "ref")
			} else {
				loss.Kind, loss.Detail = LossReadError, readErr.Error()
			}
			coverage.Add(loss)
			continue
		}
		if scope == "" || bundle.Payload.Scope.Ref == scope {
			*bundles = append(*bundles, bundle)
		}
	}
	return nil
}

// sortReviewBundles puts bundles in the seal order every selection starts from.
func sortReviewBundles(readAttestations attestationReader, bundles []ReviewBundle) {
	sort.Slice(bundles, func(i, j int) bool {
		return reviewInstantLess(bundles[i].SealedAt, bundles[i].BundleID, bundles[j].SealedAt, bundles[j].BundleID)
	})
	orderTiedBundlesNegativeLast(readAttestations, bundles)
}

type attestationReader func(bundleID string) (ReviewAttestationsRead, error)

// orderTiedBundlesNegativeLast settles bundles sealed in the same instant. Seal times have a
// resolution of a second and the identifier is a hash, so which of them is newer cannot be told:
// the one whose latest attestation rejects the work or requests changes is placed last, where a
// reader takes the current word, so an approval of a sibling cannot be kept over it.
func orderTiedBundlesNegativeLast(readAttestations attestationReader, bundles []ReviewBundle) {
	for start := 0; start < len(bundles); {
		end := start + 1
		first, firstOK := reviewInstant(bundles[start].SealedAt)
		for end < len(bundles) {
			next, ok := reviewInstant(bundles[end].SealedAt)
			if !firstOK || !ok || !first.Equal(next) {
				break
			}
			end++
		}
		if end-start > 1 {
			negative := map[string]bool{}
			for _, bundle := range bundles[start:end] {
				read, err := readAttestations(bundle.BundleID)
				if err != nil || len(read.Coverage.LossesFor(bundle.BundleID)) > 0 {
					// A history that cannot be read may hold a rejection: it is placed where a
					// rejection would be, so that nothing is retained over it.
					negative[bundle.BundleID] = true
					continue
				}
				if len(read.Attestations) > 0 {
					decision := read.Attestations[len(read.Attestations)-1].Decision
					negative[bundle.BundleID] = decision == "rejected" || decision == "changes-requested"
				}
			}
			group := bundles[start:end]
			sort.SliceStable(group, func(i, j int) bool { return !negative[group[i].BundleID] && negative[group[j].BundleID] })
		}
		start = end
	}
}

func (s Store) CurrentReviewBundle(scope string) (*ReviewBundle, error) {
	prepared, err := s.PrepareReviewBundle(scope)
	if err != nil {
		return nil, err
	}
	bundles, err := ReviewArchiveFor(s).ListReviewBundles(scope)
	if err != nil {
		return nil, err
	}
	return matchSealedReviewBundle(s.FederatedResolver, s.currentReviewInputs, scope, prepared, bundles)
}

// matchSealedReviewBundle returns the newest sealed bundle whose digest equals
// the prepared one. A milestone bundle sealed with its roadmap as federated
// coordinator is matched against the legacy preparation instead, so it stays
// fresh exactly while that sealed roadmap-wide snapshot is unchanged. That
// snapshot contains every edge of the milestone's own manifest, so revocation
// or a source change still stales it.
func matchSealedReviewBundle(federated *ArtifactResolver, readInputs reviewInputsReader, scope string, prepared ReviewBundle, bundles []ReviewBundle) (*ReviewBundle, error) {
	return matchReviewInputs(federated, readInputs, scope, prepared.Payload, prepared.BundleDigest, bundles)
}
func matchReviewInputs(federated *ArtifactResolver, readInputs reviewInputsReader, scope string, payload ReviewBundlePayload, digest string, bundles []ReviewBundle) (*ReviewBundle, error) {
	if governing := governingReviewInputs(bundles, payload, digest); governing != nil {
		return governing, nil
	}
	if payload.Scope.Kind != "milestone" || federated == nil {
		return nil, nil
	}
	coordinated := []ReviewBundle{}
	for i := range bundles {
		if manifest := bundles[i].Payload.FederatedManifest; manifest != nil && manifest.Coordinator.Kind == "roadmap" {
			coordinated = append(coordinated, bundles[i])
		}
	}
	if len(coordinated) == 0 {
		return nil, nil
	}
	legacy, err := readInputs(scope, true)
	if err != nil {
		return nil, err
	}
	return governingReviewInputs(coordinated, legacy.Payload, legacy.digest), nil
}
