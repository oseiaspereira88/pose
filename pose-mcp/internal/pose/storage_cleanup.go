package pose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"
)

// CleanupPlan selects one document or selects a checkpoint. A move retains every
// byte. Evidence, unknown files and private state are never purge targets.
type CleanupPlan struct {
	Schema     int          `json:"schema_version"`
	Project    string       `json:"project_id"`
	Revision   string       `json:"revision"`
	Day        string       `json:"utc_day"`
	Policy     string       `json:"policy_digest"`
	References string       `json:"references_digest"`
	Selection  string       `json:"selection,omitempty"`
	Complete   bool         `json:"complete"`
	Class      StorageClass `json:"class"`
	Action     string       `json:"action"`
	Reason     string       `json:"reason"`
	Bytes      int64        `json:"logical_bytes"`
	Recovered  int64        `json:"net_recovered_bytes"`
	Object     string       `json:"object_digest,omitempty"`
	Digest     string       `json:"plan_digest"`
}

func PlanStorageCleanup(ctx context.Context, root, selection string, now time.Time) (CleanupPlan, error) {
	base, err := observeCleanup(ctx, root, now)
	if err != nil {
		return CleanupPlan{}, err
	}
	if selection == "" {
		p := base.plan
		p.finish(root, "")
		return p, nil
	}
	if path.Dir(selection) == InstanceRel(root, closeoutCheckpointDir) {
		return base.checkpoint(root, selection)
	}
	if path.Dir(selection) == InstanceRel(root, "cache") {
		return base.cache(root, selection)
	}
	return base.document(ctx, root, selection, now)
}

func (p CleanupPlan) checkpointSlotAvailable(root string) bool {
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	defer cache.Close()
	if _, err := cache.Lstat(checkpointSlot); os.IsNotExist(err) {
		return true
	}
	q, err := readCheckpointSlot(cache)
	return err == nil && q.matches(p)
}

// A preview must not create even a lock directory. The candidate binds the
// terminal observation, but only a producer holding its lease can remove it.
func (p *CleanupPlan) previewCheckpoint(root string) (string, error) {
	name := path.Base(p.Selection)
	slug := strings.TrimSuffix(strings.TrimPrefix(name, "spec-"), ".json")
	if ValidateSlug(slug) != nil || name != "spec-"+slug+".json" || path.Clean(p.Selection) != p.Selection {
		return "", errors.New("invalid checkpoint selection")
	}
	s := ProjectRead{Root: root}
	ref := "spec:" + slug
	observed := inspectCloseoutCheckpoint(s.Root, ref, true)
	if observed.State == CheckpointAbsent && observed.Path == p.Selection {
		p.Class, p.Bytes, p.Reason = StorageOperational, 0, "checkpoint-absent"
		return "", nil
	}
	if observed.State != CheckpointValid || observed.Path != p.Selection {
		return "", errors.New("checkpoint unavailable or unowned")
	}
	dir, err := OpenInstanceDir(root, path.Dir(p.Selection), false)
	if err != nil {
		return "", errors.New("checkpoint directory unavailable")
	}
	defer dir.Close()
	raw, info, exists, err := ReadRegularIn(dir, name, maxCloseoutCheckpointBytes)
	if err != nil || !exists {
		return "", errors.New("checkpoint unavailable")
	}
	p.Class, p.Bytes = StorageOperational, info.Size()
	state, candidate := Checkpoints(s).observeCheckpoint(ref, observed)
	switch state {
	case "terminal":
		if fileIdentity(info) == "" {
			return "", errors.New("checkpoint identity unavailable")
		}
		p.Action, p.Reason, p.Object = "quarantine", "terminal-checkpoint", candidate
	case "resumable":
		p.Reason = "resumable-checkpoint"
	default:
		p.Action, p.Reason = "block", "unverified-checkpoint"
	}
	return storageDigest([]string{fileIdentity(info), sha256Prefixed(raw)}), nil
}

// Keep one private recovery record. An occupied slot is never overwritten.
// Its exact bytes permit a retry after publication but before removal.
const checkpointSlot = "storage-checkpoint-quarantine.json"

type checkpointQuarantine struct {
	Plan     CleanupPlan `json:"plan"`
	Identity string      `json:"identity"`
	Data     []byte      `json:"data"`
}

// Across midnight require a new preview digest. Only the day may change.
func (q checkpointQuarantine) matches(p CleanupPlan) bool {
	if q.Plan.Day > p.Day {
		return false
	}
	q.Plan.Day = p.Day
	q.Plan.Digest = ""
	binding := storageDigest([]string{q.Identity, sha256Prefixed(q.Data)})
	q.Plan.Digest = storageDigest([]any{"storage-cleanup/v1", q.Plan, binding})
	return q.Plan == p
}

func (q checkpointQuarantine) valid() bool {
	plan := q.Plan
	digest := plan.Digest
	plan.Digest = ""
	binding := storageDigest([]string{q.Identity, sha256Prefixed(q.Data)})
	return plan.Action == "quarantine" && q.Identity != "" && len(q.Data) > 0 && int64(len(q.Data)) == plan.Bytes &&
		storageDigest([]any{"storage-cleanup/v1", plan, binding}) == digest
}

func readCheckpointSlot(cache *os.Root) (checkpointQuarantine, error) {
	var q checkpointQuarantine
	f, info, ok, err := OpenRegularIn(cache, checkpointSlot, 2*maxCloseoutCheckpointBytes)
	if err != nil || !ok {
		return q, ErrInstanceFileChanged
	}
	defer f.Close()
	if info.Mode().Perm()&0077 != 0 || !ExclusiveResidueFile(f) {
		return q, ErrInstanceFileChanged
	}
	data, current, exists, err := ReadRegularIn(cache, checkpointSlot, 2*maxCloseoutCheckpointBytes)
	if err != nil || !exists || !os.SameFile(info, current) || rejectDuplicateJSONKeys(data, false, true) != nil || strictJSONBytes(data, &q) != nil || !q.valid() {
		return q, ErrInstanceFileChanged
	}
	return q, nil
}

// RecoverStorageCheckpoint requires the digest of the explicit selection.
// The producer's own terminal check runs under the same lease as the plan.
func RecoverStorageCheckpoint(ctx context.Context, s ProjectRead, selection, digest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return guardedService(s, Checkpoints)("storage.checkpoint.recover", func(g CheckpointService) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		preview := func() (CleanupPlan, error) {
			return PlanStorageCleanup(ctx, g.root, selection, engineEffects().Now())
		}
		p, err := preview()
		if err != nil || !p.Complete || p.Class != StorageOperational || digest == "" {
			return ErrInstanceFileChanged
		}
		if p.Action == "keep" && p.Reason == "checkpoint-absent" {
			// Rebuild the pre-removal census, including current project,
			// policy, revision and terminal state, before acknowledging replay.
			_, q, err := checkpointRestore(ctx, g.root, selection, engineEffects().Now())
			if err != nil || q.Plan.Digest != digest {
				return ErrInstanceFileChanged
			}
			return nil
		}
		if p.Action != "quarantine" || p.Digest != digest {
			return ErrInstanceFileChanged
		}
		name := path.Base(selection)
		ref := "spec:" + strings.TrimSuffix(strings.TrimPrefix(name, "spec-"), ".json")
		read := inspectCloseoutCheckpoint(g.root, ref, true)
		if read.State != CheckpointValid || read.Path != selection {
			return ErrInstanceFileChanged
		}
		dir, err := OpenInstanceDir(g.root, path.Dir(selection), false)
		if err != nil {
			return err
		}
		defer dir.Close()
		raw, info, exists, err := ReadRegularIn(dir, name, maxCloseoutCheckpointBytes)
		if err != nil || !exists {
			return ErrInstanceFileChanged
		}
		q := checkpointQuarantine{p, fileIdentity(info), raw}
		if !q.valid() {
			return ErrInstanceFileChanged
		}
		record, err := json.Marshal(q)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		_, cache, err := OpenInstanceCache(g.root)
		if err != nil {
			return err
		}
		defer cache.Close()
		if _, err := cache.Lstat(checkpointSlot); os.IsNotExist(err) {
			if err := PublishInExpecting(cache, checkpointSlot, record, 0600, ExpectBytes(nil, false)); err != nil {
				return err
			}
		}
		if err := refreshCheckpointSlot(cache, p, record); err != nil {
			return err
		}
		if err := syncRootDir(cache); err != nil {
			return err
		}
		return clearOwnedCheckpointChecked(g, *read.Checkpoint, func() error {
			current, err := preview()
			if err != nil || current != p {
				return ErrInstanceFileChanged
			}
			live, err := OpenInstanceDir(g.root, InstanceRel(g.root, "cache"), false)
			if err != nil {
				return err
			}
			defer live.Close()
			saved, err := readCheckpointSlot(live)
			if err != nil || saved.Plan != p {
				return ErrInstanceFileChanged
			}
			return ctx.Err()
		})
	})
}

// Update the receipt only after matching the original identity, contents,
// revision, policy and references. Never rewrite a different slot.
func refreshCheckpointSlot(cache *os.Root, p CleanupPlan, record []byte) error {
	previous, err := readCheckpointSlot(cache)
	if err != nil || !previous.matches(p) {
		return ErrInstanceFileChanged
	}
	if previous.Plan == p {
		return nil
	}
	raw, err := json.Marshal(previous)
	if err != nil {
		return err
	}
	return PublishInExpecting(cache, checkpointSlot, record, 0600, ExpectBytes(raw, true))
}

// PlanCheckpointRestore is separate from removal. A quarantine digest is
// never sufficient to authorize a write back to the instance.
func PlanCheckpointRestore(ctx context.Context, root, selection string, now time.Time) (CleanupPlan, error) {
	p, _, err := checkpointRestore(ctx, root, selection, now)
	return p, err
}

func checkpointRestore(ctx context.Context, root, selection string, now time.Time) (CleanupPlan, checkpointQuarantine, error) {
	var zero checkpointQuarantine
	invalid := func(stage string) (CleanupPlan, checkpointQuarantine, error) {
		return CleanupPlan{}, zero, fmt.Errorf("restore %s: %w", stage, ErrInstanceFileChanged)
	}
	p, err := PlanStorageCleanup(ctx, root, selection, now)
	finish := p.Reason == "occupied-quarantine" || p.Reason == "terminal-checkpoint"
	if err != nil || !p.Complete || p.Class != StorageOperational || (!finish && p.Reason != "checkpoint-absent") {
		return invalid("selection")
	}
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if err != nil {
		return invalid("cache")
	}
	defer cache.Close()
	q, err := readCheckpointSlot(cache)
	if err != nil || len(q.Data) > maxCloseoutCheckpointBytes || q.Plan.Selection != selection || q.Plan.Project != p.Project || q.Plan.Revision != p.Revision || q.Plan.Policy != p.Policy {
		return invalid("receipt")
	}
	if finish {
		// Publication may have succeeded before receipt removal failed.
		// Bind the new authorization to the existing destination, never write it.
		dir, err := OpenInstanceDir(root, path.Dir(selection), false)
		if err != nil {
			return invalid("destination")
		}
		defer dir.Close()
		raw, _, exists, err := ReadRegularIn(dir, path.Base(selection), maxCloseoutCheckpointBytes)
		if err != nil || !exists || sha256Prefixed(raw) != sha256Prefixed(q.Data) || p.Object != q.Plan.Object || p.References != q.Plan.References {
			return invalid("destination")
		}
	}
	if p.References != q.Plan.References {
		original, err := captureStorageReferences(ctx, root, &q)
		if err != nil || original.cleanupInputs != p.References {
			return invalid("reference census")
		}
	}
	ref := "spec:" + strings.TrimSuffix(strings.TrimPrefix(path.Base(selection), "spec-"), ".json")
	read := decodeCloseoutCheckpoint(root, ref, selection, q.Data)
	s := ProjectRead{Root: root}
	if read.State != CheckpointValid || !checkpointReferencesMatch(s.Root, *read.Checkpoint) {
		return invalid("references")
	}
	plan, err := CloseoutPlans(s).PlanCloseout(ref)
	if err != nil || !plan.Terminal || !plan.LifecycleDone || plan.Verification == nil || !plan.Verification.Terminal {
		return invalid("terminal state")
	}
	candidate := storageDigest([]string{"checkpoint/v1", ref, plan.Digest, storageDigest(read.Checkpoint)})
	if candidate != q.Plan.Object {
		return invalid("terminal identity")
	}
	p.Action, p.Reason, p.Object, p.Bytes = "restore", "verified-quarantine", candidate, q.Plan.Bytes
	if finish {
		p.Reason = "finish-restore"
	}
	p.Digest = storageDigest([]any{"storage-restore/v1", p, q.Plan.Digest})
	return p, q, nil
}

func RestoreStorageCheckpoint(ctx context.Context, s ProjectRead, selection, digest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return withGovernanceWriteGuard(s, "storage.checkpoint.restore", GuardedFiles(func(root string, _ Files) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, _, err := checkpointRestore(ctx, root, selection, engineEffects().Now())
		if err != nil || p.Digest != digest {
			return ErrInstanceFileChanged
		}
		dir, err := OpenInstanceDir(root, path.Dir(selection), true)
		if err != nil {
			return err
		}
		defer dir.Close()
		current, q, err := checkpointRestore(ctx, root, selection, engineEffects().Now())
		if err != nil || current != p {
			return ErrInstanceFileChanged
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.Reason != "finish-restore" {
			if err := PublishInExpecting(dir, path.Base(selection), q.Data, 0600, ExpectBytes(nil, false)); err != nil {
				return err
			}
		}
		// Retain the recovery copy if publication or readback is uncertain.
		raw, _, ok, err := ReadRegularIn(dir, path.Base(selection), maxCloseoutCheckpointBytes)
		if err != nil || !ok || sha256Prefixed(raw) != sha256Prefixed(q.Data) {
			return ErrInstanceFileChanged
		}
		cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
		if err != nil {
			return err
		}
		defer cache.Close()
		saved, err := readCheckpointSlot(cache)
		if err != nil || saved.Plan != q.Plan || ctx.Err() != nil {
			return ErrInstanceFileChanged
		}
		ref := "spec:" + strings.TrimSuffix(strings.TrimPrefix(path.Base(selection), "spec-"), ".json")
		read := inspectCloseoutCheckpoint(root, ref, true)
		if read.State != CheckpointValid || !checkpointReferencesMatch(root, *read.Checkpoint) || storageDigest(read.Checkpoint) != storageDigest(decodeCloseoutCheckpoint(root, ref, selection, q.Data).Checkpoint) {
			return ErrInstanceFileChanged
		}
		if err := cache.Remove(checkpointSlot); err != nil {
			return err
		}
		return syncRootDir(cache)
	}))
}
