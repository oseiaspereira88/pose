package pose

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

const governanceWriteGuardChildRootEnv = "POSE_GOVERNANCE_WRITE_GUARD_CHILD_ROOT"

type governanceGuardTestFilesWrapper struct{ Files }

func (f governanceGuardTestFilesWrapper) UnderlyingFiles() Files { return f.Files }

func governanceWriteGuardTestStore(t *testing.T) ProjectRead {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	return ProjectRead{Root: root}
}

func TestGovernanceWriteGuardCallbackErrorReleasesLease(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	callbackErr := errors.New("stop after protected work")
	var retained ProjectRead
	err := WithGovernanceWriteGuard("test.callback-error", []ProjectRead{store}, func(guarded []ProjectRead) error {
		retained = guarded[0]
		lease, ok := ActiveGovernanceLease(retained)
		if !ok || !lease.Active() || lease.Preview() {
			t.Fatalf("callback did not receive an active write lease: lease=%v ok=%v", lease, ok)
		}
		return callbackErr
	})
	if !errors.Is(err, callbackErr) {
		t.Fatalf("callback error was not returned: %v", err)
	}
	if lease, ok := ActiveGovernanceLease(retained); ok || lease != nil {
		t.Fatalf("released lease remained usable: %+v", lease)
	}
	writePath := filepath.Join(store.Root, ".pose", "after-release.json")
	if err := retained.FS.WriteFile(writePath, []byte("{}\n"), 0o644); !errors.Is(err, ErrGovernanceWriteGuardReleased) {
		t.Fatalf("a retained Store wrote after release: %v", err)
	}
	if _, err := os.Lstat(writePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-release write created an artifact: %v", err)
	}
	if err := WithGovernanceWriteGuard("test.after-release", []ProjectRead{store}, func([]ProjectRead) error { return nil }); err != nil {
		t.Fatalf("callback error leaked the kernel lock: %v", err)
	}
}

func TestGovernanceWriteGuardCanonicalRootOrderAndIndependence(t *testing.T) {
	first := governanceWriteGuardTestStore(t)
	second := governanceWriteGuardTestStore(t)
	var expected []string
	for _, store := range []ProjectRead{first, second} {
		root, err := canonicalGovernanceRoot(store.Root)
		if err != nil {
			t.Fatal(err)
		}
		expected = append(expected, governanceRootKey(root))
	}
	sort.Strings(expected)

	// Input order is reversed; locks and the lease's root vector use canonical order.
	err := WithGovernanceWriteGuard("test.root-order", []ProjectRead{second, first}, func(guarded []ProjectRead) error {
		lease, ok := ActiveGovernanceLease(guarded[0])
		if !ok || len(lease.roots) != 2 {
			return fmt.Errorf("lease roots = %+v, ok=%v", lease, ok)
		}
		if lease.roots[0].key != expected[0] || lease.roots[1].key != expected[1] {
			return fmt.Errorf("root lock order = %v, want %v", []string{lease.roots[0].key, lease.roots[1].key}, expected)
		}
		for _, store := range guarded {
			if !lease.Covers(store.Root, store.Federation.ProjectID) {
				return fmt.Errorf("lease did not cover root %s", store.Federation.ProjectID)
			}
		}
		if _, present := ActiveGovernanceLease(guarded[0]); !present {
			return errors.New("Store clone lost the explicit lease")
		}
		if err := WithGovernanceWriteGuard("test.independent-root", []ProjectRead{governanceWriteGuardTestStore(t)}, func([]ProjectRead) error { return nil }); err != nil {
			return fmt.Errorf("independent root was serialized with this lease: %w", err)
		}
		if err := WithGovernanceWriteGuard("test.implicit-reentry", guarded, func([]ProjectRead) error { return nil }); !errors.Is(err, ErrGovernanceWriteGuardReentrant) {
			return fmt.Errorf("implicit same-root reacquisition = %v, want reentrant refusal", err)
		}
		wrapped := guarded[0]
		wrapped.FS = governanceGuardTestFilesWrapper{Files: wrapped.FS}
		if _, present := ActiveGovernanceLease(wrapped); !present {
			return errors.New("lease was lost under an UnderlyingFiles wrapper")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGovernanceWriteGuardPreviewDoesNotCreateLockPaths(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	preview := NewPreviewFiles(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC))
	store.FS = preview
	writePath := filepath.Join(store.Root, ".pose", "preview-only.json")
	err := WithGovernanceWriteGuard("test.preview", []ProjectRead{store}, func(guarded []ProjectRead) error {
		lease, ok := ActiveGovernanceLease(guarded[0])
		if !ok || !lease.Preview() || !lease.Active() {
			return fmt.Errorf("preview lease = %+v, ok=%v", lease, ok)
		}
		return guarded[0].FS.WriteFile(writePath, []byte("{}\n"), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Staged(writePath) {
		t.Fatal("preview write was not staged")
	}
	if _, err := os.Lstat(writePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preview wrote to the worktree: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(store.Root, ".pose", "transfers")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preview created the transfer lock directory: %v", err)
	}

	mixed := store
	mixed.FS = NewPreviewFiles(time.Now())
	if err := WithGovernanceWriteGuard("test.mixed-preview", []ProjectRead{store, ProjectRead{Root: store.Root}}, func([]ProjectRead) error { return nil }); err == nil {
		t.Fatal("mixed preview/native roots were accepted")
	} else if !errors.Is(err, ErrGovernanceWriteGuardMixedPreview) {
		t.Fatalf("mixed preview/native roots = %v", err)
	}
}

func TestGovernanceWriteGuardCanonicalizesStoreRootBeforePathChecks(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	alias := filepath.Join(t.TempDir(), "root-alias")
	if err := os.Symlink(store.Root, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	store.Root = alias
	var canonical string
	err := WithGovernanceWriteGuard("test.symlink-root-alias", []ProjectRead{store}, func(guarded []ProjectRead) error {
		canonical = guarded[0].Root
		if canonical == alias {
			return errors.New("guarded Store retained the symlink spelling")
		}
		return guarded[0].FS.WriteFile(filepath.Join(guarded[0].Root, ".pose", "alias-write.json"), []byte("{}\n"), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(canonical, ".pose", "alias-write.json")); err != nil {
		t.Fatalf("write through a root alias was rejected or lost: %v", err)
	}
}

func TestGovernanceWriteGuardAllowsAValidatedFirstWriteWithoutPose(t *testing.T) {
	root := t.TempDir()
	store := ProjectRead{Root: root}
	if _, err := os.Lstat(filepath.Join(root, ".pose")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture already has .pose: %v", err)
	}
	path := filepath.Join(root, ".pose", "policy", "review.json")
	err := WithGovernanceWriteGuard("test.first-governance-write", []ProjectRead{store}, func(stores []ProjectRead) error {
		if err := stores[0].FS.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return stores[0].FS.WriteFile(path, []byte("{}\n"), 0o644)
	})
	if err != nil {
		t.Fatalf("guard rejected a validated first write: %v", err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "{}\n" {
		t.Fatalf("first governance write was not published: %q err=%v", raw, err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".pose", "transfers", ".authority-transfer.lock")); err != nil {
		t.Fatalf("root lock was not retained: %v", err)
	}
}

func TestGovernanceWriteGuardRootLimitAndLinks(t *testing.T) {
	stores := make([]ProjectRead, 0, MaxGovernanceWriteRoots+1)
	for i := 0; i < MaxGovernanceWriteRoots+1; i++ {
		stores = append(stores, governanceWriteGuardTestStore(t))
	}
	called := false
	err := WithGovernanceWriteGuard("test.root-limit", stores, func([]ProjectRead) error { called = true; return nil })
	if !errors.Is(err, ErrGovernanceWriteGuardTooManyRoots) || called {
		t.Fatalf("root limit result = %v, callback called=%v", err, called)
	}
	for _, store := range stores {
		if _, err := os.Lstat(filepath.Join(store.Root, ".pose", "transfers")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("root limit created a lock directory: %v", err)
		}
	}

	store := governanceWriteGuardTestStore(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(store.Root, ".pose", "transfers")); err != nil {
		t.Skipf("symlink fixture unavailable: %v", err)
	}
	called = false
	err = WithGovernanceWriteGuard("test.linked-lock-path", []ProjectRead{store}, func([]ProjectRead) error { called = true; return nil })
	if !errors.Is(err, ErrGovernanceWriteGuardRootBinding) || called {
		t.Fatalf("linked lock path result = %v, callback called=%v", err, called)
	}
	if _, err := os.Lstat(filepath.Join(outside, ".authority-transfer.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("guard wrote through the linked lock directory: %v", err)
	}
}

func TestGovernanceWriteGuardKernelContentionAcrossHandlesAndProcesses(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	err := WithGovernanceWriteGuard("test.kernel-owner", []ProjectRead{store}, func([]ProjectRead) error {
		if err := WithGovernanceWriteGuard("test.kernel-second-handle", []ProjectRead{store}, func([]ProjectRead) error { return nil }); !errors.Is(err, ErrGovernanceWriteGuardBusy) {
			return fmt.Errorf("second handle contention = %v, want busy", err)
		}
		command := exec.Command(os.Args[0], "-test.run=^TestGovernanceWriteGuardSubprocessBusyHelper$")
		command.Env = append(os.Environ(), governanceWriteGuardChildRootEnv+"="+store.Root)
		if output, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("child process did not observe kernel contention: %v: %s", err, output)
		}
		return nil
	})
	if errors.Is(err, ErrGovernanceWriteGuardUnsupported) {
		t.Skipf("platform does not support the shared file lock: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestGovernanceWriteGuardSubprocessBusyHelper(t *testing.T) {
	root := os.Getenv(governanceWriteGuardChildRootEnv)
	if root == "" {
		return
	}
	err := WithGovernanceWriteGuard("test.child-contention", []ProjectRead{{Root: root}}, func([]ProjectRead) error { return nil })
	if !errors.Is(err, ErrGovernanceWriteGuardBusy) {
		t.Fatalf("child lock acquisition = %v, want busy", err)
	}
}

func TestGovernanceWriteGuardStoreBindingAndRelease(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	other := governanceWriteGuardTestStore(t)
	var retained ProjectRead
	var lease *GovernanceWriteLease
	err := WithGovernanceWriteGuard("test.binding", []ProjectRead{store}, func(guarded []ProjectRead) error {
		retained = guarded[0]
		var ok bool
		lease, ok = ActiveGovernanceLease(retained)
		if !ok || !lease.Covers(retained.Root, retained.Federation.ProjectID) {
			return errors.New("lease did not bind its authorized ProjectRead")
		}
		wrongRoot := retained
		wrongRoot.Root = other.Root
		if _, ok := ActiveGovernanceLease(wrongRoot); ok {
			return errors.New("lease bound to a different physical root")
		}
		wrongProject := retained
		wrongProject.Federation.ProjectID = "proj.other"
		if _, ok := ActiveGovernanceLease(wrongProject); ok {
			return errors.New("lease bound to a different project selector")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	lease.Release()
	lease.Release()
	if lease.Active() {
		t.Fatal("idempotent release left the lease active")
	}
	if _, ok := ActiveGovernanceLease(retained); ok {
		t.Fatal("released lease remained available through ProjectRead")
	}
}

func TestReviewWriteScopeRechecksGuardedProjects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		observed map[string]bool
		accept   bool
	}{
		{"unchanged", map[string]bool{"a": true, "b": true}, true},
		{"expanded", map[string]bool{"a": true, "b": true, "c": true}, false},
		{"reduced", map[string]bool{"a": true}, false},
		{"replaced", map[string]bool{"a": true, "c": true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads, writes := 0, 0
			coordinator := reviewWrites{project: "preview", guard: func(op string, ids []string, run func(guardedProject) error) error {
				if op != "review.test" || len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
					t.Fatal(op, ids)
				}
				return run(guardedProject{binding: ProjectBinding{ProjectID: "guarded"}})
			}}
			err := coordinator.withStableProjects("review.test", func(r reviewWrites) (map[string]bool, error) {
				reads++
				if reads == 1 && r.project == "preview" {
					return map[string]bool{"b": true, "a": true}, nil
				}
				if reads != 2 || r.project != "guarded" {
					t.Fatal(reads, r.project)
				}
				return tc.observed, nil
			}, func(s guardedProject) error {
				if s.binding.ProjectID != "guarded" {
					t.Fatal(s.binding.ProjectID)
				}
				writes++
				return nil
			})
			if reads != 2 {
				t.Fatal(reads)
			}
			if tc.accept {
				if err != nil || writes != 1 {
					t.Fatal(err, writes)
				}
			} else if !errors.Is(err, ErrGovernanceWriteGuardRootBinding) || writes != 0 {
				t.Fatal(err, writes)
			}
		})
	}
}

func TestReviewWriteScopeUnreadableRunStaysLocal(t *testing.T) {
	t.Parallel()
	r := reviewWrites{project: "local", loadProvenanceReviewRun: func(string) (ReviewRun, error) {
		return ReviewRun{}, os.ErrNotExist
	}}
	projects, err := r.reviewRunProjectSet("lost")
	if err != nil || len(projects) != 1 || !projects["local"] {
		t.Fatal(projects, err)
	}
}

func TestReviewWriteScopeApprovalRequiresFreshBundle(t *testing.T) {
	t.Parallel()
	stale := errors.New("scope changed")
	r := reviewWrites{project: "local", loadBundle: func(string) (ReviewBundle, error) { return ReviewBundle{}, nil }, prepareReviewBundle: func(string) (ReviewBundle, error) { return ReviewBundle{}, stale }}
	if _, err := r.reviewAttestationProjectSet(ReviewAttestation{Decision: "approved"}); !errors.Is(err, stale) {
		t.Fatal(err)
	}
	projects, err := r.reviewAttestationProjectSet(ReviewAttestation{Decision: "rejected"})
	if err != nil || len(projects) != 1 || !projects["local"] {
		t.Fatal(projects, err)
	}
}

func TestGovernanceWriteGuardPreservesDuplicateInputs(t *testing.T) {
	first := governanceWriteGuardTestStore(t)
	first.Federation.ProjectID = "local"
	second := withSpecSnapshot(first)
	second.FS = governanceGuardTestFilesWrapper{NativeFiles()}
	second.capture.policy.ancestors = []string{"spec:parent"}
	var saved ProjectRead
	err := WithGovernanceWriteGuard("test.duplicates", []ProjectRead{first, second}, func(stores []ProjectRead) error {
		if len(stores) != 2 {
			t.Fatalf("got %d bindings", len(stores))
		}
		left, ok := ActiveGovernanceLease(stores[0])
		right, other := ActiveGovernanceLease(stores[1])
		if !ok || !other || left != right || len(left.roots) != 1 {
			t.Fatal("expected one physical lock shared by both inputs")
		}
		saved = stores[1]
		if saved.capture.snapshots.specs != nil || len(stores[0].capture.policy.ancestors) != 0 || len(saved.capture.policy.ancestors) != 1 || saved.capture.policy.ancestors[0] != "spec:parent" {
			t.Fatal("guard did not preserve input order and isolate read state")
		}
		if saved.FS.(*governanceGuardFiles).Files != second.FS {
			t.Fatal("duplicate lost its own Files wrapper")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, active := ActiveGovernanceLease(saved); active || second.capture.snapshots.specs == nil {
		t.Fatal("lease escaped or input changed")
	}
}

func TestGovernanceWriteGuardSingleRejectsNestedAcquisition(t *testing.T) {
	s := governanceWriteGuardTestStore(t)
	if err := WithSingleGovernanceWriteGuard(s, "test.single", nil); !errors.Is(err, ErrGovernanceWriteGuardInvalid) {
		t.Fatalf("nil callback: %v", err)
	}
	err := WithSingleGovernanceWriteGuard(s, "test.single", func(guarded ProjectRead) error {
		nested := WithSingleGovernanceWriteGuard(guarded, "test.nested", func(ProjectRead) error { t.Fatal("nested acquisition ran"); return nil })
		if !errors.Is(nested, ErrGovernanceWriteGuardReentrant) {
			t.Fatalf("nested guard: %v", nested)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewWriteScopeConclusionUsesGuardedFiles(t *testing.T) {
	s := governanceWriteGuardTestStore(t)
	s.Federation.ProjectID = "local"
	var lease *GovernanceWriteLease
	stop := errors.New("stop before publication")
	err := reviewWritesFor(s).withReviewRunWriteGuard("review.test", "missing", func(service ConclusionService) error {
		var ok bool
		lease, ok = governanceWriteGuardInFiles(service.files)
		if !ok || !lease.Covers(service.root, "local") || lease.Covers(service.root, "peer") {
			t.Fatal("conclusion received the wrong guard")
		}
		return stop
	})
	if !errors.Is(err, stop) || lease == nil || lease.Active() {
		t.Fatalf("callback error or release lost: %v", err)
	}
}

func TestGuardedServiceBindsOnlyWithinMatchingLease(t *testing.T) {
	store := governanceWriteGuardTestStore(t)
	other := governanceWriteGuardTestStore(t)
	bindings := 0
	bind := func(s ProjectRead) *GovernanceWriteLease {
		bindings++
		lease, ok := ActiveGovernanceLease(s)
		if !ok {
			t.Fatal("service constructed without an active lease")
		}
		return lease
	}
	var retained ProjectRead
	err := WithSingleGovernanceWriteGuard(store, "test.outer", func(s ProjectRead) error {
		retained = s
		lease, _ := ActiveGovernanceLease(s)
		wrong := s
		wrong.Root = other.Root
		if err := guardedService(wrong, bind)("test.other", func(*GovernanceWriteLease) error { return nil }); !errors.Is(err, ErrGovernanceWriteGuardRootBinding) {
			t.Fatalf("wrong project: %v", err)
		}
		return guardedService(s, bind)("test.inner", func(inner *GovernanceWriteLease) error {
			if inner != lease {
				t.Fatal("service acquired another lease")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := guardedService(retained, bind)("test.released", func(*GovernanceWriteLease) error { return nil }); !errors.Is(err, ErrGovernanceWriteGuardReleased) {
		t.Fatalf("released: %v", err)
	}
	if bindings != 1 {
		t.Fatalf("bound %d times, want 1", bindings)
	}
}
