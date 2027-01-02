package pose

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// A reference pins its inputs for this publication only. Native checks use
// a fresh view even when the operation got its inputs from a read cache.
// Previews see their overlay and never flush the underlying filesystem.
type proofInputs []func() error

func (inputs proofInputs) verify() error {
	for _, check := range inputs {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (inputs proofInputs) bind(e PublishExpectation) PublishExpectation {
	if len(inputs) > 0 {
		e.proof = &proofPublication{verify: inputs.verify}
	}
	return e
}

func (inputs *proofInputs) pin(files Files, target string, want []byte) error {
	files = FilesOrNative(files)
	if files.Preview() == nil {
		files = NativeFiles()
	}
	info, err := files.Lstat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
		return fmt.Errorf("%s: %w", target, ErrInstanceFileChanged)
	}
	digest, size := digestHex(want), info.Size()
	if files.Preview() == nil {
		name := layoutPath(target)
		if err := syncProofInput(name, info); err != nil {
			return err
		}
		check := func() error {
			dir, err := os.OpenRoot(filepath.Dir(name))
			if err != nil {
				return err
			}
			defer dir.Close()
			got, err := streamPrior(dir, filepath.Base(name), info, io.Discard)
			if err != nil {
				return err
			}
			if got != digest {
				return fmt.Errorf("%s: %w", target, ErrInstanceFileChanged)
			}
			return nil
		}
		*inputs = append(*inputs, check)
		return check()
	}
	check := func() error {
		got, err := readBoundedRegularIn(files, target, size)
		if err != nil {
			return err
		}
		now, err := files.Lstat(target)
		if err != nil || !sameObservedFile(info, now) || digestHex(got) != digest {
			return fmt.Errorf("%s: %w", target, ErrInstanceFileChanged)
		}
		return nil
	}
	*inputs = append(*inputs, check)
	return check()
}

func syncProofInput(target string, info fs.FileInfo) error {
	dir, err := os.OpenRoot(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer dir.Close()
	f, opened, exists, err := OpenRegularIn(dir, filepath.Base(target), info.Size())
	if err != nil {
		return err
	}
	if !exists {
		return fs.ErrNotExist
	}
	defer f.Close()
	if !os.SameFile(info, opened) {
		return ErrInstanceFileChanged
	}
	if PublishSyncHook != nil {
		if err := PublishSyncHook("file", target); err != nil {
			return err
		}
	}
	if err := syncExistingProof(dir, filepath.Base(target), f, info); err != nil {
		return err
	}
	return syncHeldDir(dir, target)
}

// An existing seal may be the complete but unconfirmed result of a
// previous invocation. Do not reinterpret it against today's reports.
func confirmReviewArtifact(files Files, root, rel string) error {
	name := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := readBoundedRegularIn(files, name, maxReviewBundleBytes)
	if err != nil {
		return err
	}
	var inputs proofInputs
	return inputs.pin(files, name, raw)
}

func sealProofInputs(files Files, root string, evidence []ReviewBundleEvidence) (proofInputs, error) {
	var inputs proofInputs
	reports := map[string][]DeliveryValidationResult{}
	for _, ev := range evidence {
		if ev.Report == "" || derivedDesignEvidence(ev) {
			continue
		}
		rows, ok := reports[ev.Report]
		if !ok {
			file, err := ConfinedProjectPathIn(files, root, filepath.FromSlash(ResolveInstanceRef(root, ev.Report)))
			if err != nil {
				return nil, err
			}
			raw, err := readBoundedRegularIn(files, file, 64<<20)
			if err != nil {
				return nil, err
			}
			rows, err = ParseDeliveryValidationRunAt(root, raw, ev.Report)
			if err != nil {
				return nil, err
			}
			if err := inputs.pin(files, file, raw); err != nil {
				return nil, err
			}
			reports[ev.Report] = rows
		}
		matches := 0
		for _, r := range rows {
			if r.ID == ev.ID && r.Check == ev.Check && r.Module == ev.Module && r.EvidenceClass == ev.EvidenceClass && r.Outcome == ev.Outcome && r.GitHead == ev.GitHead && r.ProvenanceDigest == ev.ProvenanceDigest {
				matches++
			}
		}
		if matches != 1 {
			return nil, fmt.Errorf("validation evidence %s absent or ambiguous in %s", ev.ID, ev.Report)
		}
	}
	return inputs, nil
}

// pinRun binds a receipt or a signature to the persisted run and the
// transcript it names. Keyed and relocated evidence retain their own paths.
func (inputs *proofInputs) pinRun(ledger EvidenceLedger, run ReviewRun, proofID string) error {
	place := reviewRunPlaceOf(run)
	pin := func(rel string, limit int64) ([]byte, error) {
		file, err := ConfinedProjectPathIn(ledger.files, ledger.root, filepath.FromSlash(ResolveInstanceRef(ledger.root, rel)))
		if err != nil {
			return nil, err
		}
		raw, err := readBoundedRegularIn(ledger.files, file, limit)
		if err != nil {
			return nil, err
		}
		return raw, inputs.pin(ledger.files, file, raw)
	}
	raw, err := pin(place.Record, reviewLedgerMaxBytes)
	if err != nil {
		return err
	}
	var stored ReviewRun
	if err := DecodeStrictJSON(raw, &stored); err != nil || reviewRunCanonicalDigest(stored) != reviewRunCanonicalDigest(run) {
		return fmt.Errorf("run record changed: %s", run.RunID)
	}
	transcript := run.TranscriptPath
	if moved, err := ledger.ResolveRelocatedPath(transcript); err == nil {
		transcript = moved
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	raw, err = pin(transcript, reviewTranscriptMaxBytes)
	if err != nil || digestBytes(raw) != run.TranscriptDigest {
		return fmt.Errorf("run transcript changed: %s", run.RunID)
	}
	if run.EventsDigest != "" {
		raw, err = pin(place.Events, delegation.DelegationEventsMaxBytes)
		if err != nil || digestBytes(raw) != run.EventsDigest {
			return fmt.Errorf("run events changed: %s", run.RunID)
		}
	}
	if proofID == "" {
		return nil
	}
	rel, err := runProofPath(run, proofID)
	if err != nil {
		return err
	}
	raw, err = pin(rel, reviewLedgerMaxBytes)
	if err != nil {
		return err
	}
	var proof ReviewRunProof
	if err := DecodeStrictJSON(raw, &proof); err != nil || proof.ProofID != proofID {
		return fmt.Errorf("run proof changed: %s", proofID)
	}
	_, err = verifyRunProofCore(ledger.root, ledger.files, proof, run)
	return err
}

func conclusionInputs(root string, files Files, result ReviewConclusion) (proofInputs, error) {
	var inputs proofInputs
	if result.State != ReviewConclusionRecorded {
		return nil, nil
	}
	project := ProjectRead{Root: root, FS: files}
	ledger := Evidence(project)
	run, err := ReviewRuns(project).LoadProvenanceReviewRun(result.RunID)
	if err != nil {
		return nil, err
	}
	if err := inputs.pinRun(ledger, run, result.ProofID); err != nil {
		return nil, err
	}
	rel := result.Destination
	if result.Attestation != "" {
		att, err := ledger.LoadReviewAttestation(result.Attestation)
		if err != nil || att.Run == nil || att.Run.RunID != run.RunID || att.Run.ProofID != result.ProofID {
			return nil, ErrInstanceFileChanged
		}
		rel = att.Path
	}
	file, err := ConfinedProjectPathIn(files, root, filepath.FromSlash(ResolveInstanceRef(root, rel)))
	if err != nil {
		return nil, err
	}
	raw, err := readBoundedRegularIn(files, file, maxReviewBundleBytes)
	if err != nil {
		return nil, err
	}
	if err := inputs.pin(files, file, raw); err != nil {
		return nil, err
	}
	return inputs, nil
}
