package pose

// Review evidence keyed by scope and bundle (spec
// pose-evidence-ledgers-keyed-by-scope; ADR instance-layout-by-purpose,
// section 3). In a layout-2 instance a bundle and the records about it live
// in one directory:
//
//	.pose/evidence/<kind>/<slug>/<bundle-id>/
//	  bundle.json
//	  attestations/<attestation-id>.json
//
// A milestone scope takes two segments, roadmap then milestone, each a
// validated slug. A scope read lists its own directory; a read by bundle id
// finds the directory through an index built per operation from directory
// listings alone. The ledger directories of before stay readable while they
// exist.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// keyedEvidenceWrites places new bundles of a layout-2 instance in their
// keyed directory; the records about a bundle always go where the bundle is.
// Every reader of an evidence path knows the keyed layout (spec
// pose-evidence-ledgers-keyed-by-scope R1); a test turns it off to write the
// ledgers of before.
var keyedEvidenceWrites = true

const (
	evidenceRel             = KeyedEvidenceRoot
	keyedBundleFile         = "bundle.json"
	keyedAttestationsSubdir = "attestations"
)

// keyedEvidenceKinds are the scope kinds a keyed directory is named by, with
// the number of path segments their slug takes.
var keyedEvidenceKinds = map[string]int{"spec": 1, "roadmap": 1, "milestone": 2}

// EvidenceScopeRel is the keyed directory of scope's evidence.
func EvidenceScopeRel(scope string) (string, error) {
	ref, err := ParseScopeRef(scope)
	if err != nil {
		return "", err
	}
	if ref.Kind == "milestone" {
		return path.Join(evidenceRel, "milestone", ref.Roadmap, ref.Milestone), nil
	}
	return path.Join(evidenceRel, ref.Kind, ref.Slug), nil
}

// EvidenceBundleRel is the keyed directory of a bundle of scope.
func EvidenceBundleRel(scope, bundleID string) (string, error) {
	if !validReviewBundleID(bundleID) {
		return "", fmt.Errorf("pose: invalid review bundle id %q", bundleID)
	}
	dir, err := EvidenceScopeRel(scope)
	if err != nil {
		return "", err
	}
	return path.Join(dir, bundleID), nil
}

func validReviewBundleID(id string) bool {
	return strings.HasPrefix(id, "rvb-") && len(id) == 20 && isLowerHex(id[4:])
}

func validReviewAttestationID(id string) bool {
	return strings.HasPrefix(id, "rva-") && len(id) == 20 && isLowerHex(id[4:])
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return s != ""
}

// keyedEvidenceAnyLayout lets a test keep keyed evidence in a layout-1
// fixture.
var keyedEvidenceAnyLayout = false

// EvidenceLedger binds scoped review evidence and its relocation journal
// to the operation's files, selection limits and optional scan cache.
type EvidenceLedger struct {
	root      string
	files     Files
	budget    ledgerSelectionBudget
	keyedScan *keyedScanCache
}

func Evidence(store Store) EvidenceLedger {
	return EvidenceLedger{root: store.Root, files: store.fsys(), budget: selectionBudget(store), keyedScan: store.keyedScan}
}

// WritesKeyedEvidence: a new bundle goes to its keyed directory.
func (s EvidenceLedger) WritesKeyedEvidence() bool {
	return keyedEvidenceWrites && (keyedEvidenceAnyLayout || InstanceLayoutVersion(s.root) == 2)
}

// keyedBundle is one keyed bundle directory.
type keyedBundle struct {
	ID    string
	Scope string
	Rel   string
}

// keyedEvidenceIndex is every keyed bundle directory of the instance, and
// what under the keyed tree is not one.
type keyedEvidenceIndex struct {
	Bundles map[string]keyedBundle
	Losses  []SourceLoss
}

// keyedEvidence lists the keyed tree once per operation. The index is shared
// by the operation's readers: none of them changes it.
func (s EvidenceLedger) keyedEvidence() (keyedEvidenceIndex, error) {
	index, _, err := keyedMemo(s, "keyed-evidence\x00"+filepath.Clean(s.root), s.listKeyedEvidence)
	return index, err
}

func (s EvidenceLedger) listKeyedEvidence() (keyedEvidenceIndex, error) {
	index := keyedEvidenceIndex{Bundles: map[string]keyedBundle{}, Losses: []SourceLoss{}}
	seen := map[string][]keyedBundle{}
	budget := s.budget
	kinds := make([]string, 0, len(keyedEvidenceKinds))
	for kind := range keyedEvidenceKinds {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		scopes, losses, err := s.keyedScopeDirs(kind)
		if err != nil {
			return keyedEvidenceIndex{}, err
		}
		if !budget.takeLosses(losses) {
			return keyedEvidenceIndex{}, errLedgerSelectionLimit
		}
		index.Losses = append(index.Losses, losses...)
		for _, scope := range scopes {
			bundles, losses, err := s.keyedBundlesOf(scope)
			if err != nil {
				return keyedEvidenceIndex{}, err
			}
			if !budget.takeLosses(losses) {
				return keyedEvidenceIndex{}, errLedgerSelectionLimit
			}
			index.Losses = append(index.Losses, losses...)
			for _, b := range bundles {
				if !budget.take(1, 0, len(b.ID)+len(b.Scope)+len(b.Rel)) {
					return keyedEvidenceIndex{}, errLedgerSelectionLimit
				}
				seen[b.ID] = append(seen[b.ID], b)
			}
		}
	}
	for id, places := range seen {
		if len(places) == 1 {
			index.Bundles[id] = places[0]
			continue
		}
		// One bundle in two scopes is neither's until the copies are
		// resolved by hand.
		for _, b := range places {
			index.Losses = append(index.Losses, SourceLoss{Producer: "review-bundles", Artifact: b.Rel, Kind: LossInvalid, Detail: "the bundle has a keyed directory under more than one scope"})
		}
	}
	return index, nil
}

// keyedScopeDirs lists the scopes of kind that have a keyed directory.
func (s EvidenceLedger) keyedScopeDirs(kind string) ([]string, []SourceLoss, error) {
	base := path.Join(evidenceRel, kind)
	first, losses, err := s.keyedSubdirs(base, func(name string) bool { return ValidateSlug(name) == nil })
	if err != nil {
		return nil, nil, err
	}
	scopes := []string{}
	for _, name := range first {
		if keyedEvidenceKinds[kind] == 1 {
			scopes = append(scopes, kind+":"+name)
			continue
		}
		second, more, err := s.keyedSubdirs(path.Join(base, name), func(name string) bool { return ValidateSlug(name) == nil })
		if err != nil {
			return nil, nil, err
		}
		losses = append(losses, more...)
		for _, milestone := range second {
			scopes = append(scopes, kind+":"+name+"/"+milestone)
		}
	}
	return scopes, losses, nil
}

// keyedBundlesOf lists the bundle directories of scope.
func (s EvidenceLedger) keyedBundlesOf(scope string) ([]keyedBundle, []SourceLoss, error) {
	dir, err := EvidenceScopeRel(scope)
	if err != nil {
		return nil, nil, err
	}
	names, losses, err := s.keyedSubdirs(dir, validReviewBundleID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]keyedBundle, 0, len(names))
	for _, id := range names {
		out = append(out, keyedBundle{ID: id, Scope: scope, Rel: path.Join(dir, id)})
	}
	return out, losses, nil
}

// keyedSubdirs lists the directories under rel whose names valid accepts;
// any other entry is a loss, never skipped in silence. A missing rel is
// empty. A link is refused, as for every review artifact directory.
func (s EvidenceLedger) keyedSubdirs(rel string, valid func(string) bool) ([]string, []SourceLoss, error) {
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, rel, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.files.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	names := []string{}
	losses := []SourceLoss{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !valid(name) || entry.Type()&fs.ModeSymlink != 0 || !entry.IsDir() {
			losses = append(losses, SourceLoss{Producer: "review-bundles", Artifact: path.Join(rel, name), Kind: LossInvalid, Detail: "the entry is not a keyed evidence directory"})
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, losses, nil
}

// keyedBundleRel is where bundle id is kept in the keyed tree, if it is.
func (s EvidenceLedger) keyedBundleRel(id string) (keyedBundle, bool, error) {
	index, err := s.keyedEvidence()
	if err != nil {
		return keyedBundle{}, false, err
	}
	b, ok := index.Bundles[id]
	return b, ok, nil
}

// The files of a run kept with its bundle (ADR instance-layout-by-purpose,
// section 3):
//
//	<bundle-dir>/runs/<run-id>/record.json, transcript, events.ndjson,
//	witness.json, proofs/<proof-id>.json
//	<bundle-dir>/conclusions/<run-id>.json
const (
	keyedRunsSubdir        = "runs"
	keyedRunRecord         = "record.json"
	keyedRunTranscript     = "transcript"
	keyedRunEvents         = "events.ndjson"
	keyedRunWitness        = "witness.json"
	keyedRunProofsSubdir   = "proofs"
	keyedConclusionsSubdir = "conclusions"
)

func validReviewRunID(id string) bool {
	return strings.HasPrefix(id, "rrn-") && len(id) == 20 && isLowerHex(id[4:])
}

// reviewRunPlace is where the files of one run are, in either layout.
type reviewRunPlace struct {
	Keyed bool
	// Dir is the run's directory when keyed, the runs ledger otherwise.
	Dir        string
	Record     string
	Transcript string
	Events     string
	Witness    string
	Proofs     string
	Conclusion string
}

// legacyReviewRunPlace is a run's files in the ledgers of before.
func legacyReviewRunPlace(runID string) reviewRunPlace {
	return reviewRunPlace{
		Dir:        reviewRunsDir,
		Record:     path.Join(reviewRunsDir, runID+".json"),
		Transcript: path.Join(reviewRunsDir, runID+".transcript"),
		Events:     path.Join(reviewRunsDir, runID+".events.ndjson"),
		Witness:    path.Join(reviewRunLedgerDir, runID+".json"),
		Proofs:     path.Join(reviewRunProofDir, runID),
		Conclusion: path.Join(ReviewConclusionsDir, runID+".json"),
	}
}

// keyedReviewRunPlace is a run's files in its bundle's directory.
func keyedReviewRunPlace(bundleRel, runID string) reviewRunPlace {
	dir := path.Join(bundleRel, keyedRunsSubdir, runID)
	return reviewRunPlace{
		Keyed:      true,
		Dir:        dir,
		Record:     path.Join(dir, keyedRunRecord),
		Transcript: path.Join(dir, keyedRunTranscript),
		Events:     path.Join(dir, keyedRunEvents),
		Witness:    path.Join(dir, keyedRunWitness),
		Proofs:     path.Join(dir, keyedRunProofsSubdir),
		Conclusion: path.Join(bundleRel, keyedConclusionsSubdir, runID+".json"),
	}
}

// reviewRunPlaceFor is where a run of bundleID is written and read: with its
// bundle when the bundle is keyed, in the ledgers of before otherwise.
func (s EvidenceLedger) reviewRunPlaceFor(bundleID, runID string) (reviewRunPlace, error) {
	if bundleID != "" {
		keyed, ok, err := s.keyedBundleRel(bundleID)
		if err != nil {
			return reviewRunPlace{}, err
		}
		if ok {
			return keyedReviewRunPlace(keyed.Rel, runID), nil
		}
	}
	return legacyReviewRunPlace(runID), nil
}

// keyedRunTranscriptRel is the transcript path a keyed run records: derived
// from its scope and bundle, so a record can be checked against it.
func keyedRunTranscriptRel(scope, bundleID, runID string) (string, error) {
	bundleRel, err := EvidenceBundleRel(scope, bundleID)
	if err != nil {
		return "", err
	}
	return keyedReviewRunPlace(bundleRel, runID).Transcript, nil
}

// keyedRun is one keyed run directory.
type keyedRun struct {
	ID     string
	Bundle keyedBundle
	Place  reviewRunPlace
}

// keyedRunsOf lists the run directories of a keyed bundle.
func (s EvidenceLedger) keyedRunsOf(b keyedBundle) ([]keyedRun, []SourceLoss, error) {
	rel := path.Join(b.Rel, keyedRunsSubdir)
	names, losses, err := s.keyedSubdirs(rel, validReviewRunID)
	if err != nil {
		return nil, nil, err
	}
	for i := range losses {
		losses[i].Producer = "review-runs"
	}
	out := make([]keyedRun, 0, len(names))
	for _, id := range names {
		out = append(out, keyedRun{ID: id, Bundle: b, Place: keyedReviewRunPlace(b.Rel, id)})
	}
	return out, losses, nil
}

// keyedRunIndex is every keyed run directory by run id, listed once per
// operation and only when a run is looked up by its id alone.
type keyedRunIndex struct {
	Runs   map[string]keyedRun
	Losses []SourceLoss
}

func (s EvidenceLedger) keyedRuns() (keyedRunIndex, error) {
	index, _, err := keyedMemo(s, "keyed-evidence-runs\x00"+filepath.Clean(s.root), func() (keyedRunIndex, error) {
		bundles, err := s.keyedEvidence()
		if err != nil {
			return keyedRunIndex{}, err
		}
		out := keyedRunIndex{Runs: map[string]keyedRun{}, Losses: []SourceLoss{}}
		ids := make([]string, 0, len(bundles.Bundles))
		for id := range bundles.Bundles {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		seen := map[string][]keyedRun{}
		budget := s.budget
		for _, id := range ids {
			runs, losses, err := s.keyedRunsOf(bundles.Bundles[id])
			if err != nil {
				return keyedRunIndex{}, err
			}
			if !budget.takeLosses(losses) {
				return keyedRunIndex{}, errLedgerSelectionLimit
			}
			out.Losses = append(out.Losses, losses...)
			for _, r := range runs {
				if !budget.take(1, 0, len(r.ID)+len(r.Place.Dir)+len(r.Place.Record)+len(r.Place.Transcript)+len(r.Place.Events)+len(r.Place.Witness)+len(r.Place.Proofs)+len(r.Place.Conclusion)) {
					return keyedRunIndex{}, errLedgerSelectionLimit
				}
				seen[r.ID] = append(seen[r.ID], r)
			}
		}
		for id, places := range seen {
			if len(places) == 1 {
				out.Runs[id] = places[0]
				continue
			}
			for _, r := range places {
				out.Losses = append(out.Losses, SourceLoss{Producer: "review-runs", Artifact: r.Place.Dir, Kind: LossInvalid, Detail: "the run has a keyed directory under more than one bundle"})
			}
		}
		return out, nil
	})
	return index, err
}

// reviewRunPlaceByID is where run id is, when only its id is known: the
// ledgers of before first, then the keyed run directories.
func (s EvidenceLedger) reviewRunPlaceByID(runID string) (reviewRunPlace, bool, error) {
	legacy := legacyReviewRunPlace(runID)
	if _, err := s.files.Lstat(InstancePath(s.root, legacy.Record)); err == nil {
		return legacy, true, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return reviewRunPlace{}, false, err
	}
	r, ok, err := s.keyedRunByID(runID)
	if err != nil || !ok {
		return legacy, false, err
	}
	return r.Place, true, nil
}

// keyedRunByID is the keyed directory of run id, when the ledgers of before
// do not hold its record.
func (s EvidenceLedger) keyedRunByID(runID string) (keyedRun, bool, error) {
	if !validReviewRunID(runID) {
		return keyedRun{}, false, nil
	}
	if _, err := s.files.Lstat(InstancePath(s.root, legacyReviewRunPlace(runID).Record)); err == nil {
		return keyedRun{}, false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return keyedRun{}, false, err
	}
	index, err := s.keyedRuns()
	if err != nil {
		return keyedRun{}, false, err
	}
	r, ok := index.Runs[runID]
	return r, ok, nil
}

// readKeyedReviewRuns reads the keyed runs of scope, or every keyed run when
// scope is empty, with the checks the runs ledger has: a record that is not
// regular, too large or invalid is lost; a run kept with another bundle or
// scope than its own is lost; a version-1 run needs its witness, and a run
// whose witness and record agree is witnessed. A run directory without a
// record is lost history, never an empty one.
func (s EvidenceLedger) readKeyedReviewRuns(scope string, budget *reviewInventoryBudget, witnessed *[]ReviewRun) ([]ReviewRun, []string, error) {
	var bundles []keyedBundle
	if scope == "" {
		index, err := s.keyedEvidence()
		if err != nil {
			return nil, nil, err
		}
		for _, b := range index.Bundles {
			bundles = append(bundles, b)
		}
		sort.Slice(bundles, func(i, j int) bool { return bundles[i].Rel < bundles[j].Rel })
	} else if _, err := ParseScopeRef(scope); err == nil {
		list, _, err := s.keyedBundlesOf(scope)
		if err != nil {
			return nil, nil, err
		}
		bundles = list
	}
	files := s.files
	out := []ReviewRun{}
	lost := []string{}
	for _, b := range bundles {
		runs, losses, err := s.keyedRunsOf(b)
		if err != nil {
			return nil, nil, err
		}
		for _, loss := range losses {
			lost = append(lost, loss.Artifact+" ("+loss.Detail+")")
		}
		for _, r := range runs {
			recordFile := InstancePath(s.root, r.Place.Record)
			witnessFile := InstancePath(s.root, r.Place.Witness)
			info, infoErr := files.Lstat(recordFile)
			if errors.Is(infoErr, fs.ErrNotExist) {
				lost = append(lost, "missing run record "+r.ID)
				continue
			}
			if infoErr != nil || !info.Mode().IsRegular() {
				lost = append(lost, r.ID+" (not a regular file)")
				continue
			}
			if info.Size() < 0 || info.Size() > reviewLedgerMaxBytes {
				lost = append(lost, r.ID+" (record exceeds bound or is unreadable)")
				continue
			}
			raw, err := readLedgerRawBudgetIn(files, recordFile, budget)
			if err != nil {
				lost = append(lost, r.ID+" ("+err.Error()+")")
				if errors.Is(err, errReviewLedgerBudget) {
					return out, lost, nil
				}
				continue
			}
			recordDigest := digestBytes(raw)
			decoded := decodeReviewRunRecord(r.ID+".json", raw, recordDigest)
			if decoded.laxErr != nil || decoded.lax.RunID == "" {
				lost = append(lost, r.ID+" (not a review run)")
				continue
			}
			if decoded.validateErr != nil {
				lost = append(lost, r.ID+" ("+decoded.validateErr.Error()+")")
				continue
			}
			run := decoded.laxRun()
			if run.RunID != r.ID || run.BundleID != b.ID || run.Scope != b.Scope {
				lost = append(lost, r.ID+" (kept with another bundle or scope than its own)")
				continue
			}
			run.Path = r.Place.Record
			out = append(out, run)
			var w reviewRunWitness
			if werr := readLedgerJSONBudgetIn(files, witnessFile, &w, budget); werr != nil {
				if errors.Is(werr, fs.ErrNotExist) {
					if run.LedgerVersion == 1 {
						lost = append(lost, "missing run witness "+r.ID)
					}
					continue
				}
				lost = append(lost, werr.Error())
				if errors.Is(werr, errReviewLedgerBudget) {
					return out, lost, nil
				}
				continue
			}
			if w.SchemaVersion != 1 || w.RunID != r.ID {
				lost = append(lost, "invalid run witness "+r.ID)
				continue
			}
			strict, strictErr := decoded.strictRun(raw)
			if strictErr != nil {
				lost = append(lost, "unreadable witnessed run "+r.ID)
				continue
			}
			if recordDigest != w.RecordDigest || strict.TranscriptDigest != w.TranscriptDigest || strict.BundleID != w.BundleID || strict.Scope != w.Scope {
				lost = append(lost, "rewritten witnessed run "+r.ID)
				continue
			}
			if witnessed != nil {
				strict.Path = r.Place.Record
				*witnessed = append(*witnessed, strict)
			}
		}
	}
	return out, lost, nil
}

// reviewRunPlaceOf is where the files of a loaded run are: its record's path
// says which layout keeps it.
func reviewRunPlaceOf(run ReviewRun) reviewRunPlace {
	if strings.HasPrefix(run.Path, KeyedEvidenceRoot+"/") && path.Base(run.Path) == keyedRunRecord {
		// <bundle-dir>/runs/<run-id>/record.json
		return keyedReviewRunPlace(path.Dir(path.Dir(path.Dir(run.Path))), run.RunID)
	}
	return legacyReviewRunPlace(run.RunID)
}

// keyedRunsPathspec names every keyed run's files for Git.
const keyedRunsPathspec = ":(glob)" + KeyedEvidenceRoot + "/**/" + keyedRunsSubdir + "/**"

// recordedEvidenceMove: deleted, a path under .pose/, was moved and the
// relocation journal (or the keyed rule) leads to where it is now; the
// resolution fails when the destination is gone.
func (s EvidenceLedger) recordedEvidenceMove(deleted string) bool {
	moved, err := s.ResolveRelocatedPath(deleted)
	return err == nil && moved != deleted
}

// keyedEvidenceOperation is the operation the keyed migration records in the
// relocation journal, one entry per bundle.
const keyedEvidenceOperation = "evidence-keyed"

// resolveByKeyedRule resolves a recorded path of a review record kept in the
// ledgers of before, in either layout's spelling, to where the keyed
// migration moved it: the record's id leads to its bundle's directory, whose
// move the relocation journal records (spec
// pose-evidence-ledgers-keyed-by-scope R5). ok is false when p is no such
// path, or its record is not kept by a migrated bundle.
func (s EvidenceLedger) resolveByKeyedRule(p string) (string, bool, error) {
	v1 := LayoutV1Name(p)
	dir, name := path.Split(v1)
	dir = strings.TrimSuffix(dir, "/")
	var target string
	switch {
	case dir == "review-bundles" && strings.HasSuffix(name, ".json"):
		bundleID := strings.TrimSuffix(name, ".json")
		if !validReviewBundleID(bundleID) {
			return "", false, nil
		}
		b, ok, err := s.keyedBundleRel(bundleID)
		if err != nil || !ok {
			return "", false, err
		}
		target = path.Join(b.Rel, keyedBundleFile)
	case dir == "review-attestations" && strings.HasSuffix(name, ".json"):
		id := strings.TrimSuffix(name, ".json")
		if !validReviewAttestationID(id) {
			return "", false, nil
		}
		place, err := s.findKeyedAttestation(id)
		if err != nil || place == nil {
			return "", false, err
		}
		target = place.rel
	case dir == "review-runs", dir == "review-run-ledger", dir == "review-conclusions", path.Dir(dir) == "review-run-proofs":
		runID, suffix, _ := strings.Cut(name, ".")
		if path.Dir(dir) == "review-run-proofs" {
			runID, suffix = path.Base(dir), name
		}
		r, ok, err := s.keyedRunByID(runID)
		if err != nil || !ok {
			return "", false, err
		}
		switch {
		case dir == "review-runs" && suffix == "json":
			target = r.Place.Record
		case dir == "review-runs" && suffix == "transcript":
			target = r.Place.Transcript
		case dir == "review-runs" && suffix == "events.ndjson":
			target = r.Place.Events
		case dir == "review-run-ledger" && suffix == "json":
			target = r.Place.Witness
		case dir == "review-conclusions" && suffix == "json":
			target = r.Place.Conclusion
		case path.Dir(dir) == "review-run-proofs" && strings.HasPrefix(suffix, "rrp-") && strings.HasSuffix(suffix, ".json"):
			target = path.Join(r.Place.Proofs, suffix)
		default:
			return "", false, nil
		}
	default:
		return "", false, nil
	}
	ledger := dir
	if path.Dir(dir) == "review-run-proofs" {
		ledger = "review-run-proofs"
	}
	if !s.keyedLedgerMoveRecorded(ledger) {
		return "", false, nil
	}
	if _, err := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(target))); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	return target, true, nil
}

// keyedLedgerMoveRecorded: the relocation journal records that the records
// of the ledger directory v1 (a layout-1 name) moved by the keyed rule.
func (s EvidenceLedger) keyedLedgerMoveRecorded(v1 string) bool {
	entries, _, err := keyedMemo(s, "relocations\x00"+filepath.Clean(s.root), s.ReadRelocations)
	if err != nil {
		return false
	}
	from := map[string]bool{}
	for _, spelling := range InstanceSpellings(v1) {
		from[spelling] = true
	}
	for _, entry := range entries {
		if entry.Kind == RelocationKeyedKind && entry.To == KeyedEvidenceRoot && from[entry.From] {
			return true
		}
	}
	return false
}

// Review record kinds, as EvidenceRecordOf names them.
const (
	EvidenceBundle      = "bundle"
	EvidenceAttestation = "attestation"
	EvidenceRunRecord   = "run"
	EvidenceTranscript  = "transcript"
	EvidenceEvents      = "events"
	EvidenceWitness     = "witness"
	EvidenceProof       = "proof"
	EvidenceConclusion  = "conclusion"
)

// EvidenceRecord is the review record a path holds: its kind, its id and,
// for a keyed path, the bundle directory it is kept in.
type EvidenceRecord struct {
	Kind   string
	ID     string
	Keyed  bool
	Bundle string
}

// EvidenceRecordOf says which review record rel, a project-relative path,
// holds: in a ledger directory of before, in either layout's spelling, or in
// a keyed bundle directory. ok is false for any other path, a malformed name
// included (spec pose-evidence-ledgers-keyed-by-scope R1).
func EvidenceRecordOf(rel string) (EvidenceRecord, bool) {
	p := path.Clean(filepath.ToSlash(rel))
	// The ledgers of before are spelled under the same root in layout 2:
	// only a path the keyed layout names is keyed.
	if strings.HasPrefix(p, KeyedEvidenceRoot+"/") {
		if rec, ok := keyedEvidenceRecordOf(p); ok {
			return rec, true
		}
	}
	return legacyEvidenceRecordOf(p)
}

func keyedEvidenceRecordOf(p string) (EvidenceRecord, bool) {
	parts := strings.Split(strings.TrimPrefix(p, KeyedEvidenceRoot+"/"), "/")
	segments, known := keyedEvidenceKinds[parts[0]]
	if !known || len(parts) < 2+segments+1 {
		return EvidenceRecord{}, false
	}
	for _, slug := range parts[1 : 1+segments] {
		if ValidateSlug(slug) != nil {
			return EvidenceRecord{}, false
		}
	}
	bundle := parts[1+segments]
	if !validReviewBundleID(bundle) {
		return EvidenceRecord{}, false
	}
	keyed := func(kind, id string) (EvidenceRecord, bool) {
		return EvidenceRecord{Kind: kind, ID: id, Keyed: true, Bundle: bundle}, true
	}
	tail := parts[2+segments:]
	switch {
	case len(tail) == 1 && tail[0] == keyedBundleFile:
		return keyed(EvidenceBundle, bundle)
	case len(tail) == 2 && tail[0] == keyedAttestationsSubdir && validReviewAttestationID(strings.TrimSuffix(tail[1], ".json")) && strings.HasSuffix(tail[1], ".json"):
		return keyed(EvidenceAttestation, strings.TrimSuffix(tail[1], ".json"))
	case len(tail) == 2 && tail[0] == keyedConclusionsSubdir && validReviewRunID(strings.TrimSuffix(tail[1], ".json")) && strings.HasSuffix(tail[1], ".json"):
		return keyed(EvidenceConclusion, strings.TrimSuffix(tail[1], ".json"))
	case len(tail) == 3 && tail[0] == keyedRunsSubdir && validReviewRunID(tail[1]):
		kind := map[string]string{keyedRunRecord: EvidenceRunRecord, keyedRunTranscript: EvidenceTranscript, keyedRunEvents: EvidenceEvents, keyedRunWitness: EvidenceWitness}[tail[2]]
		if kind == "" {
			return EvidenceRecord{}, false
		}
		return keyed(kind, tail[1])
	case len(tail) == 4 && tail[0] == keyedRunsSubdir && validReviewRunID(tail[1]) && tail[2] == keyedRunProofsSubdir && validRunProofName(tail[3]):
		return keyed(EvidenceProof, strings.TrimSuffix(tail[3], ".json"))
	}
	return EvidenceRecord{}, false
}

func legacyEvidenceRecordOf(p string) (EvidenceRecord, bool) {
	v1 := LayoutV1Name(p)
	dir, name := path.Split(v1)
	dir = strings.TrimSuffix(dir, "/")
	id, suffix, _ := strings.Cut(name, ".")
	switch {
	case dir == "review-bundles" && suffix == "json" && validReviewBundleID(id):
		return EvidenceRecord{Kind: EvidenceBundle, ID: id}, true
	case dir == "review-attestations" && suffix == "json" && validReviewAttestationID(id):
		return EvidenceRecord{Kind: EvidenceAttestation, ID: id}, true
	case dir == "review-conclusions" && suffix == "json" && validReviewRunID(id):
		return EvidenceRecord{Kind: EvidenceConclusion, ID: id}, true
	case dir == "review-run-ledger" && suffix == "json" && validReviewRunID(id):
		return EvidenceRecord{Kind: EvidenceWitness, ID: id}, true
	case dir == "review-runs" && validReviewRunID(id):
		kind := map[string]string{"json": EvidenceRunRecord, "transcript": EvidenceTranscript, "events.ndjson": EvidenceEvents}[suffix]
		if kind == "" {
			return EvidenceRecord{}, false
		}
		return EvidenceRecord{Kind: kind, ID: id}, true
	case path.Dir(dir) == "review-run-proofs" && validReviewRunID(path.Base(dir)) && validRunProofName(name):
		return EvidenceRecord{Kind: EvidenceProof, ID: id}, true
	}
	return EvidenceRecord{}, false
}

func validRunProofName(name string) bool {
	id, ok := strings.CutSuffix(name, ".json")
	return ok && strings.HasPrefix(id, "rrp-") && len(id) == 68 && isLowerHex(id[4:])
}

// ReviewBundleRecordRel is the project-relative path of bundle id's record:
// in its keyed directory when it is kept there, else in the ledger of
// before.
func (s EvidenceLedger) ReviewBundleRecordRel(id string) (string, error) {
	b, ok, err := s.keyedBundleRel(id)
	if err != nil {
		return "", err
	}
	if ok {
		return path.Join(b.Rel, keyedBundleFile), nil
	}
	return InstanceRel(s.root, "review-bundles/"+id+".json"), nil
}

// ReviewAttestationRecordRel is the project-relative path of attestation
// id's record, where LoadReviewAttestation reads it.
func (s EvidenceLedger) ReviewAttestationRecordRel(id string) (string, error) {
	legacy := InstanceRel(s.root, "review-attestations/"+id+".json")
	// The ledger directory is confined before anything in it is inspected:
	// a linked directory is refused, never looked through.
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, InstanceRel(s.root, "review-attestations"), false)
	if err == nil {
		if _, err := s.files.Lstat(filepath.Join(dir, id+".json")); err == nil {
			return legacy, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	place, err := s.findKeyedAttestation(id)
	if err != nil {
		return "", err
	}
	if place != nil {
		return place.rel, nil
	}
	return legacy, nil
}

// KeyedReviewBundleRecords lists, in order, the project-relative paths of
// the bundle records kept by scope (spec pose-evidence-ledgers-keyed-by-scope
// R1).
func (s EvidenceLedger) KeyedReviewBundleRecords() ([]string, error) {
	index, err := s.keyedEvidence()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(index.Bundles))
	for _, b := range index.Bundles {
		out = append(out, path.Join(b.Rel, keyedBundleFile))
	}
	sort.Strings(out)
	return out, nil
}

// KeyedEvidenceGlob lists the files under every keyed bundle directory of
// root that match tail, a pattern relative to the bundle's directory (as
// "bundle.json" or "attestations/*.json"); a diagnostic that counts records
// reads both layouts with it.
func KeyedEvidenceGlob(root, tail string) []string {
	out := []string{}
	for kind, segments := range keyedEvidenceKinds {
		pattern := filepath.Join(root, filepath.FromSlash(KeyedEvidenceRoot), kind)
		for i := 0; i < segments; i++ {
			pattern = filepath.Join(pattern, "*")
		}
		matches, _ := filepath.Glob(filepath.Join(pattern, "rvb-*", filepath.FromSlash(tail)))
		out = append(out, matches...)
	}
	sort.Strings(out)
	return out
}

// keyedBundleIDs lists, in order, the ids of the bundles kept by scope.
func (s EvidenceLedger) keyedBundleIDs() ([]string, error) {
	index, err := s.keyedEvidence()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(index.Bundles))
	for id := range index.Bundles {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// keyedAttestationIDs lists, in order, the ids of the attestations kept
// with their bundles.
func (s EvidenceLedger) keyedAttestationIDs() ([]string, error) {
	index, err := s.keyedAttestations()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(index))
	for id := range index {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// keyedScanCache keeps, for one scan, what keyedMemo computed.
type keyedScanCache struct {
	mu     sync.Mutex
	values map[string]any
}

// withKeyedScan returns s keeping the keyed evidence indexes and the
// relocation journal it reads until the scan ends: a scan that resolves
// every review record's path outside an operation (the history check over a
// migration's thousands of moves) reads them once, not once per path.
func (s Store) withKeyedScan() Store {
	if s.keyedScan == nil {
		s.keyedScan = &keyedScanCache{values: map[string]any{}}
	}
	return s
}

// keyedMemo is memoizedLedgerRead, kept for the scan when s is one.
func keyedMemo[V any](s EvidenceLedger, key string, compute func() (V, error)) (V, bool, error) {
	if s.keyedScan == nil {
		return memoizedLedgerRead(s.files, key, compute)
	}
	// Computed outside the lock: one index is computed from another
	// (the runs from the bundles), and the lock is not reentrant.
	s.keyedScan.mu.Lock()
	kept, ok := s.keyedScan.values[key]
	s.keyedScan.mu.Unlock()
	if ok {
		return kept.(V), true, nil
	}
	v, err := compute()
	if err == nil {
		s.keyedScan.mu.Lock()
		s.keyedScan.values[key] = v
		s.keyedScan.mu.Unlock()
	}
	return v, false, err
}
