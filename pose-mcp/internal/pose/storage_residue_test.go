package pose

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageResidueCheckpoint(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	classify := func() string {
		state, digest := Checkpoints(s).CheckpointResidue(cp.Scope, Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope))
		if (state == "terminal") != (digest != "") {
			t.Errorf("unexpected candidate for %s", state)
		}
		return state
	}
	before, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !before.Terminal {
		t.Fatal(err, before.Terminal)
	}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if got := classify(); got != "terminal" {
		t.Fatal(got)
	}
	if err := withGovernanceWriteGuard(s, "test", func(ProjectRead) error {
		if got := classify(); got != "in-use" {
			t.Errorf("active: %s", got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	previous := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope)
	second := cp
	second.StartedAt = "2026-10-23T12:00:00Z"
	if err := Checkpoints(s).WriteCloseoutCheckpoint(second); err != nil {
		t.Fatal(err)
	}
	if state, id := Checkpoints(s).CheckpointResidue(cp.Scope, previous); state != "invalid" || id != "" {
		t.Fatal("accepted stale observation")
	}
	if got := classify(); got != "terminal" {
		t.Fatal(got)
	}
	if Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp) == nil || !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), second) {
		t.Fatal("cleared another operation")
	}
	for range 2 {
		if err := Checkpoints(s).ClearOwnedCloseoutCheckpoint(second); err != nil {
			t.Fatal(err)
		}
	}
	after, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !after.Terminal || before.Digest != after.Digest {
		t.Fatal("checkpoint changed verdict", err)
	}
	writeReviewFixture(t, root, ".pose/specs/alpha.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-07-01\n---\n")
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if got := classify(); got != "resumable" {
		t.Fatal(got)
	}
	if Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp) == nil {
		t.Fatal("cleared resumable checkpoint")
	}
	cp.OutputDigests = map[string]string{".pose/specs/alpha.md": "wrong"}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if classify() != "invalid" || Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp) == nil {
		t.Fatal("ignored changed reference")
	}
	path := closeoutCheckpointPath(root, cp.Scope)
	saved := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(path, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(saved, path); err != nil {
		t.Fatal(err)
	}
	if state, id := Checkpoints(s).CheckpointResidue(cp.Scope, previous); state != "invalid" || id != "" {
		t.Fatal("accepted stale observation")
	}
	if got := classify(); got != "invalid" {
		t.Fatal(got)
	}
	if Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp) == nil || Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != CheckpointCorrupt {
		t.Fatal("accepted a symlink")
	}
}

type interruptedCheckpointRemoval struct {
	Files
	path string
}

func (f interruptedCheckpointRemoval) Remove(name string) error {
	if name == f.path {
		return os.ErrPermission
	}
	return f.Files.Remove(name)
}

func TestStorageResidueRecovery(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	path := closeoutCheckpointPath(root, cp.Scope)
	before, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !before.Terminal {
		t.Fatal(err, before.Terminal)
	}
	failed := s
	failed.FS = interruptedCheckpointRemoval{FilesOrNative(s.FS), path}
	if err := Checkpoints(failed).ClearOwnedCloseoutCheckpoint(cp); !errors.Is(err, os.ErrPermission) {
		t.Fatal("missing injected error", err)
	}
	observed := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope)
	if !sameCheckpoint(observed, cp) {
		t.Fatal("lost recovery record")
	}
	alias := filepath.Join(filepath.Dir(path), "shared")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	if state, id := Checkpoints(s).CheckpointResidue(cp.Scope, observed); state != "invalid" || id != "" {
		t.Error("shared record became a candidate", state)
	}
	if Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp) == nil || !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("unlinked a shared checkpoint")
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp); err != nil {
			t.Fatal(err)
		}
	}
	after, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !after.Terminal || after.Digest != before.Digest || Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != CheckpointAbsent {
		t.Fatal("retry changed verdict or left residue", err)
	}
}

func TestStorageResidueCleanupPreview(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	var prior string
	for _, started := range []string{"2026-10-12T12:00:00Z", "2026-10-23T12:00:00Z"} {
		cp.StartedAt = started
		if err := writeCloseoutCheckpoint(s.Root, FilesOrNative(s.FS), cp); err != nil {
			t.Fatal(err)
		}
		read := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope)
		preview := func() CleanupPlan {
			p, err := PlanStorageCleanup(t.Context(), root, read.Path, now)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		p := preview()
		if prior == "" {
			if _, err := os.Stat(InstancePath(root, "transfers")); !os.IsNotExist(err) {
				t.Fatal("preview created a lease directory", err)
			}
		}
		state, id := Checkpoints(s).CheckpointResidue(cp.Scope, read)
		if state != "terminal" || id == "" {
			t.Fatal(state)
		}
		if p.Class != StorageOperational || p.Action != "quarantine" || p.Object != id || p.Bytes <= 0 || p.Recovered != 0 || p.Digest == prior || preview() != p {
			t.Fatalf("unsafe or stale preview: %+v", p)
		}
		if !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
			t.Fatal("preview changed checkpoint")
		}
		prior = p.Digest
	}
	cp.OutputDigests = map[string]string{".pose/specs/alpha.md": "wrong"}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	read := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope)
	if p, err := PlanStorageCleanup(t.Context(), root, read.Path, now); err == nil && (p.Object != "" || p.Action != "block") {
		t.Fatal("offered a changed reference", p)
	}
}

func TestStorageResiduePlannedRecovery(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	sel := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path
	p, err := PlanStorageCleanup(t.Context(), root, sel, time.Now())
	if err != nil || p.Action != "quarantine" {
		t.Fatal(p, err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := RecoverStorageCheckpoint(cancelled, s, sel, p.Digest); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if RecoverStorageCheckpoint(t.Context(), s, sel, "wrong") == nil {
		t.Fatal("accepted stale plan")
	}
	failed := s
	failed.FS = interruptedCheckpointRemoval{FilesOrNative(s.FS), closeoutCheckpointPath(root, cp.Scope)}
	if err := RecoverStorageCheckpoint(t.Context(), failed, sel, p.Digest); !errors.Is(err, os.ErrPermission) {
		t.Fatal("missing removal failure", err)
	}
	if !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("lost source")
	}
	for range 2 {
		if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); err != nil {
			t.Fatal(err)
		}
	}
	if Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != CheckpointAbsent {
		t.Fatal("source remains")
	}
	if RecoverStorageCheckpoint(t.Context(), s, sel, "wrong") == nil {
		t.Fatal("false receipt")
	}
	slot := InstancePath(root, "cache/"+checkpointSlot)
	if err := os.Link(slot, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest) == nil {
		t.Fatal("trusted shared quarantine")
	}
	cp.StartedAt = "2026-10-23T12:00:00Z"
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	next, err := PlanStorageCleanup(t.Context(), root, sel, time.Now())
	if err != nil || next.Action != "block" || next.Reason != "occupied-quarantine" {
		t.Fatal(next, err)
	}
	if RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest) == nil || !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("replayed against replacement")
	}
}

func TestStorageResidueRestore(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	sel := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path
	preview := func() CleanupPlan {
		p, err := PlanStorageCleanup(t.Context(), root, sel, time.Now())
		if err != nil || p.Action != "quarantine" {
			t.Fatal(p, err)
		}
		return p
	}
	p := preview()
	failed := s
	failed.FS = interruptedCheckpointRemoval{FilesOrNative(s.FS), closeoutCheckpointPath(root, cp.Scope)}
	if err := RecoverStorageCheckpoint(t.Context(), failed, sel, p.Digest); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	tomorrow, err := PlanStorageCleanup(t.Context(), root, sel, time.Now().Add(24*time.Hour))
	if err != nil || tomorrow.Action != "quarantine" || tomorrow.Digest == p.Digest {
		t.Fatal(tomorrow, err)
	}
	if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); err != nil {
		t.Fatal(err)
	}
	restore, err := PlanCheckpointRestore(t.Context(), root, sel, time.Now())
	if err != nil || restore.Action != "restore" || restore.Digest == p.Digest {
		t.Fatal(restore, err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := RestoreStorageCheckpoint(cancelled, s, sel, restore.Digest); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if RestoreStorageCheckpoint(t.Context(), s, sel, p.Digest) == nil {
		t.Fatal("accepted removal authorization")
	}
	if err := RestoreStorageCheckpoint(t.Context(), s, sel, restore.Digest); err != nil {
		t.Fatal(err)
	}
	if !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("lost original")
	}
	if RestoreStorageCheckpoint(t.Context(), s, sel, restore.Digest) == nil {
		t.Fatal("overwrote existing checkpoint")
	}
	p = preview()
	if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash between publishing the exact bytes and removing the receipt.
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	q, err := readCheckpointSlot(cache)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, sel)
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, append(q.Data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanCheckpointRestore(t.Context(), root, sel, time.Now()); err == nil {
		t.Fatal("different bytes")
	}
	if err := os.WriteFile(dest, q.Data, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	finish, err := PlanCheckpointRestore(t.Context(), root, sel, time.Now())
	if err != nil || finish.Reason != "finish-restore" {
		t.Fatal(finish, err)
	}
	if err := RestoreStorageCheckpoint(t.Context(), s, sel, finish.Digest); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(dest)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("rewrote destination", err)
	}
	if _, err := cache.Lstat(checkpointSlot); !os.IsNotExist(err) {
		t.Fatal("receipt remains", err)
	}
	preview()
}

type failedCheckpointPublish struct {
	Files
	path  string
	after bool
}

func (f failedCheckpointPublish) Publish(name string, data []byte, mode os.FileMode, class string, expect PublishExpectation) error {
	if name != f.path {
		return f.Files.Publish(name, data, mode, class, expect)
	}
	if f.after {
		if err := f.Files.Publish(name, data, mode, class, expect); err != nil {
			return err
		}
	}
	return os.ErrPermission
}

func TestStorageResiduePublishFailure(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	first := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	next := first
	next.Completed = []string{"context", "trace"}
	before, err := CloseoutPlans(s).PlanCloseout(first.Scope)
	if err != nil || !before.Terminal {
		t.Fatal(err)
	}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(first); err != nil {
		t.Fatal(err)
	}
	for _, after := range []bool{false, true} {
		faulty := s
		faulty.FS = failedCheckpointPublish{FilesOrNative(s.FS), closeoutCheckpointPath(root, first.Scope), after}
		if err := Checkpoints(faulty).WriteCloseoutCheckpoint(next); !errors.Is(err, os.ErrPermission) {
			t.Fatal(err)
		}
		want := first
		if after {
			want = next
		}
		if !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(first.Scope), want) {
			t.Fatal("unrecoverable progress", after)
		}
		if after && Checkpoints(s).ClearOwnedCloseoutCheckpoint(first) == nil {
			t.Fatal("stale owner removed new checkpoint")
		}
	}
	for range 2 {
		if err := Checkpoints(s).ClearOwnedCloseoutCheckpoint(next); err != nil {
			t.Fatal(err)
		}
	}
	final, err := CloseoutPlans(s).PlanCloseout(first.Scope)
	if err != nil || !final.Terminal || before.Digest != final.Digest {
		t.Fatal("verdict changed", err)
	}
}

type crashAfterCheckpoint struct {
	Files
	path string
}

func (f crashAfterCheckpoint) Publish(name string, data []byte, mode os.FileMode, class string, expect PublishExpectation) error {
	err := f.Files.Publish(name, data, mode, class, expect)
	if err == nil && name == f.path {
		// Simulate a lost process while the governance lock is still held.
		os.Exit(73)
	}
	return err
}

func TestStorageResidueProcessInterruption(t *testing.T) {
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if root := os.Getenv("POSE_TEST_CRASH_AFTER_OWN_CHECKPOINT"); root != "" {
		s := ProjectRead{Root: root, FS: crashAfterCheckpoint{NativeFiles(), closeoutCheckpointPath(root, cp.Scope)}}
		t.Fatal("did not interrupt publication", Checkpoints(s).WriteCloseoutCheckpoint(cp))
	}
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	before, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !before.Terminal {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestStorageResidueProcessInterruption$")
	cmd.Env = append(os.Environ(), "POSE_TEST_CRASH_AFTER_OWN_CHECKPOINT="+root)
	out, err := cmd.CombinedOutput()
	var stopped *exec.ExitError
	if !errors.As(err, &stopped) || stopped.ExitCode() != 73 {
		t.Fatalf("unexpected exit: %v %.300s", err, out)
	}
	if !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("lost checkpoint")
	}
	for range 2 {
		if err := Checkpoints(s).ClearOwnedCloseoutCheckpoint(cp); err != nil {
			t.Fatal(err)
		}
	}
	after, err := CloseoutPlans(s).PlanCloseout(cp.Scope)
	if err != nil || !after.Terminal || after.Digest != before.Digest || Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != CheckpointAbsent {
		t.Fatal("recovery changed terminal verification", err)
	}
}

func TestStorageResidueReplayAfterRevisionChange(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	sel := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path
	p, err := PlanStorageCleanup(t.Context(), root, sel, time.Now())
	if err != nil || p.Action != "quarantine" {
		t.Fatal(p, err)
	}
	if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); err != nil {
		t.Fatal(err)
	}
	runStateTestGit(t, root, "commit", "--allow-empty", "-qm", "moved")
	if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); !errors.Is(err, ErrInstanceFileChanged) {
		t.Fatal("accepted obsolete receipt", err)
	}
}

type crashDuringRemoval struct {
	Files
	target string
	after  bool
}

func (f crashDuringRemoval) Remove(name string) error {
	if name != f.target {
		return f.Files.Remove(name)
	}
	if f.after {
		if err := f.Files.Remove(name); err != nil {
			return err
		}
	}
	os.Exit(74)
	return nil
}

func TestStorageResidueQuarantineProcessInterruption(t *testing.T) {
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if root := os.Getenv("POSE_TEST_QUARANTINE_ROOT"); root != "" {
		s := ProjectRead{Root: root, FS: crashDuringRemoval{NativeFiles(), closeoutCheckpointPath(root, cp.Scope), os.Getenv("POSE_TEST_QUARANTINE_POINT") == "after"}}
		t.Fatal("did not interrupt removal", RecoverStorageCheckpoint(t.Context(), s, Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path, os.Getenv("POSE_TEST_QUARANTINE_PLAN")))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, point := range []string{"before", "after"} {
		t.Run(point, func(t *testing.T) {
			root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
			if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
				t.Fatal(err)
			}
			sel := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path
			p, err := PlanStorageCleanup(t.Context(), root, sel, time.Now())
			if err != nil || p.Action != "quarantine" {
				t.Fatal(p, err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestStorageResidueQuarantineProcessInterruption$")
			cmd.Env = append(os.Environ(), "POSE_TEST_QUARANTINE_ROOT="+root, "POSE_TEST_QUARANTINE_POINT="+point, "POSE_TEST_QUARANTINE_PLAN="+p.Digest)
			out, err := cmd.CombinedOutput()
			var stopped *exec.ExitError
			if !errors.As(err, &stopped) || stopped.ExitCode() != 74 {
				t.Fatalf("%v %.300s", err, out)
			}
			saved, err := os.ReadFile(InstancePath(root, "cache/"+checkpointSlot))
			if err != nil {
				t.Fatal(err)
			}
			got := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope)
			if point == "before" && !sameCheckpoint(got, cp) || point == "after" && got.State != CheckpointAbsent {
				t.Fatal(got)
			}
			for range 2 {
				if err := RecoverStorageCheckpoint(t.Context(), s, sel, p.Digest); err != nil {
					t.Fatal(err)
				}
			}
			current, err := os.ReadFile(InstancePath(root, "cache/"+checkpointSlot))
			if err != nil || string(current) != string(saved) || Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).State != CheckpointAbsent {
				t.Fatal("changed receipt or live checkpoint", err)
			}
			restore, err := PlanCheckpointRestore(t.Context(), root, sel, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err := RestoreStorageCheckpoint(t.Context(), s, sel, restore.Digest); err != nil || !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
				t.Fatal("restore", err)
			}
		})
	}
}

func TestCheckpointServiceRejectsReleasedGuard(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	var retained CheckpointService
	if err := withGovernanceWriteGuard(s, "closeout.checkpoint.write", func(g ProjectRead) error {
		retained = Checkpoints(g)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture"}
	for _, err := range []error{retained.WriteCloseoutCheckpoint(cp), retained.ClearCloseoutCheckpoint(cp.Scope), retained.ClearOwnedCloseoutCheckpoint(cp)} {
		if !errors.Is(err, ErrGovernanceWriteGuardReleased) {
			t.Fatalf("expired checkpoint guard: %v", err)
		}
	}
	if got := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope); got.State != CheckpointAbsent {
		t.Fatalf("checkpoint after release: %v", got.State)
	}
}

func TestStorageResidueIdenticalReplacement(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	svc := Checkpoints(s)
	if err := svc.WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	name := closeoutCheckpointPath(root, cp.Scope)
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	swapped := false
	err = clearOwnedCheckpointChecked(svc, cp, func() error {
		if err := os.Rename(name, name+".old"); err != nil {
			return err
		}
		swapped = true
		return os.WriteFile(name, raw, 0600)
	})
	if !swapped || !errors.Is(err, ErrInstanceFileChanged) || !sameCheckpoint(svc.InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("removed replacement or missed change", err)
	}
}

func TestStorageResidueConcurrentRecovery(t *testing.T) {
	if root := os.Getenv("POSE_TEST_RESIDUE_CONTENDER"); root != "" {
		err := RecoverStorageCheckpoint(t.Context(), ProjectRead{Root: root}, os.Getenv("POSE_TEST_RESIDUE_PATH"), os.Getenv("POSE_TEST_RESIDUE_DIGEST"))
		if !errors.Is(err, ErrGovernanceWriteGuardBusy) {
			t.Fatalf("unlocked recovery: %v", err)
		}
		return
	}
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-23T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	if err := Checkpoints(s).WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	path := Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope).Path
	plan, err := PlanStorageCleanup(t.Context(), root, path, time.Now())
	if err != nil || plan.Action != "quarantine" {
		t.Fatal(plan, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	err = withGovernanceWriteGuard(s, "test", func(ProjectRead) error {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestStorageResidueConcurrentRecovery$")
		cmd.Env = append(os.Environ(), "POSE_TEST_RESIDUE_CONTENDER="+root, "POSE_TEST_RESIDUE_PATH="+path, "POSE_TEST_RESIDUE_DIGEST="+plan.Digest)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %.400s", err, out)
		}
		return nil
	})
	if err != nil || !sameCheckpoint(Checkpoints(s).InspectCloseoutCheckpoint(cp.Scope), cp) {
		t.Fatal("changed while locked", err)
	}
	for range 2 {
		if err := RecoverStorageCheckpoint(t.Context(), s, path, plan.Digest); err != nil {
			t.Fatal(err)
		}
	}
}
