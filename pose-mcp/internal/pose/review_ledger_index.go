package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ledger-selection/v1. These are ceilings on derived collections, never
// permission to read past an enclosing operation's allowance.
var errLedgerSelectionLimit = errors.New("pose: review ledger coverage unavailable: selection budget exceeded")

type ledgerSelectionBudget struct{ records, input, text int }

func selectionBudget(view *reviewOperationView) ledgerSelectionBudget {
	b := ledgerSelectionBudget{catalogueRecords, catalogueInput, catalogueMetadata}
	if v := view; v != nil {
		b.records = min(b.records, v.maxRecords)
		b.input = min(b.input, v.maxInputBytes)
		b.text = min(b.text, v.maxRetainedText)
	}
	return b
}

func (b *ledgerSelectionBudget) take(n, input, text int) bool {
	if n > b.records || input > b.input || text > b.text {
		return false
	}
	b.records -= n
	b.input -= input
	b.text -= text
	return true
}

// Only IDs and unskippable losses survive capture. The directory and file
// reads belong to the same producer's audited view as the canonical load.
type attestationSelection struct {
	ids    map[string][]string
	losses []SourceLoss
}

func (s EvidenceLedger) selectLegacyAttestations(dir string) (attestationSelection, error) {
	index, _, err := memoizedLedgerRead(s.files, "attestation-selection\x00"+filepath.Clean(dir), func() (attestationSelection, error) {
		entries, err := s.files.ReadDir(dir)
		if os.IsNotExist(err) {
			return attestationSelection{}, nil
		}
		if err != nil {
			return attestationSelection{}, err
		}
		// SourceLoss retains the original ledger spelling even on a migrated tree.
		rel := LayoutV1Path(InstanceRel(s.root, "review-attestations"))
		return captureAttestationSelection(s.files, dir, rel, entries, s.budget)
	})
	return index, err
}

func captureAttestationSelection(files Files, dir, rel string, entries []os.DirEntry, budget ledgerSelectionBudget) (attestationSelection, error) {
	index := attestationSelection{ids: map[string][]string{}}
	for _, entry := range entries {
		name := entry.Name()
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || entry.IsDir() {
			continue
		}
		if !budget.take(1, 0, len(name)) {
			return attestationSelection{}, errLedgerSelectionLimit
		}
		file := filepath.Join(dir, name)
		info, err := files.Lstat(file)
		var raw []byte
		switch {
		case err != nil:
			// Keep the read loss for every filter.
		case !info.Mode().IsRegular():
			err = errors.New("the record is not a regular file")
		case info.Size() > int64(budget.input):
			return attestationSelection{}, errLedgerSelectionLimit
		default:
			raw, err = files.ReadFile(file)
		}
		if !budget.take(0, len(raw), 0) {
			return attestationSelection{}, errLedgerSelectionLimit
		}
		owner, loss := attestationOwner(raw, err, rel+"/"+name)
		if loss != nil {
			if !budget.take(0, 0, ledgerLossBytes(*loss)) {
				return attestationSelection{}, errLedgerSelectionLimit
			}
			index.losses = append(index.losses, *loss)
			continue
		}
		if !budget.take(0, 0, len(owner)) {
			return attestationSelection{}, errLedgerSelectionLimit
		}
		index.ids[owner] = append(index.ids[owner], id)
	}
	return index, nil
}

// A missing or ambiguous owner cannot prove a record belongs elsewhere.
// Preserve the loss even for an empty selection.
func attestationOwner(raw []byte, readErr error, artifact string) (string, *SourceLoss) {
	loss := SourceLoss{Producer: "review-attestations", Artifact: artifact}
	if readErr != nil {
		loss.Kind, loss.Detail = LossReadError, readErr.Error()
		return "", &loss
	}
	var header struct {
		BundleID string `json:"bundle_id"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		loss.Kind, loss.Detail = LossParseError, "the record is not valid JSON"
		loss = attributeLoss(loss, raw, "bundle_id")
		return "", &loss
	}
	if _, _, ambiguous := sniffJSONString(raw, "bundle_id"); ambiguous {
		loss.Kind, loss.Detail = LossInvalid, "the record names its bundle more than once"
		return "", &loss
	}
	if header.BundleID == "" {
		loss.Kind, loss.Detail = LossParseError, "the record names no bundle"
		return "", &loss
	}
	return header.BundleID, nil
}

func (b *ledgerSelectionBudget) takeLosses(losses []SourceLoss) bool {
	for _, loss := range losses {
		if !b.take(1, 0, ledgerLossBytes(loss)) {
			return false
		}
	}
	return true
}

func ledgerLossBytes(loss SourceLoss) int {
	return len(loss.Producer) + len(loss.Artifact) + len(loss.Scope) + len(loss.AttributedBy) + len(loss.Kind) + len(loss.Detail) + len(loss.At) + len(loss.ID)
}
