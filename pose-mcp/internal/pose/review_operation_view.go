package pose

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
)

type reviewHeaderObservation struct {
	owner      string
	loss       *SourceLoss
	digest     [32]byte
	readError  string
	inputBytes int
}

// readReviewBundleHeader is the same classification for cached and live reads.
// A known different owner is skippable only after whole-JSON and ambiguity checks.
func readReviewBundleHeader(files Files, dir, name string) reviewHeaderObservation {
	// A bundle's header is read, hashed and classified once per operation:
	// a closeout lists every bundle for every scope it verifies (spec
	// pose-review-ledger-is-read-once-per-operation).
	observation, _, err := memoizedLedgerRead(files, "bundle-header\x00"+filepath.Clean(dir)+"\x00"+name, func() (reviewHeaderObservation, error) {
		return observeReviewBundleHeader(files, dir, name), nil
	})
	if err != nil {
		// A refused read is a read error of the record, as before (review N2).
		rel := filepath.ToSlash(filepath.Join(".pose", "review-bundles", name))
		loss := SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossReadError, Detail: err.Error()}
		return reviewHeaderObservation{loss: &loss, readError: err.Error()}
	}
	if observation.loss != nil {
		loss := *observation.loss
		observation.loss = &loss
	}
	return observation
}

// observeReviewBundleHeader reads one bundle's bytes and classifies the scope
// they declare.
func observeReviewBundleHeader(files Files, dir, name string) reviewHeaderObservation {
	rel := filepath.ToSlash(filepath.Join(".pose", "review-bundles", name))
	raw, err := files.ReadFile(filepath.Join(dir, name))
	if err != nil {
		loss := SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossReadError, Detail: err.Error()}
		return reviewHeaderObservation{loss: &loss, readError: err.Error()}
	}
	result := reviewHeaderObservation{digest: sha256.Sum256(raw), inputBytes: len(raw)}
	// What a bundle's bytes say about their scope is a function of the
	// bytes: it is parsed once per content digest, so a governance check
	// that reads every bundle for every scope parses each content once
	// (spec pose-federated-proof-reads-each-input-once).
	parsed := reviewBundleHeaderParses.get(string(result.digest[:]), func() (reviewBundleHeaderParse, bool) {
		return parseReviewBundleHeader(raw, rel), true
	})
	result.owner = parsed.owner
	if parsed.loss != nil {
		loss := *parsed.loss
		loss.Artifact = rel
		result.loss = &loss
	}
	return result
}

// parseReviewBundleHeader reads the scope a bundle's bytes declare, or why
// they declare none.
func parseReviewBundleHeader(raw []byte, rel string) reviewBundleHeaderParse {
	var header struct {
		Payload struct {
			Scope struct {
				Ref string `json:"ref"`
			} `json:"scope"`
		} `json:"payload"`
	}
	var loss SourceLoss
	switch {
	case json.Unmarshal(raw, &header) != nil:
		loss = attributeLoss(SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossParseError, Detail: "the record is not valid JSON"}, raw, "payload", "scope", "ref")
	case func() bool { _, _, ambiguous := readBundleScopePrefix(raw); return ambiguous }():
		loss = SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossInvalid, Detail: "the record names its scope more than once"}
	case header.Payload.Scope.Ref == "":
		loss = SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossParseError, Detail: "the record names no scope"}
	default:
		return reviewBundleHeaderParse{owner: header.Payload.Scope.Ref}
	}
	return reviewBundleHeaderParse{loss: &loss}
}

// reviewBundleHeaderParses keeps, per content digest, the scope a bundle
// names or why it names none; bounded for a long-running process.
var reviewBundleHeaderParses = newKeptCache[reviewBundleHeaderParse](50000)

type reviewBundleHeaderParse struct {
	owner string
	loss  *SourceLoss
}

type checkoutPair struct{ root, base, tip string }

// checkoutObservation belongs to one Attention producer. Only successful
// Git reads are shared. Every scope must classify the paths independently.
type checkoutObservation struct {
	diffs    map[checkoutPair]string
	retained int
	mu       sync.Mutex
	head     string
}

func (o *checkoutObservation) commit(root string) string {
	if o == nil {
		return readCheckoutCommit(root)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.head == "" {
		o.head = readCheckoutCommit(root)
	}
	return o.head
}

// The diff is independent of scope only for immutable object names.
// Keep no failures, symbolic references or backing arrays of oversized reads.
func (o *checkoutObservation) diff(key checkoutPair, read func() (string, bool)) (string, bool) {
	if o == nil || !isGitRevision(key.base) || !isGitRevision(key.tip) {
		return read()
	}
	o.mu.Lock()
	if raw, ok := o.diffs[key]; ok {
		o.mu.Unlock()
		return raw, true
	}
	o.mu.Unlock()
	raw, ok := read()
	if !ok {
		return "", false
	}
	const maxBytes = 8 << 20
	const maxPairs = 64
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, found := o.diffs[key]; !found && len(o.diffs) < maxPairs && len(raw) <= maxBytes-o.retained {
		if o.diffs == nil {
			o.diffs = make(map[checkoutPair]string)
		}
		o.diffs[key] = raw
		o.retained += len(raw)
	}
	return raw, true
}

type reviewOperationView struct {
	checkout         *checkoutObservation
	treeOnce         sync.Once
	tree             *workingTreeSnapshot
	coordinator      *reviewOperationView
	coordinatorStore Store
	scopeBase        Store
	scopeRoots       map[string]string
	scopeConflicts   map[string]bool
	scopeInit        sync.Once
	scopeInitErr     error

	specOnce        sync.Once
	specUsed        bool
	specErr         error
	specFallback    bool
	specDigest      [32]byte
	specEntries     []Spec
	specBySlug      map[string]int
	specBodyMu      sync.Mutex
	specBodySeen    []bool
	specBodyDigests [][32]byte
	specConflict    bool
	root            string
	files           Files
	project         string
	resolver        *ArtifactResolver
	once            sync.Once
	closed          atomic.Bool
	contextConflict atomic.Bool
	used            bool // published by once; consumers call once before inspecting it
	directoryError  string
	inventory       [32]byte
	headers         map[string]reviewHeaderObservation
	fallback        bool
	maxRecords      int
	maxInputBytes   int
	maxRetainedText int
}

// WithReviewOperationView shares immutable headers and spec metadata for this
// callback. Strict loading, ordering, trust and each worker's traversal remain
// live. Finalization rereads observed bytes before the read can be green.
// This is not an atomic filesystem snapshot or a write authorization cache.
func WithReviewOperationView(s Store, run func(Store)) error {
	// One inventory budget for the whole operation (spec
	// pose-inventory-reads-share-one-allowance R1).
	s = WithReviewInventory(s)
	baseFiles := FilesOrNative(s.FS)
	keyable := reflect.ValueOf(baseFiles).Comparable()
	base, readView := beginGovernanceReadView(s)
	shared := readView.bindProducer(base, "review-operation")
	// The operation's one inventory allowance: the one the store brought,
	// registered as the operation's, so every coordinator inside shares it
	// (batch round 23, Allowance4Aggregate).
	shared.capture.adoptInventory(FilesOrNative(shared.FS))
	if keyable && shared.Federation.Resolver != nil && shared.Federation.Resolver.Roots != nil {
		// The old snapshots were dropped with the previous read view. Allocate
		// new ones over this operation before binding its resolver identity.
		resolver := shared.Federation.Resolver.WithSpecSnapshots()
		shared.Federation.Resolver = &resolver
	}
	view := &reviewOperationView{root: filepath.Clean(shared.Root), files: FilesOrNative(shared.FS),
		project: shared.Federation.ProjectID, resolver: shared.Federation.Resolver,
		maxRecords: catalogueRecords, maxInputBytes: catalogueInput, maxRetainedText: catalogueMetadata}
	var operationErr error
	if !keyable {
		// Unknown identity cannot safely key the bounded optimization. The
		// operation still reads through the governance view and receives its
		// final closure audit; it simply falls back to live catalogue traversal.
		shared.capture.view = nil
		shared.snapshots.specs = nil
		shared.review.reuse = nil
		run(shared)
	} else {
		operationErr = withReviewOperationView(shared, view, run)
	}
	return finishReviewOperation(readView, view, operationErr)
}

// Both the coordinator and individual scopes must complete the read audit
// even when the callback or the catalogue check failed.
func finishReviewOperation(readView *governanceReadView, view *reviewOperationView, failures ...error) error {
	auditErr := reviewOperationGovernanceAuditError(readView.audit(), readView, view)
	return errors.Join(append(failures, auditErr)...)
}

func reviewOperationGovernanceAuditError(audit governanceReadViewAudit, readView *governanceReadView, operationView *reviewOperationView) error {
	var result error
	changed := audit.ChangedProducers["review-operation"] || audit.ChangedProducers["projection"]
	if changed {
		paths := append([]string(nil), audit.ChangedPaths...)
		if len(paths) == 0 {
			paths = []string{"input closure"}
		}
		result = fmt.Errorf("pose: review inputs changed during operation: %s: %w", strings.Join(uniqueSorted(paths), ", "), ErrGovernanceReadViewChanged)
	}
	// The operation view certifies the bytes and metadata its review producers
	// consumed. Projection-only context such as an unavailable HEAD does not
	// become a write authorization or a current-generation claim here; any
	// unprovable read attributed to this operation still fails closed.
	if reasons := audit.UnknownProducers["review-operation"]; len(reasons) > 0 && !reviewOperationReadLossIsCovered(audit, readView, operationView) {
		result = errors.Join(result, fmt.Errorf("pose: review input closure is unknown: %s: %w", strings.Join(uniqueSorted(reasons), "; "), ErrGovernanceReadViewUnknown))
	}
	return result
}

// reviewOperationReadLossIsCovered keeps a stable, unreadable bundle in the
// operation result as source-coverage loss. ReadReviewBundles reports that
// loss to its caller, and validate() proves the same file remains unreadable;
// this wrapper should not turn a localized record loss into a second API error.
// Other unknown inputs still make the operation result unavailable.
func reviewOperationReadLossIsCovered(audit governanceReadViewAudit, readView *governanceReadView, operationView *reviewOperationView) bool {
	if readView == nil || operationView == nil || !operationView.used || operationView.fallback {
		return false
	}
	for _, reason := range audit.UnknownProducers["review-operation"] {
		if reason != "input bytes could not be read" {
			return false
		}
	}
	readView.mu.Lock()
	defer readView.mu.Unlock()
	covered := map[string]string{}
	for name, observation := range operationView.headers {
		if observation.readError == "" {
			continue
		}
		if observation.loss == nil || observation.loss.Kind != LossReadError {
			return false
		}
		covered[filepath.Base(name)] = observation.readError
	}
	if len(covered) == 0 {
		return false
	}
	matched := 0
	for path, observation := range readView.files {
		if !observation.producers["review-operation"] || observation.err == nil || os.IsNotExist(observation.err) {
			continue
		}
		rel, err := filepath.Rel(operationView.root, path)
		if err != nil || !strings.HasPrefix(filepath.ToSlash(rel), InstanceRel(readView.root, "review-bundles/")) {
			return false
		}
		name := filepath.Base(path)
		if covered[name] == "" || covered[name] != observation.errText {
			return false
		}
		delete(covered, name)
		matched++
	}
	return matched > 0 && len(covered) == 0
}

func withReviewOperationView(s Store, view *reviewOperationView, run func(Store)) error {
	s.capture.view = view
	s.snapshots.specs = nil // an earlier advisory listing is not this operation's capture
	s.review.reuse = nil    // copied worker stores each start their own traversal
	defer view.closed.Store(true)
	run(s)
	// Join lazy initialization, if any; finalization must follow joined workers.
	view.once.Do(func() {})
	view.specOnce.Do(func() {})
	return errors.Join(view.validateSpecs(), view.validate())
}

// prepareReviewOperationRead preserves Store's live-read behavior after an
// operation view retires, while refusing to borrow an active view under a
// different root, project, resolver, or Files binding.
func prepareReviewOperationRead(s Store) (Store, error) {
	if s.capture.view != nil && s.capture.view.closed.Load() {
		s = withoutGovernanceReadView(s)
		// The retired operation's allowance is not carried into the next
		// read (batch round 23, Allowance4Lifecycle).
		s.capture.inventory = nil
	}
	readView, viewFiles := governanceReadViewFromFiles(FilesOrNative(s.FS))
	if readView != nil {
		readView.mu.Lock()
		finalized := readView.closed
		readView.mu.Unlock()
		if finalized {
			s = withoutGovernanceReadView(s)
			s.capture.inventory = nil
			readView, viewFiles = governanceReadViewFromFiles(FilesOrNative(s.FS))
		}
	}
	if s.capture.view != nil && !s.capture.view.closed.Load() && !s.capture.view.boundTo(s) {
		return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
	}
	if readView != nil && viewFiles != nil {
		if s.Federation.ProjectID != "" && viewFiles.project != "" && s.Federation.ProjectID != viewFiles.project {
			return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
		}
		if readView.operation == nil {
			if filepath.Clean(s.Root) != filepath.Clean(readView.root) {
				return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
			}
			// A same-root advisory view may be attached directly to a local Store
			// without an operation coordinator. Keep that local read path usable,
			// but do not infer a federated identity or borrow a resolver binding.
			if s.Federation.ProjectID != viewFiles.project || s.Federation.Resolver != nil || viewFiles.project != "" {
				return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
			}
		} else {
			// StoreFor(project) deliberately returns an unscoped Store whose Files
			// wrapper still carries the primary read view. Route by the captured
			// project/root vector first, then verify the selected root itself;
			// comparing against readView.root here would reject every valid child.
			routeProject := viewFiles.project
			if routeProject == "" {
				routeProject = s.Federation.ProjectID
			}
			if routeProject == "" {
				routeProject = readView.operation.mainProject
			}
			if !sameLexicalRoot(readView.operation.initialRoots[routeProject], s.Root) {
				return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
			}
			target := readView.operation.route(s.Root, viewFiles.producer, routeProject)
			if target == nil || !sameLexicalRoot(target.root, s.Root) {
				return Store{}, refuseReviewOperationContext(s.capture.view, readView, viewFiles)
			}
		}
	}
	return s, nil
}

func refuseReviewOperationContext(operationView *reviewOperationView, readView *governanceReadView, viewFiles *governanceReadViewFiles) error {
	if operationView != nil && !operationView.closed.Load() {
		operationView.contextConflict.Store(true)
	}
	if readView != nil {
		producer := "review-operation"
		if viewFiles != nil && viewFiles.producer != "" {
			producer = viewFiles.producer
		}
		readView.markUnknown(producer, "review Store context no longer matches the authorized operation binding")
	}
	return fmt.Errorf("pose: review Store context changed: %w", errGovernanceReadViewOutsideRoot)
}

func (v *reviewOperationView) captureSpecs(s reviewReader) {
	v.specOnce.Do(func() {
		v.specUsed = true
		c := captureSpecCatalogue(s.root, s.files, s.readLocation, v.maxRecords, v.maxRetainedText, int64(v.maxInputBytes))
		v.specErr, v.specFallback, v.specDigest = c.err, c.fallback && c.err == nil, c.digest
		v.specBySlug = c.bySlug
		if c.err != nil || c.fallback {
			return
		}
		entries := c.entries
		v.specEntries = entries
		v.specBodySeen = make([]bool, len(entries))
		v.specBodyDigests = make([][32]byte, len(entries))
	})
}

func (s reviewReader) reviewViewSpec(slug string, source *string) (*Spec, bool, error) {
	v := s.view
	if v == nil || !s.bound() {
		return nil, false, nil
	}
	v.captureSpecs(s)
	if v.specFallback {
		sp, err := s.lookupFallback(slug, source, v.specDigest)
		return sp, true, err
	}
	index, exists := v.specBySlug[slug]
	if index < 0 {
		return nil, true, SpecIdentityConflictError{Slug: slug}
	}
	if v.specErr != nil {
		return nil, true, v.specErr
	}
	if !exists {
		return nil, true, fmt.Errorf("pose: spec %q not found", slug)
	}
	full, err := listedReader(s.files, s.root, s.observeReviewSpecBody).Read(cloneSpec(v.specEntries[index]), source)
	return full, true, err
}

func (s reviewReader) reviewViewSpecs(status, components string) ([]Spec, bool, error) {
	v := s.view
	if v == nil || !s.bound() {
		return nil, false, nil
	}
	v.captureSpecs(s)
	if v.specFallback {
		list, err := s.list(status, components, &v.specDigest)
		return list, true, err
	}
	if v.specErr != nil {
		return nil, true, v.specErr
	}
	wantedStatus, wantedComponents := splitStatusFilter(status), splitCommaFilter(components)
	result := []Spec{}
	for _, sp := range v.specEntries {
		if len(wantedStatus) > 0 && !statusMatchesAny(sp.Status, wantedStatus) {
			continue
		}
		if len(wantedComponents) > 0 && !componentsMatchAny(sp.Components, wantedComponents) {
			continue
		}
		result = append(result, cloneSpec(sp))
	}
	return result, true, nil
}

func (s reviewReader) observeReviewSpecBody(listed Spec, full *Spec) error {
	v := s.view
	if v == nil || !s.bound() {
		return nil
	}
	v.captureSpecs(s)
	if v.specFallback {
		return nil
	}
	if v.specErr != nil {
		return v.specErr
	}
	index, exists := v.specBySlug[listed.Slug]
	metadata := *full
	metadata.Body = ""
	digest := sha256.Sum256([]byte(full.Body))
	v.specBodyMu.Lock()
	defer v.specBodyMu.Unlock()
	if !exists || index < 0 || !reflect.DeepEqual(metadata, v.specEntries[index]) || (v.specBodySeen[index] && v.specBodyDigests[index] != digest) {
		v.specConflict = true
		return fmt.Errorf("pose: review inputs changed during operation: spec %s", listed.Slug)
	}
	v.specBodySeen[index] = true
	v.specBodyDigests[index] = digest
	return nil
}

func (v *reviewOperationView) validateSpecs() error {
	if v.coordinator != nil {
		if v.specConflict {
			return fmt.Errorf("pose: review inputs changed during operation: consumed spec body: %w", ErrGovernanceReadViewChanged)
		}
		return nil
	}
	if !v.specUsed {
		return nil
	}
	store := Store{Root: v.root, FS: v.files}
	// Audit the bodies actually consumed first, then replay the complete
	// inventory once. A path-and-content digest also covers overflow scans
	// without retaining a second copy of every spec or trusting a prefix.
	v.specBodyMu.Lock()
	conflict := v.specConflict
	seen := append([]bool(nil), v.specBodySeen...)
	digests := append([][32]byte(nil), v.specBodyDigests...)
	v.specBodyMu.Unlock()
	if conflict {
		return fmt.Errorf("pose: review inputs changed during operation: consumed spec body")
	}
	for i, listed := range v.specEntries {
		if !seen[i] {
			continue
		}
		full, err := listedReader(FilesOrNative(store.FS), store.Root, reviewReaderFor(store).observeReviewSpecBody).Read(listed, nil)
		if err != nil {
			return fmt.Errorf("pose: review inputs changed during operation: %w", err)
		}
		digest := sha256.Sum256([]byte(full.Body))
		full.Body = ""
		if digest != digests[i] || !reflect.DeepEqual(*full, listed) {
			return fmt.Errorf("pose: review inputs changed during operation: spec %s", listed.Slug)
		}
	}
	digest, err := scanSpecLocations(store.Root, FilesOrNative(store.FS), SpecDiscoveryFor(store).readSpecLocation, treeSpecLocations{}, int64(v.maxInputBytes), func(Spec) {})
	if v.specErr != nil {
		if err != nil && err.Error() == v.specErr.Error() && digest == v.specDigest {
			return nil
		}
		return fmt.Errorf("pose: review inputs changed during operation: spec catalogue availability")
	}
	if err != nil || digest != v.specDigest {
		return fmt.Errorf("pose: review inputs changed during operation: spec catalogue after body audit: %w", ErrGovernanceReadViewChanged)
	}
	return nil
}

func (v *reviewOperationView) boundTo(s Store) bool {
	return v.matches(s.Root, FilesOrNative(s.FS), s.Federation.ProjectID, s.Federation.Resolver)
}

func (s reviewReader) bound() bool {
	return s.view.matches(s.root, s.files, s.project, s.resolver)
}

func (v *reviewOperationView) matches(root string, files Files, project string, resolver *ArtifactResolver) bool {
	return !v.closed.Load() && filepath.Clean(root) == v.root && project == v.project && resolver == v.resolver &&
		reflect.TypeOf(files) == reflect.TypeOf(v.files) && reflect.ValueOf(files).Comparable() && reflect.ValueOf(v.files).Comparable() && files == v.files
}

func reviewHeaderInventory(entries []os.DirEntry) [32]byte {
	h := sha256.New()
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			fmt.Fprintf(h, "%s\x00%d\x00", entry.Name(), entry.Type())
		}
	}
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func (v *reviewOperationView) observeDirectoryError(s reviewReader, err error) {
	if v.matches(s.root, s.files, s.project, s.resolver) {
		v.once.Do(func() { v.used = true; v.directoryError = err.Error() })
	}
}

func (s reviewReader) reviewBundleHeaders(dir string, entries []os.DirEntry) (map[string]reviewHeaderObservation, error) {
	v := s.view
	if v == nil || !s.bound() {
		return nil, nil
	}
	v.once.Do(func() {
		v.used = true
		v.inventory = reviewHeaderInventory(entries)
		headers := map[string]reviewHeaderObservation{}
		inputBytes, textBytes := 0, 0
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			if len(headers) >= v.maxRecords {
				v.fallback = true
				return
			}
			observation := readReviewBundleHeader(v.files, dir, entry.Name())
			inputBytes += observation.inputBytes
			textBytes += len(entry.Name()) + len(observation.owner) + len(observation.readError)
			if observation.loss != nil {
				raw, _ := json.Marshal(observation.loss)
				textBytes += len(raw)
			}
			if inputBytes > v.maxInputBytes || textBytes > v.maxRetainedText {
				v.fallback = true
				return
			}
			headers[entry.Name()] = observation
		}
		v.headers = headers // publish only the complete immutable catalogue
	})
	if v.directoryError != "" || v.inventory != reviewHeaderInventory(entries) {
		return nil, fmt.Errorf("pose: review inputs changed during operation: bundle directory")
	}
	if v.fallback {
		return nil, nil
	}
	return v.headers, nil
}

// Status is advisory outside a shared operation. Within one, share only
// a successful read and recheck it before accepting the operation.
func (s reviewReader) reviewTreeSnapshot() *workingTreeSnapshot {
	v := s.view
	if v == nil || v.coordinator != nil || !s.bound() {
		return takeWorkingTreeSnapshotIn(s.files, s.root)
	}
	v.treeOnce.Do(func() { v.tree = takeWorkingTreeSnapshotIn(v.files, v.root) })
	if v.tree.ok {
		return v.tree
	}
	return takeWorkingTreeSnapshotIn(v.files, v.root)
}
func (v *reviewOperationView) validate() error {
	if o := v.checkout; o != nil && o.head != "" && o.head != readCheckoutCommit(v.root) {
		return fmt.Errorf("pose: review inputs changed during operation: checkout HEAD: %w", ErrGovernanceReadViewChanged)
	}
	if v.tree != nil && v.tree.ok && !reflect.DeepEqual(v.tree, takeWorkingTreeSnapshotIn(v.files, v.root)) {
		return fmt.Errorf("pose: review inputs changed during operation: working tree status: %w", ErrGovernanceReadViewChanged)
	}
	if v.contextConflict.Load() {
		return fmt.Errorf("pose: review inputs changed during operation: Store context")
	}
	if v.coordinator != nil || !v.used {
		return nil
	}
	dir, err := ensureReviewArtifactDirIn(v.files, v.root, InstanceRel(v.root, "review-bundles"), false)
	var entries []os.DirEntry
	if err == nil {
		entries, err = v.files.ReadDir(dir)
	}
	if v.directoryError != "" {
		if err != nil && err.Error() == v.directoryError {
			return nil
		}
		return fmt.Errorf("pose: review inputs changed during operation: bundle directory availability")
	}
	if err != nil {
		return fmt.Errorf("pose: review inputs changed during operation: %w", err)
	}
	if reviewHeaderInventory(entries) != v.inventory {
		return fmt.Errorf("pose: review inputs changed during operation: bundle inventory")
	}
	if v.fallback {
		return nil
	} // no header observations were reused
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		before := v.headers[entry.Name()]
		raw, err := v.files.ReadFile(filepath.Join(dir, entry.Name()))
		if before.readError != "" {
			if err != nil && err.Error() == before.readError {
				continue
			}
			return fmt.Errorf("pose: review inputs changed during operation: %s availability", entry.Name())
		}
		if err != nil {
			return fmt.Errorf("pose: review inputs changed during operation: %s: %w", entry.Name(), err)
		}
		if sha256.Sum256(raw) != before.digest {
			return fmt.Errorf("pose: review inputs changed during operation: %s bytes", entry.Name())
		}
	}
	return nil
}

// WithReviewCoordinator audits shared selection and catalogue inputs after all
// scope callbacks join. Findings must be buffered until this function returns.
// Scope operations certify their own closures, not a simultaneous batch snapshot.
func WithReviewCoordinator(s Store, run func(Store) error) error {
	var callbackErr error
	auditErr := WithReviewOperationView(s, func(shared Store) {
		v := shared.capture.view
		if v == nil {
			callbackErr = fmt.Errorf("pose: review coordinator requires comparable Files binding")
			return
		}
		readView, _ := governanceReadViewFromFiles(FilesOrNative(shared.FS))
		v.scopeBase = readView.operation.baseStore
		v.scopeRoots = readView.operation.initialRoots
		v.scopeConflicts = readView.operation.initialConflicts
		v.coordinatorStore = shared
		callbackErr = run(shared)
	})
	return errors.Join(callbackErr, auditErr)
}

// reviewScopeCatalogue authorizes reuse against the exact coordinator Store,
// and creates a separately bound catalogue consumer. It never unwraps Files.
type reviewScopeCatalogue interface {
	scopeCatalogue(Store) (Store, *reviewOperationView, error)
}

func (v *reviewOperationView) scopeCatalogue(s Store) (Store, *reviewOperationView, error) {
	if !v.boundTo(s) || v.coordinator != nil || v.coordinatorStore.capture.view != v {
		return Store{}, nil, refuseReviewOperationContext(s.capture.view, nil, nil)
	}
	v.scopeInit.Do(func() {
		shared := v.coordinatorStore
		v.captureSpecs(reviewReaderFor(shared))
		if v.specErr != nil {
			v.scopeInitErr = v.specErr
			return
		}
		dir, err := ensureReviewArtifactDirIn(v.files, v.root, InstanceRel(v.root, "review-bundles"), false)
		if err != nil {
			v.observeDirectoryError(reviewReaderFor(shared), err)
			return
		}
		entries, err := v.files.ReadDir(dir)
		if err != nil {
			v.observeDirectoryError(reviewReaderFor(shared), err)
			return
		}
		_, v.scopeInitErr = reviewReaderFor(shared).reviewBundleHeaders(dir, entries)
	})
	if v.scopeInitErr != nil {
		return Store{}, nil, v.scopeInitErr
	}
	return v.scopeBase, v, nil
}

// WithReviewScopeOperationView evaluates one scope, including recursive children
// and authorized roots, with an independent bounded capture and final audit.
func WithReviewScopeOperationView(s Store, run func(Store) error) error {
	var catalog reviewScopeCatalogue = s.capture.view
	if s.capture.view == nil {
		return fmt.Errorf("pose: review scope requires an active coordinator")
	}
	base, parent, err := catalog.scopeCatalogue(s)
	if err != nil {
		return err
	}
	base, readView := beginGovernanceReadView(base)
	shared := readView.bindProducer(base, "review-operation")
	// The consumed index's inputs, the federated material among them, are the
	// same for every scope of the coordinator: they are checked once, under
	// the coordinator's view, whose audit runs after every scope joins (ADR
	// governance-reads-use-bounded-operation-scoped-views D12). Linked before the allowance is adopted: operation values
	// live in the coordinator's memo (batch round 26, inventory N702).
	if coordinatorView, _ := governanceReadViewFromFiles(FilesOrNative(parent.coordinatorStore.FS)); coordinatorView != nil && coordinatorView.operation != nil {
		readView.operation.indexInputsFrom = coordinatorView.operation
		readView.operation.indexInputsFiles = FilesOrNative(parent.coordinatorStore.FS)
	}
	// The operation's one inventory allowance: the one the store brought,
	// registered as the operation's, so every coordinator inside shares it
	// (batch round 23, Allowance4Aggregate).
	shared.capture.adoptInventory(FilesOrNative(shared.FS))
	if shared.Federation.Resolver != nil && shared.Federation.Resolver.Roots != nil {
		resolver := shared.Federation.Resolver.WithSpecSnapshots()
		shared.Federation.Resolver = &resolver
	}
	if !sameStringMap(parent.scopeRoots, readView.operation.initialRoots) || !sameBoolMap(parent.scopeConflicts, readView.operation.initialConflicts) {
		readView.markUnknown("review-operation", "scope authorized root vector differs from coordinator")
		return errors.Join(errGovernanceReadViewOutsideRoot, reviewOperationGovernanceAuditError(readView.audit(), readView, nil))
	}
	view := &reviewOperationView{root: filepath.Clean(shared.Root), files: FilesOrNative(shared.FS), project: shared.Federation.ProjectID, resolver: shared.Federation.Resolver,
		coordinator: parent, specUsed: parent.specUsed, specErr: parent.specErr, specFallback: parent.specFallback, specDigest: parent.specDigest, specEntries: parent.specEntries, specBySlug: parent.specBySlug,
		specBodySeen: make([]bool, len(parent.specEntries)), specBodyDigests: make([][32]byte, len(parent.specEntries)),
		used: parent.used, directoryError: parent.directoryError, inventory: parent.inventory, headers: parent.headers, fallback: parent.fallback,
		maxRecords: parent.maxRecords, maxInputBytes: parent.maxInputBytes, maxRetainedText: parent.maxRetainedText}
	view.specOnce.Do(func() {})
	view.once.Do(func() {})
	var callbackErr error
	operationErr := withReviewOperationView(shared, view, func(scoped Store) { callbackErr = run(scoped) })
	return finishReviewOperation(readView, view, callbackErr, operationErr)
}

// reviewReader binds one operation's catalogue, body observations, headers
// and working tree. Check the binding at use time, including escaped readers
// whose operation has since closed.
type reviewReader struct {
	root         string
	files        Files
	view         *reviewOperationView
	project      string
	resolver     *ArtifactResolver
	readLocation specLocationReader
	list         func(string, string, *[32]byte) ([]Spec, error)
}

func reviewReaderFor(s Store) reviewReader {
	return reviewReader{
		root: s.Root, files: FilesOrNative(s.FS), view: s.capture.view,
		project: s.Federation.ProjectID, resolver: s.Federation.Resolver,
		readLocation: SpecDiscoveryFor(s).readSpecLocation, list: SpecDiscoveryFor(s).listCapturedSpecs,
	}
}
