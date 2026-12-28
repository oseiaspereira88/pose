package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// CheckpointResidue is an observation, never authority to erase a
// historical checkpoint. A later consumer must acquire its own lease and
// revalidate. A completed lifecycle alone does not prove terminal verification.
func (s Store) CheckpointResidue(ref string, observed CloseoutCheckpointRead) (string, string) {
	var candidate string
	state := "invalid"
	err := s.withGovernanceWriteGuard("closeout.checkpoint.inspect", func(g Store) error {
		read := g.inspectCloseoutCheckpoint(ref, true)
		if read.State == CheckpointAbsent {
			state = CheckpointAbsent
			return nil
		}
		if read.State != CheckpointValid || !sameCheckpoint(observed, *read.Checkpoint) || !g.checkpointReferencesMatch(*read.Checkpoint) {
			return nil
		}
		plan, err := g.PlanCloseout(ref)
		if err != nil {
			return err
		}
		if !sameCheckpoint(g.inspectCloseoutCheckpoint(ref, true), *read.Checkpoint) || !g.checkpointReferencesMatch(*read.Checkpoint) {
			return nil
		}
		if plan.LifecycleDone && plan.Terminal && plan.Verification != nil && plan.Verification.Terminal {
			state = "terminal"
			// A planner can reconcile the observation without receiving any
			// private paths or error messages. It must still prove closure.
			candidate = storageDigest([]string{"checkpoint/v1", ref, plan.Digest, storageDigest(read.Checkpoint)})
		} else if !plan.LifecycleDone {
			sp, err := g.GetSpec(strings.TrimPrefix(ref, "spec:"))
			if err != nil {
				return err
			}
			if sp.Status == "in-progress" {
				state = "resumable"
			}
		}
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

func sameCheckpoint(read CloseoutCheckpointRead, expected CloseoutCheckpoint) bool {
	if read.State != CheckpointValid || read.Checkpoint == nil {
		return false
	}
	a, err := json.Marshal(read.Checkpoint)
	b, other := json.Marshal(expected)
	return err == nil && other == nil && bytes.Equal(a, b)
}

func (s Store) checkpointReferencesMatch(cp CloseoutCheckpoint) bool {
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
			dir, err := OpenInstanceDir(s.Root, filepath.Dir(name), false)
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
func (s Store) ClearOwnedCloseoutCheckpoint(expected CloseoutCheckpoint) error {
	return s.withGovernanceWriteGuard("closeout.checkpoint.clear", func(g Store) error {
		read := g.inspectCloseoutCheckpoint(expected.Scope, true)
		if read.State == CheckpointAbsent {
			return nil
		}
		if !sameCheckpoint(read, expected) || !g.checkpointReferencesMatch(expected) {
			return fmt.Errorf("checkpoint ownership or references changed")
		}
		plan, err := g.PlanCloseout(expected.Scope)
		if err != nil {
			return err
		}
		if !plan.LifecycleDone || !plan.Terminal || plan.Verification == nil || !plan.Verification.Terminal {
			return errors.New("terminal verification required")
		}
		if !g.checkpointReferencesMatch(expected) || !sameCheckpoint(g.inspectCloseoutCheckpoint(expected.Scope, true), expected) {
			return ErrInstanceFileChanged
		}
		return g.clearCloseoutCheckpoint(expected.Scope)
	})
}
