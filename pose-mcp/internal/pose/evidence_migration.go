package pose

// The keyed migration (spec pose-evidence-ledgers-keyed-by-scope R4): the
// records of the review ledgers move into the directory of their bundle, by
// the keyed rule, and the relocation journal records one keyed entry per
// ledger directory. A record whose bundle is not known stays where it is.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// EvidenceMove is one record's move.
type EvidenceMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// EvidencePlan is what the keyed migration moves, leaves and records.
type EvidencePlan struct {
	SchemaVersion int            `json:"schema_version"`
	Moves         []EvidenceMove `json:"moves"`
	// Unplaced are records whose bundle is not known: they stay where they
	// are, read as before.
	Unplaced []string `json:"unplaced"`
	// Conflicts are destinations that already hold other bytes.
	Conflicts []string `json:"conflicts"`
	// Ledgers are the ledger directories, as layout-1 names, whose move the
	// journal records.
	Ledgers []string `json:"ledgers"`
	Digest  string   `json:"digest"`
}

const evidencePlanSchema = 1

// evidenceLedgers are the ledger directories the keyed migration empties.
var evidenceLedgers = []string{"review-bundles", "review-attestations", "review-runs", "review-run-ledger", "review-run-proofs", "review-conclusions"}

// evidenceCheckpointRel is where an applied plan is kept until it is done.
func (s EvidenceLedger) evidenceCheckpointRel() string {
	return InstanceRel(s.root, "migrations/evidence-keyed.json")
}

// PlanEvidenceMigration previews the keyed migration of a layout-2 instance.
func (s EvidenceLedger) PlanEvidenceMigration() (EvidencePlan, error) {
	if s.keyedScan == nil {
		s.keyedScan = &keyedScanCache{values: map[string]any{}}
	}
	if InstanceLayoutVersion(s.root) != LayoutVersion2 {
		return EvidencePlan{}, fmt.Errorf("pose: review evidence is kept by bundle in layout 2; migrate the layout first (pose migrate layout)")
	}
	plan := EvidencePlan{SchemaVersion: evidencePlanSchema, Moves: []EvidenceMove{}, Unplaced: []string{}, Conflicts: []string{}, Ledgers: []string{}}
	bundles := map[string]string{} // bundle id -> keyed directory
	index, err := s.keyedEvidence()
	if err != nil {
		return EvidencePlan{}, err
	}
	for id, b := range index.Bundles {
		bundles[id] = b.Rel
	}
	runBundles := map[string]string{} // run id -> bundle id
	add := func(from, to string) {
		plan.Moves = append(plan.Moves, EvidenceMove{From: from, To: to})
	}
	// Bundles first: every other record is placed by its bundle.
	bundleFiles, err := s.evidenceLedgerFiles("review-bundles", false)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range bundleFiles {
		id := strings.TrimSuffix(path.Base(rel), ".json")
		bundle, err := s.loadReviewBundleFile(id, InstancePath(s.root, rel), rel)
		if err != nil {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		dir, err := EvidenceBundleRel(bundle.Payload.Scope.Ref, id)
		if err != nil {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		bundles[id] = dir
		add(rel, path.Join(dir, keyedBundleFile))
	}
	header := func(rel string) (map[string]any, bool) {
		raw, err := readBoundedRegular(InstancePath(s.root, rel), reviewLedgerMaxBytes)
		if err != nil {
			return nil, false
		}
		var h map[string]any
		if json.Unmarshal(raw, &h) != nil {
			return nil, false
		}
		return h, true
	}
	field := func(h map[string]any, name string) string {
		v, _ := h[name].(string)
		return v
	}
	attestations, err := s.evidenceLedgerFiles("review-attestations", false)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range attestations {
		h, ok := header(rel)
		dir := bundles[field(h, "bundle_id")]
		if !ok || dir == "" || !validReviewAttestationID(strings.TrimSuffix(path.Base(rel), ".json")) {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		add(rel, path.Join(dir, keyedAttestationsSubdir, path.Base(rel)))
	}
	runFiles, err := s.evidenceLedgerFiles("review-runs", false)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range runFiles {
		if strings.HasSuffix(rel, ".json") {
			if h, ok := header(rel); ok && bundles[field(h, "bundle_id")] != "" && field(h, "run_id")+".json" == path.Base(rel) {
				runBundles[field(h, "run_id")] = field(h, "bundle_id")
			}
		}
	}
	runPlace := func(runID string) (reviewRunPlace, bool) {
		bundleID, ok := runBundles[runID]
		if !ok || !validReviewRunID(runID) {
			return reviewRunPlace{}, false
		}
		return keyedReviewRunPlace(bundles[bundleID], runID), true
	}
	for _, rel := range runFiles {
		runID, suffix, _ := strings.Cut(path.Base(rel), ".")
		place, ok := runPlace(runID)
		var to string
		switch suffix {
		case "json":
			to = place.Record
		case "transcript":
			to = place.Transcript
		case "events.ndjson":
			to = place.Events
		}
		if !ok || to == "" {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		add(rel, to)
	}
	witnesses, err := s.evidenceLedgerFiles("review-run-ledger", false)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range witnesses {
		place, ok := runPlace(strings.TrimSuffix(path.Base(rel), ".json"))
		if !ok || !strings.HasSuffix(rel, ".json") {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		add(rel, place.Witness)
	}
	proofs, err := s.evidenceLedgerFiles("review-run-proofs", true)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range proofs {
		place, ok := runPlace(path.Base(path.Dir(rel)))
		name := path.Base(rel)
		if !ok || !strings.HasPrefix(name, "rrp-") || !strings.HasSuffix(name, ".json") {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		add(rel, path.Join(place.Proofs, name))
	}
	conclusions, err := s.evidenceLedgerFiles("review-conclusions", false)
	if err != nil {
		return EvidencePlan{}, err
	}
	for _, rel := range conclusions {
		runID := strings.TrimSuffix(path.Base(rel), ".json")
		h, ok := header(rel)
		place, placed := runPlace(runID)
		if !ok || !placed || field(h, "run_id") != runID || field(h, "bundle_id") != runBundles[runID] {
			plan.Unplaced = append(plan.Unplaced, rel)
			continue
		}
		add(rel, place.Conclusion)
	}
	for _, move := range plan.Moves {
		if raw, err := os.ReadFile(InstancePath(s.root, move.To)); err == nil {
			if from, ferr := os.ReadFile(InstancePath(s.root, move.From)); ferr != nil || !bytes.Equal(raw, from) {
				plan.Conflicts = append(plan.Conflicts, move.To)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return EvidencePlan{}, err
		}
	}
	for _, v1 := range evidenceLedgers {
		if _, err := os.Lstat(InstancePath(s.root, v1)); err == nil {
			plan.Ledgers = append(plan.Ledgers, v1)
		}
	}
	sort.Slice(plan.Moves, func(i, j int) bool { return plan.Moves[i].From < plan.Moves[j].From })
	sort.Strings(plan.Unplaced)
	sort.Strings(plan.Conflicts)
	plan.Digest = evidencePlanDigest(plan)
	return plan, nil
}

func evidencePlanDigest(plan EvidencePlan) string {
	plan.Digest = ""
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// evidenceLedgerFiles lists the record files of a ledger directory, as
// project-relative paths in the instance's spelling; nested lists one level
// of subdirectories (the proofs, one directory per run). A link or a
// directory where a record belongs is unplaced by the caller.
func (s EvidenceLedger) evidenceLedgerFiles(v1 string, nested bool) ([]string, error) {
	base := InstanceRel(s.root, v1)
	entries, err := os.ReadDir(InstancePath(s.root, v1))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		rel := path.Join(base, e.Name())
		if nested && e.IsDir() {
			inner, err := os.ReadDir(InstancePath(s.root, path.Join(v1, e.Name())))
			if err != nil {
				return nil, err
			}
			for _, f := range inner {
				if !strings.HasPrefix(f.Name(), ".") {
					out = append(out, path.Join(rel, f.Name()))
				}
			}
			continue
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

// PendingEvidenceMigration is the digest of an interrupted keyed migration.
func (s EvidenceLedger) PendingEvidenceMigration() (string, error) {
	raw, err := readBoundedRegular(InstancePath(s.root, s.evidenceCheckpointRel()), 64<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var plan EvidencePlan
	if err := json.Unmarshal(raw, &plan); err != nil || plan.Digest != evidencePlanDigest(plan) {
		return "", fmt.Errorf("pose: the keyed migration checkpoint %s is not a plan", s.evidenceCheckpointRel())
	}
	return plan.Digest, nil
}

// ApplyEvidenceMigration applies the plan with digest: the one the preview
// gave, or the interrupted one its checkpoint keeps, which it resumes.
func (s EvidenceLedger) ApplyEvidenceMigration(digest string) (EvidencePlan, error) {
	checkpoint := InstancePath(s.root, s.evidenceCheckpointRel())
	var plan EvidencePlan
	if raw, err := readBoundedRegular(checkpoint, 64<<20); err == nil {
		if err := json.Unmarshal(raw, &plan); err != nil || plan.Digest != evidencePlanDigest(plan) {
			return EvidencePlan{}, fmt.Errorf("pose: the keyed migration checkpoint %s is not a plan", s.evidenceCheckpointRel())
		}
		if plan.Digest != digest {
			return EvidencePlan{}, fmt.Errorf("pose: an interrupted keyed migration (plan %s) is pending; resume it with that digest", plan.Digest)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return EvidencePlan{}, err
	} else {
		if plan, err = s.PlanEvidenceMigration(); err != nil {
			return EvidencePlan{}, err
		}
		if plan.Digest != digest {
			return EvidencePlan{}, fmt.Errorf("pose: the plan is now %s, not %s; preview again", plan.Digest, digest)
		}
		if len(plan.Conflicts) > 0 {
			return EvidencePlan{}, fmt.Errorf("pose: %d destination(s) hold other bytes (%s); resolve them and preview again", len(plan.Conflicts), plan.Conflicts[0])
		}
		if recordable, err := RelocationRecordable(s.root); err != nil {
			return EvidencePlan{}, err
		} else if !recordable && len(plan.Moves) > 0 {
			return EvidencePlan{}, fmt.Errorf("pose: the keyed migration records its moves against a commit; commit first")
		}
		raw, _ := json.MarshalIndent(plan, "", "  ")
		if err := os.MkdirAll(filepath.Dir(checkpoint), 0o755); err != nil {
			return EvidencePlan{}, err
		}
		if err := PublishFile(checkpoint, append(raw, '\n'), 0o644, PublishAuthoritative, PublishExpectation{Mode: ExpectAbsent}); err != nil {
			return EvidencePlan{}, err
		}
	}
	for i, move := range plan.Moves {
		if evidenceBeforeMove != nil {
			evidenceBeforeMove(i, move)
		}
		if err := s.applyEvidenceMove(move); err != nil {
			return plan, err
		}
	}
	// Recording a move the journal holds returns its entry unchanged: a
	// resumed apply records each ledger once.
	for _, v1 := range plan.Ledgers {
		if _, err := s.recordKeyedRelocation(InstanceRel(s.root, v1), keyedEvidenceOperation); err != nil {
			return plan, err
		}
	}
	// A ledger directory the migration emptied goes; one that keeps an
	// unplaced record stays, read as before.
	for _, v1 := range evidenceLedgers {
		dir := InstancePath(s.root, v1)
		if v1 == "review-run-proofs" {
			if entries, err := os.ReadDir(dir); err == nil {
				for _, e := range entries {
					if e.IsDir() {
						_ = os.Remove(filepath.Join(dir, e.Name()))
					}
				}
			}
		}
		_ = os.Remove(dir)
	}
	ForgetInstanceLayoutVersion(s.root)
	if err := os.Remove(checkpoint); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return plan, err
	}
	return plan, nil
}

// evidenceBeforeMove lets a test interrupt an apply between its moves.
var evidenceBeforeMove func(int, EvidenceMove)

// applyEvidenceMove moves one record, or finds it moved: a resumed apply
// skips what is done and stops on a destination that holds other bytes.
func (s EvidenceLedger) applyEvidenceMove(move EvidenceMove) error {
	from, to := InstancePath(s.root, move.From), InstancePath(s.root, move.To)
	fromInfo, fromErr := os.Lstat(from)
	_, toErr := os.Lstat(to)
	switch {
	case errors.Is(fromErr, fs.ErrNotExist) && toErr == nil:
		return nil
	case errors.Is(fromErr, fs.ErrNotExist):
		return fmt.Errorf("pose: %s is gone and %s does not hold it", move.From, move.To)
	case fromErr != nil:
		return fromErr
	case !fromInfo.Mode().IsRegular():
		return fmt.Errorf("pose: %s is not a regular file", move.From)
	case toErr == nil:
		a, aerr := os.ReadFile(from)
		b, berr := os.ReadFile(to)
		if aerr != nil || berr != nil || !bytes.Equal(a, b) {
			return fmt.Errorf("pose: %s already holds other bytes than %s", move.To, move.From)
		}
		return os.Remove(from)
	case !errors.Is(toErr, fs.ErrNotExist):
		return toErr
	}
	if _, err := ensureReviewArtifactDirIn(NativeFiles(), s.root, path.Dir(move.To), true); err != nil {
		return err
	}
	return os.Rename(from, to)
}

// EvidenceMigrationJournalFiles lists the project-relative paths of the
// keyed journal entries that record plan's ledgers: the files a structural
// commit of the migration carries beside its moves.
func (s EvidenceLedger) EvidenceMigrationJournalFiles(plan EvidencePlan) ([]string, error) {
	entries, err := s.ReadRelocations()
	if err != nil {
		return nil, err
	}
	ledgers := map[string]bool{}
	for _, v1 := range plan.Ledgers {
		for _, spelling := range InstanceSpellings(v1) {
			ledgers[spelling] = true
		}
	}
	dir := strings.TrimSuffix(InstanceRel(s.root, "relocations"), "/")
	out := []string{}
	for _, entry := range entries {
		if entry.Kind == RelocationKeyedKind && ledgers[entry.From] {
			out = append(out, dir+"/"+relocationEntryName(entry))
		}
	}
	sort.Strings(out)
	return out, nil
}
