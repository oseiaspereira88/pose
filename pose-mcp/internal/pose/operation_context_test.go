package pose

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestProjectBindingIsolatesProducerSnapshots(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := newGovernanceReadView(root, NativeFiles()).filesFor("test")
	resolver := ArtifactResolver{Roots: NewRoots(RootsConfig{DefaultRoot: root, DefaultProjectID: "local"}), Authorize: func(id string) bool { return id == "local" }}.WithSpecSnapshots()
	original := ProjectBinding{ProjectID: "local", Resolver: &resolver}
	bound := original.forProducer(files, nil, "test")
	if bound.ProjectID != "local" || bound.Resolver == nil || bound.Resolver == original.Resolver || bound.Resolver.Roots == resolver.Roots || bound.Resolver.FS != files {
		t.Fatal("producer did not receive its own resolver and captured roots")
	}
	if bound.Resolver.Authorize == nil || bound.Resolver.Authorize("foreign") || !bound.Resolver.Authorize("local") {
		t.Fatal("rebinding changed project authorization")
	}
	if bound.Resolver.snapshots != nil || resolver.snapshots == nil || resolver.FS != nil {
		t.Fatal("producer inherited snapshots or mutated its parent")
	}
	for _, r := range []*ArtifactResolver{nil, {}} {
		next := (ProjectBinding{Resolver: r}).forProducer(files, nil, "test")
		if (next.Resolver == nil) != (r == nil) || next.Resolver != nil && next.Resolver.Roots != nil {
			t.Fatal("implicit and explicitly empty authority must stay distinct")
		}
	}
}

func TestReviewCaptureRenewsRetiredAllowance(t *testing.T) {
	c := readCapture{view: &reviewOperationView{}}.withInventory(NativeFiles())
	if !c.inventory.take(1) {
		t.Fatal("fresh inventory exhausted")
	}
	child := c.withInventory(NativeFiles())
	if child.inventory != c.inventory {
		t.Fatal("a nested read received a new budget")
	}
	c.view.closed.Store(true)
	next := child.withInventory(NativeFiles())
	if next.inventory == c.inventory || next.inventory.remaining != reviewInventoryAllowance || c.inventory.remaining != reviewInventoryAllowance-1 {
		t.Fatal("retired inventory was reused or reset in place")
	}
}

func TestReadCaptureAndCloseoutLifetimes(t *testing.T) {
	t.Parallel()
	var first, second atomic.Int64
	base := WithMemoHits(WithReviewInventory(ProjectRead{Root: t.TempDir()}), &first)
	base.capture.policy.ancestors = []string{"roadmap:a"}
	base.capture.snapshots.specs = &specSnapshot{}
	bound := newGovernanceReadView(base.Root, NativeFiles()).bindProducer(base, "test")
	detached := withoutGovernanceReadView(bound)
	for _, v := range []ProjectRead{bound, detached} {
		if v.capture.memoHits != &first || v.capture.inventory != base.capture.inventory || len(v.capture.policy.ancestors) != 1 || v.capture.policy.ancestors[0] != "roadmap:a" {
			t.Fatal("rebinding lost command state or leaked the diagnostic memo")
		}
	}
	if bound.capture.snapshots.specs != base.capture.snapshots.specs || detached.capture.snapshots.specs != nil {
		t.Fatal("catalogue pin crossed the operation boundary")
	}
	next := WithMemoHits(detached, &second)
	if next.capture.memoHits != &second || base.capture.memoHits != &first || detached.capture.memoHits != &first {
		t.Fatal("command counter escaped its copy")
	}
}

func TestProjectBindingPinsIndependentCatalogues(t *testing.T) {
	t.Parallel()
	original := ProjectBinding{ProjectID: "local", Resolver: &ArtifactResolver{Authorize: func(p string) bool { return p == "local" }}}
	a, b := original.withSpecSnapshots(), original.withSpecSnapshots()
	if original.Resolver.snapshots != nil || a.Resolver.snapshots == nil || b.Resolver.snapshots == nil || a.Resolver.snapshots == b.Resolver.snapshots || a.ProjectID != "local" || a.Resolver.Authorize("foreign") || !a.Resolver.Authorize("local") {
		t.Fatal("producer catalogue shared state or changed authorization")
	}
	if (ProjectBinding{}).withSpecSnapshots().Resolver != nil {
		t.Fatal("absent resolver was synthesized")
	}
}

func TestFileCallbacksUseSuppliedView(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	view := newGovernanceReadView(root, NativeFiles())
	supplied := ProjectRead{Root: root, FS: view.filesFor("test")}
	calls := 0
	check := func(path string, files Files) error {
		calls++
		if path != root || files != supplied.FS {
			t.Fatal("callback lost its guarded or audited input")
		}
		return ErrInstanceFileChanged
	}
	if GuardedFiles(nil) != nil || GuardedFiles(check)(supplied) != ErrInstanceFileChanged {
		t.Fatal("guard callback contract changed")
	}
	actions := actionProjectionFor(supplied)
	worker := obligationProducer{name: "action-requests", run: func() ([]Obligation, error) { return nil, check(actions.root, actions.files) }}
	_, err := worker.run()
	if calls != 2 || err != ErrInstanceFileChanged {
		t.Fatal("projection lost its callback error")
	}
}

// Keep the read boundary explicit, including the inputs used to resume a
// scope or to compute index material in isolation.
func TestReadCoordinatorsDoNotRetainStore(t *testing.T) {
	t.Parallel()

	for _, value := range []any{runHistorySource{}, ReviewRunReader{}, reservationHistory{}, reviewAttemptLedger{}, proofWalk{}, proofPolicy{}, readCapture{}, obligationProducer{}, actionProjection{}, federatedProofReader{}, obligationProducerInputs{}, ObligationReader{}, governanceReadViewRoot{}, governanceReadViewOperation{}, reviewOperationView{}, reviewScopeSource{}, readContinuation{}, reviewReader{}, specFileSource{}, IndexReader{}, Roots{}, guardedProject{}, governanceRootVectorFiles{}, governanceRootFile{}} {
		typ := reflect.TypeOf(value)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if retainsReadBinding(field.Type, make(map[reflect.Type]bool)) {
				t.Errorf("%s.%s retains a project binding through %s", typ, field.Name, field.Type)
			}
		}
	}
}

// Reflection resolves aliases and instantiated generics. Inspect result
// types because a callback that returns a project can also retain one.
// Inputs alone do not imply retention. Type cycles are common in readers.
func retainsReadBinding(typ reflect.Type, seen map[reflect.Type]bool) bool {
	if typ == reflect.TypeFor[Store]() || typ == reflect.TypeFor[ProjectRead]() {
		return true
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	nested := func(t reflect.Type) bool { return retainsReadBinding(t, seen) }
	switch typ.Kind() {
	case reflect.Pointer, reflect.Chan, reflect.Array, reflect.Slice:
		return nested(typ.Elem())
	case reflect.Map:
		return nested(typ.Key()) || nested(typ.Elem())
	case reflect.Struct:
		for i := 0; i < typ.NumField(); i++ {
			if nested(typ.Field(i).Type) {
				return true
			}
		}
	case reflect.Func:
		for i := 0; i < typ.NumOut(); i++ {
			if nested(typ.Out(i)) {
				return true
			}
		}
	case reflect.Interface:
		for i := 0; i < typ.NumMethod(); i++ {
			if nested(typ.Method(i).Type) {
				return true
			}
		}
	}
	return false
}

type readBox[T any] struct{ value T }

func TestReadBindingRetention(t *testing.T) {
	t.Parallel()
	type alias = ProjectRead
	type cycle struct{ next *cycle }
	for typ, want := range map[reflect.Type]bool{
		reflect.TypeFor[readBox[[]*alias]]():                           true,
		reflect.TypeFor[interface{ Source() func() (Store, error) }](): true,
		reflect.TypeFor[map[*Store]string]():                           true,
		reflect.TypeFor[chan ProjectRead]():                            true,
		reflect.TypeFor[func(ProjectRead) error]():                     false,
		reflect.TypeFor[cycle]():                                       false,
	} {
		if retainsReadBinding(typ, make(map[reflect.Type]bool)) != want {
			t.Errorf("retention of %s: want %v", typ, want)
		}
	}
}

func TestReviewScopeResumesOriginalInputs(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	var hits atomic.Int64
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	original := WithMemoHits(WithReviewInventory(atReviewTime(ProjectRead{Root: root}, now)), &hits)
	original.capture.policy.ancestors = []string{"roadmap:ancestor"}
	var observed string
	original.capture.policy.onVerify = func(scope string) { observed = scope }
	err := WithReviewCoordinator(original, func(shared ProjectRead) error {
		// Caller-local mutations are not the source of the next scope.
		shared.capture.inventory = nil
		shared.capture.memoHits = nil
		shared.capture.snapshots.index = &IndexGenerationView{}
		return WithReviewScopeOperationView(shared, func(scoped ProjectRead) error {
			if scoped.Root != root || scoped.Federation.Resolver != nil || scoped.Federation.ProjectID != shared.Federation.ProjectID {
				t.Fatal("scope widened the original binding")
			}
			if scoped.capture.inventory != original.capture.inventory || scoped.capture.memoHits != &hits || scoped.capture.policy.at != original.capture.policy.at || scoped.capture.policy.onVerify == nil || !reflect.DeepEqual(scoped.capture.policy.ancestors, original.capture.policy.ancestors) {
				t.Fatal("scope lost command inputs")
			}
			if scoped.capture.snapshots.index != nil || scoped.capture.view == shared.capture.view {
				t.Fatal("scope borrowed a local cache or review view")
			}
			scoped.capture.policy.onVerify("spec:child")
			return nil
		})
	})
	if err != nil || observed != "spec:child" {
		t.Fatalf("scope observer=%q err=%v", observed, err)
	}
}

func TestOrdinaryReviewViewCannotOpenScope(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	var refused error
	_ = WithReviewOperationView(ProjectRead{Root: root}, func(shared ProjectRead) {
		refused = WithReviewScopeOperationView(shared, func(ProjectRead) error { t.Fatal("ordinary view granted a coordinator scope"); return nil })
	})
	if refused == nil {
		t.Fatal("ordinary view did not reject scope")
	}
}

func TestObligationProducerInputsShareOnlyPinnedGeneration(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	resolver := ArtifactResolver{Authorize: func(id string) bool { return id == "local" }}.WithSpecSnapshots()
	base := withSpecSnapshot(ProjectRead{Root: root, Federation: ProjectBinding{ProjectID: "local", Resolver: &resolver}})
	base.capture.snapshots.index = &IndexGenerationView{}
	reader := ObligationsFor(base)
	view := newGovernanceReadView(root, NativeFiles())
	a := reader.openProducer(reader.producerInputs(view, "readiness"))
	b := reader.openProducer(reader.producerInputs(view, "closeout"))
	if a.FS == b.FS || a.capture.snapshots.specs == b.capture.snapshots.specs || a.Federation.Resolver.snapshots == b.Federation.Resolver.snapshots {
		t.Fatal("workers share an observation or spec catalogue")
	}
	for _, worker := range []ProjectRead{a, b} {
		pins := worker.capture.snapshots
		r := worker.Federation.Resolver
		if pins.index != base.capture.snapshots.index || pins.specs == nil || pins.specs == base.capture.snapshots.specs || r.snapshots == nil || r.snapshots == resolver.snapshots {
			t.Fatal("worker lost the index pin or reused a parent catalogue")
		}
		if r.FS != worker.FS || !r.Authorize("local") || r.Authorize("peer") {
			t.Fatal("worker lost its audited files or expanded authorization")
		}
	}
}

func TestObligationProducerContextLifetimes(t *testing.T) {
	t.Parallel()
	now := time.Now()
	base := WithReviewInventory(ProjectRead{Root: t.TempDir(), Federation: ProjectBinding{ProjectID: "local", Resolver: &ArtifactResolver{Authorize: func(project string) bool { return project == "local" }}}})
	base.capture.policy.at = &now
	base.capture.policy.ancestors = []string{"roadmap:parent"}
	base.capture.view = &reviewOperationView{}
	reader := ObligationsFor(base)
	view := newGovernanceReadView(base.Root, NativeFiles())
	child := reader.openProducer(reader.producerInputs(view, "closeout"))
	if child.Federation.ProjectID != "local" || child.Federation.Resolver.Authorize("peer") || !child.Federation.Resolver.Authorize("local") {
		t.Fatal("producer changed project authority")
	}
	if child.capture.inventory != base.capture.inventory || child.capture.policy.at != &now || !reflect.DeepEqual(child.capture.policy.ancestors, base.capture.policy.ancestors) {
		t.Fatal("producer lost its inventory, clock or closeout ancestry")
	}
	if child.capture.view != nil {
		t.Fatal("producer inherited a review traversal or diagnostic")
	}
	if base.capture.view == nil {
		t.Fatal("producer cleared parent state")
	}
}

// Fixture entry points for a single fresh proof. Production callers thread
// their current traversal through the corresponding constructors.
func receiptLookupFor(s ProjectRead) receiptLookup { return receiptLookupInWalk(s, proofWalk{}) }

func reviewAssuranceReaderFor(s ProjectRead) reviewAssuranceReader {
	return reviewAssuranceReaderInWalk(s, proofWalk{})
}

func scopeEvidenceFor(s ProjectRead) scopeEvidence { return scopeEvidenceInWalk(s, proofWalk{}) }

func manifestReaderFor(s ProjectRead) manifestReader { return manifestReaderInWalk(s, proofWalk{}) }

func reviewStandingFor(s ProjectRead) reviewStanding { return reviewStandingInWalk(s, proofWalk{}) }

func scopeLifecycleFor(s ProjectRead) scopeLifecycle { return scopeLifecycleInWalk(s, proofWalk{}) }

func reviewConclusionReaderFor(s ProjectRead) reviewConclusionReader {
	return reviewConclusionReaderInWalk(s, proofWalk{})
}

func bundleInputsFor(s ProjectRead) bundleInputReader { return bundleInputsInWalk(s, proofWalk{}) }

func bundleViewFor(s ProjectRead) bundleInputView { return bundleViewInWalk(s, proofWalk{}) }

func reuseFor(s ProjectRead) reviewReuseEvaluator { return reuseInWalk(s, proofWalk{}) }

func attestationAuthorityFor(s ProjectRead) attestationAuthority {
	return attestationAuthorityInWalk(s, proofWalk{})
}

func verificationFor(s ProjectRead) bundleVerification { return verificationInWalk(s, proofWalk{}) }

func TestBoundCataloguesReopenAfterReview(t *testing.T) {
	root := t.TempDir()
	add := func(slug string) {
		qualifiedFile(t, root, "policy/settings.json", `{"version":"`+slug+`"}`)
		governanceWrite(t, root, slug+".md", "---\nslug: "+slug+"\nstatus: in-progress\n---\n")
	}
	add("first")
	var check func(string, int)
	err := WithReviewOperationView(ProjectRead{Root: root}, func(v ProjectRead) {
		settings := SettingsReader(v)
		debt := debtReaderFor(v)
		dependencies := specDependencyReaderFor(v)
		acceptance := acceptanceCatalogueFor(v)
		transfer := transferProject(v)
		action := actionSourceFor(v)
		check = func(slug string, count int) {
			t.Helper()
			if raw, present, err := settings.ReadRaw(); err != nil || !present || string(raw) != `{"version":"`+slug+`"}` {
				t.Fatalf("settings read: %q present=%v err=%v", raw, present, err)
			}
			members, present, err := settings.Members()
			if err != nil || !present || len(members) != count {
				t.Fatalf("settings members %v, present=%v, err=%v", members, present, err)
			}
			statuses, err := dependencies.specStatuses()
			if err != nil || len(statuses) != count || statuses[slug] != "in-progress" {
				t.Fatalf("statuses %v, err=%v", statuses, err)
			}
			specs, err := debt.listSpecs("", "")
			if err != nil || len(specs) != count {
				t.Fatalf("debt list %v, err=%v", specs, err)
			}
			for name, get := range map[string]func(string) (*Spec, error){
				"debt": debt.spec, "dependencies": dependencies.spec,
				"acceptance": acceptance.spec, "transfer": func(slug string) (*Spec, error) {
					got, err := transfer.Spec(slug)
					return &Spec{Slug: got.Slug}, err
				}, "action": action.spec,
			} {
				got, err := get(slug)
				if err != nil || got == nil || got.Slug != slug {
					t.Fatalf("%s lookup %s: %v %v", name, slug, got, err)
				}
			}
		}
		check("first", 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	add("second")
	check("second", 2)
}
