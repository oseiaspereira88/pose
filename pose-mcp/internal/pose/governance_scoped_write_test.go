package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func scopedWriteFixture(t *testing.T) (Store, *Roots) {
	t.Helper()
	local := governanceWriteGuardTestStore(t)
	local.Federation.ProjectID = "local"
	roots := NewRoots(RootsConfig{DefaultRoot: local.Root, DefaultProjectID: "local", Explicit: map[string]string{
		"peer":  governanceWriteGuardTestStore(t).Root,
		"other": governanceWriteGuardTestStore(t).Root,
	}})
	local.Federation.Resolver = &ArtifactResolver{Roots: roots}
	return local, roots
}

func TestGuardedProjectsShareAndReleaseLease(t *testing.T) {
	t.Parallel()
	local, roots := scopedWriteFixture(t)
	var retained Store
	var vector Files
	var path string
	stop := errors.New("callback stopped")
	err := WithGovernanceWriteGuardForProjects(local, "test.outer", []string{"peer", "peer"}, func(outer Store) error {
		lease, ok := ActiveGovernanceLease(outer)
		if !ok {
			t.Fatal("outer lease missing")
		}
		peer, err := outer.Federation.Resolver.Roots.StoreFor("peer")
		if err != nil {
			return err
		}
		if child, ok := ActiveGovernanceLease(peer); !ok || child != lease || peer.Federation.ProjectID != "peer" {
			t.Fatal("peer lost its lease or selector")
		}
		err = WithGovernanceWriteGuardForProjects(outer, "test.inner", []string{"peer"}, func(inner Store) error {
			r := inner.Federation.Resolver
			if !r.Authorize("peer") || r.Authorize("other") {
				t.Fatal("nested authorization changed")
			}
			retained, err = r.Roots.StoreFor("peer")
			if err != nil {
				return err
			}
			if retained.FS != peer.FS {
				t.Fatal("nested call replaced the guarded files")
			}
			vector = r.FS
			path = filepath.Join(peer.Root, ".pose", "test.txt")
			return vector.WriteFile(path, []byte("inside"), 0600)
		})
		if err != nil {
			return err
		}
		if !lease.Active() {
			t.Fatal("inner callback released the outer lease")
		}
		err = WithGovernanceWriteGuardForProjects(outer, "test.expand", []string{"other"}, func(Store) error { t.Fatal("nested guard expanded"); return nil })
		if !errors.Is(err, ErrGovernanceWriteGuardRootBinding) {
			t.Fatalf("expansion: %v", err)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if _, ok := ActiveGovernanceLease(retained); ok {
		t.Fatal("lease survived callback failure")
	}
	for _, files := range []Files{retained.FS, vector} {
		if err := files.WriteFile(path, []byte("late"), 0600); !errors.Is(err, ErrGovernanceWriteGuardReleased) {
			t.Fatalf("late write: %v", err)
		}
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "inside" {
		t.Fatalf("peer file %q: %v", raw, err)
	}
	plain, err := roots.StoreFor("peer")
	if err != nil {
		t.Fatal(err)
	}
	if _, present := governanceWriteGuardInFiles(plain.FS); present {
		t.Fatal("original registry retained the lease")
	}
}

func TestGuardedProjectsDetachReadState(t *testing.T) {
	t.Parallel()
	local, _ := scopedWriteFixture(t)
	local = WithReviewInventory(local)
	local.closeout.ancestors = []string{"roadmap:parent"}
	local.Federation.Resolver.Authorize = func(id string) bool { return id == "local" }
	err := WithGovernanceWriteGuardForProjects(local, "test.detach", []string{"peer"}, func(outer Store) error {
		if outer.Federation.Resolver.Authorize("peer") {
			t.Fatal("selection widened read authorization")
		}
		outer.capture.snapshots.index = &IndexGenerationView{}
		outer.review.reuse = newReviewReuseTraversal()
		outer.closeout.diagnostic.memo = &doctorCloseoutMemo{}
		return WithGovernanceWriteGuardForProjects(outer, "test.reuse", nil, func(inner Store) error {
			r := inner.Federation.Resolver
			if len(r.Roots.guarded) != 1 || len(outer.Federation.Resolver.Roots.guarded) != 2 {
				t.Fatal("nested selection mutated its parent")
			}
			again, err := r.Roots.StoreFor("local")
			if err != nil {
				return err
			}
			for _, s := range []Store{inner, again} {
				if s.FS != outer.FS || s.capture.inventory != local.capture.inventory || len(s.closeout.ancestors) != 1 || s.capture.snapshots.index != nil || s.review.reuse != nil || s.closeout.diagnostic.memo != nil {
					t.Fatal("guard lost operation inputs or carried a stale read")
				}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGuardedTransferRequiresExplicitAuthorization(t *testing.T) {
	t.Parallel()
	local, _ := scopedWriteFixture(t)
	plan := SpecTransferPlan{AffectedProjects: []string{"local", "peer"}}
	resolver := *local.Federation.Resolver
	allowed := map[string]bool{"local": true}
	never := func(ArtifactResolver) error { t.Fatal("unauthorized transfer"); return nil }
	if err := withSpecTransferWriteGuard(resolver, plan, allowed, "test.transfer", never); err == nil {
		t.Fatal("missing write authorization accepted")
	}
	allowed["peer"] = true
	resolver.Authorize = func(id string) bool { return id == "local" }
	if err := withSpecTransferWriteGuard(resolver, plan, allowed, "test.transfer", never); err == nil {
		t.Fatal("resolver denial ignored")
	}
	resolver.Authorize = nil
	err := withSpecTransferWriteGuard(resolver, plan, allowed, "test.transfer", func(r ArtifactResolver) error {
		var shared *GovernanceWriteLease
		for _, id := range plan.AffectedProjects {
			s, err := r.Roots.StoreFor(id)
			if err != nil {
				return err
			}
			lease, ok := ActiveGovernanceLease(s)
			if !ok || s.Federation.ProjectID != id || shared != nil && shared != lease {
				t.Fatalf("invalid transfer binding for %s", id)
			}
			shared = lease
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGuardedProjectsUnwrapOnlyReadView(t *testing.T) {
	t.Parallel()
	local, roots := scopedWriteFixture(t)
	var retained Store
	err := WithGovernanceWriteGuard("test.unwrap", []Store{local}, func(stores []Store) error {
		held := stores[0]
		captured := newGovernanceReadView(held.Root, held.FS).filesFor("test")
		observed := held
		observed.FS = captured
		registry := cloneRootsWithFiles(roots, captured).withGuardedProjects(guardedProjects{"local": guardedProjectFor(observed)})
		resolver := ArtifactResolver{Roots: registry, FS: captured}.WithSpecSnapshots()
		binding := ProjectBinding{ProjectID: "local", Resolver: &resolver}
		clean := binding.withoutReadView()
		var err error
		retained, err = clean.Resolver.Roots.StoreFor("local")
		if err != nil {
			return err
		}
		if retained.FS != held.FS || clean.Resolver.FS != held.FS || clean.Resolver.snapshots != nil || clean.Resolver.Roots.fsys() != held.FS {
			t.Fatal("detachment lost guard or retained an observation")
		}
		if registry.guarded["local"].inputs.files != captured || resolver.snapshots == nil || registry.fsys() != captured {
			t.Fatal("detaching a copy changed the original registry")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := withGovernanceWriteGuard(retained, "test.expired", func(Store) error { t.Fatal("reused released lease"); return nil }); !errors.Is(err, ErrGovernanceWriteGuardReleased) {
		t.Fatal(err)
	}
}
