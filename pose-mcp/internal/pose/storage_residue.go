package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CheckpointResidue is an observation, never authority to erase a
// historical checkpoint. A later consumer must acquire its own lease and
// revalidate. A completed lifecycle alone does not prove terminal verification.
func (s CheckpointService) CheckpointResidue(ref string, observed CloseoutCheckpointRead) (string, string) {
	var candidate string
	state := "invalid"
	err := s.guard("closeout.checkpoint.inspect", func(g CheckpointService) error {
		state, candidate = g.observeCheckpoint(ref, observed)
		return nil
	})
	if errors.Is(err, ErrGovernanceWriteGuardBusy) {
		return "in-use", ""
	}
	if err != nil {
		return "invalid", ""
	}
	return state, candidate
}

// observeCheckpoint never acquires a write lease. A dry run may use this
// observation for retention only, never for authorization.
func (g CheckpointService) observeCheckpoint(ref string, observed CloseoutCheckpointRead) (string, string) {
	read := inspectCloseoutCheckpoint(g.root, ref, true)
	if read.State == CheckpointAbsent {
		return CheckpointAbsent, ""
	}
	if read.State != CheckpointValid || !sameCheckpoint(observed, *read.Checkpoint) || !checkpointReferencesMatch(g.root, *read.Checkpoint) {
		return "invalid", ""
	}
	plan, err := g.plan(ref)
	if err != nil {
		return "invalid", ""
	}
	if !sameCheckpoint(inspectCloseoutCheckpoint(g.root, ref, true), *read.Checkpoint) || !checkpointReferencesMatch(g.root, *read.Checkpoint) {
		return "invalid", ""
	}
	if plan.LifecycleDone && plan.Terminal && plan.Verification != nil && plan.Verification.Terminal {
		// A planner can reconcile the observation without receiving any
		// private paths or error messages. It must still prove closure.
		return "terminal", storageDigest([]string{"checkpoint/v1", ref, plan.Digest, storageDigest(read.Checkpoint)})
	}
	if !plan.LifecycleDone {
		sp, err := g.spec(strings.TrimPrefix(ref, "spec:"))
		if err != nil {
			return "invalid", ""
		}
		if sp.Status == "in-progress" {
			return "resumable", ""
		}
	}
	return "invalid", ""
}

func sameCheckpoint(read CloseoutCheckpointRead, expected CloseoutCheckpoint) bool {
	if read.State != CheckpointValid || read.Checkpoint == nil {
		return false
	}
	a, err := json.Marshal(read.Checkpoint)
	b, other := json.Marshal(expected)
	return err == nil && other == nil && bytes.Equal(a, b)
}

func checkpointReferencesMatch(projectRoot string, cp CloseoutCheckpoint) bool {
	for _, name := range cp.Attestations {
		if cp.AttestationDigests[name] == "" {
			return false
		}
	}
	remaining := int64(closeoutRecordMaxBytes)
	for kind, records := range []map[string]string{cp.AttestationDigests, cp.BundleDigests, cp.OutputDigests} {
		for rel, want := range records {
			name := filepath.FromSlash(rel)
			if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != rel {
				return false
			}
			dir, err := OpenInstanceDir(projectRoot, filepath.Dir(name), false)
			if err != nil {
				return false
			}
			raw, _, exists, err := ReadRegularIn(dir, filepath.Base(name), remaining)
			dir.Close()
			if err != nil {
				return false
			}
			remaining -= int64(len(raw))
			if kind == 2 && !exists && want == "absent" {
				continue
			}
			digest := sha256Prefixed(raw)
			if kind == 2 {
				digest = strings.TrimPrefix(digest, "sha256:")
			}
			if !exists || want != digest {
				return false
			}
		}
	}
	return true
}

// ClearOwnedCloseoutCheckpoint compares the complete progress record, not just
// its scope. The caller supplies the record it resumed or last published.
func (s CheckpointService) ClearOwnedCloseoutCheckpoint(expected CloseoutCheckpoint) error {
	return clearOwnedCheckpointChecked(s, expected, nil)
}

func clearOwnedCheckpointChecked(s CheckpointService, expected CloseoutCheckpoint, check func() error) error {
	return s.guard("closeout.checkpoint.clear", func(g CheckpointService) error {
		read := inspectCloseoutCheckpoint(g.root, expected.Scope, true)
		if read.State == CheckpointAbsent {
			return nil
		}
		if !sameCheckpoint(read, expected) || !checkpointReferencesMatch(g.root, expected) {
			return fmt.Errorf("checkpoint ownership or references changed")
		}
		// Hold the original object through terminal verification. Comparing
		// decoded records alone cannot distinguish an identical replacement.
		name := closeoutCheckpointPath(g.root, expected.Scope)
		dir, err := OpenInstanceDir(g.root, InstanceRel(g.root, closeoutCheckpointDir), false)
		if err != nil {
			return ErrInstanceFileChanged
		}
		defer dir.Close()
		held, original, ok, err := OpenRegularIn(dir, filepath.Base(name), maxCloseoutCheckpointBytes)
		if err != nil || !ok {
			return ErrInstanceFileChanged
		}
		defer held.Close()
		if !ExclusiveResidueFile(held) {
			return ErrInstanceFileChanged
		}
		plan, err := g.plan(expected.Scope)
		if err != nil {
			return err
		}
		if !plan.LifecycleDone || !plan.Terminal || plan.Verification == nil || !plan.Verification.Terminal {
			return errors.New("terminal verification required")
		}
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		}
		if !checkpointReferencesMatch(g.root, expected) || !sameCheckpoint(inspectCloseoutCheckpoint(g.root, expected.Scope, true), expected) {
			return ErrInstanceFileChanged
		}
		current, err := os.Lstat(name)
		if err != nil || !os.SameFile(original, current) || !ExclusiveResidueFile(held) {
			return ErrInstanceFileChanged
		}
		return clearCloseoutCheckpoint(g.root, g.files, expected.Scope)
	})
}

// PublishCleanupDiagnostic replaces the one bounded record. A delayed
// completion may only replace its own start, never another operation.
func PublishCleanupDiagnostic(cache *os.Root, data, started []byte) error {
	return publishResidueDiagnostic(cache, "storage-cleanup-last.json", data, started, 16<<10)
}

func publishResidueDiagnostic(cache *os.Root, name string, data, expected []byte, limit int) error {
	if len(data) > limit {
		return ErrInstanceFileChanged
	}
	f, info, ok, err := OpenRegularIn(cache, name, int64(limit))
	if err != nil {
		return err
	}
	var prior []byte
	if ok {
		defer f.Close()
		if !ExclusiveResidueFile(f) || info.Mode().Perm()&0077 != 0 {
			return ErrInstanceFileChanged
		}
		prior, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
		if err != nil || int64(len(prior)) != info.Size() || !json.Valid(prior) {
			return ErrInstanceFileChanged
		}
	}
	if expected != nil && (!ok || !bytes.Equal(expected, prior)) {
		return ErrInstanceFileChanged
	}
	return PublishInExpecting(cache, name, data, 0600, ExpectBytes(prior, ok))
}
