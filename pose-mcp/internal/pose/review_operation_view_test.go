package pose

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type reviewViewCountingFiles struct {
	Files
	mu          sync.Mutex
	reads       int
	specReads   int
	specBytes   int
	headerBytes int
	fail        string
}

func (f *reviewViewCountingFiles) ReadFile(path string) ([]byte, error) {
	if strings.Contains(filepath.ToSlash(path), "/.pose/specs/") {
		f.mu.Lock()
		f.specReads++
		f.mu.Unlock()
	}
	if strings.Contains(filepath.ToSlash(path), "/.pose/review-bundles/") {
		f.mu.Lock()
		f.reads++
		f.mu.Unlock()
	}
	if filepath.Base(path) == f.fail {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	}
	raw, err := f.Files.ReadFile(path)
	f.mu.Lock()
	if strings.Contains(filepath.ToSlash(path), "/.pose/specs/") {
		f.specBytes += len(raw)
	}
	if strings.Contains(filepath.ToSlash(path), "/.pose/review-bundles/") {
		f.headerBytes += len(raw)
	}
	f.mu.Unlock()
	return raw, err
}

func (f *reviewViewCountingFiles) Open(path string) (fs.File, error) {
	rel := filepath.ToSlash(path)
	if strings.Contains(rel, "/.pose/specs/") && filepath.Ext(path) == ".md" {
		f.mu.Lock()
		f.specReads++
		f.mu.Unlock()
	}
	if strings.Contains(rel, "/.pose/review-bundles/") && strings.HasSuffix(rel, ".json") {
		f.mu.Lock()
		f.reads++
		f.mu.Unlock()
	}
	if filepath.Base(path) == f.fail {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	}
	file, err := f.Files.Open(path)
	if err != nil {
		return nil, err
	}
	return &reviewViewCountingOpenFile{File: file, count: func(n int) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if strings.Contains(filepath.ToSlash(path), "/.pose/specs/") {
			f.specBytes += n
		}
		if strings.Contains(filepath.ToSlash(path), "/.pose/review-bundles/") {
			f.headerBytes += n
		}
	}}, nil
}

type reviewViewCountingOpenFile struct {
	fs.File
	count func(int)
}

func (f *reviewViewCountingOpenFile) ReadDir(n int) ([]fs.DirEntry, error) {
	reader, ok := f.File.(interface {
		ReadDir(int) ([]fs.DirEntry, error)
	})
	if !ok {
		return nil, &os.PathError{Op: "readdir", Path: ".", Err: os.ErrInvalid}
	}
	return reader.ReadDir(n)
}

func (f *reviewViewCountingOpenFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	if n > 0 && f.count != nil {
		f.count(n)
	}
	return n, err
}

func TestReviewOperationViewSpecCatalogueReuseAndBodiesShareOneCapture(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 6; i++ {
		governanceWrite(t, root, fmt.Sprintf("sample-%d.md", i), fmt.Sprintf("---\nslug: sample-%d\nstatus: draft\ncomponents: api\ndepends_on: other\n---\n\n# Sample\n\nbody %d\n", i, i))
	}
	files := &reviewViewCountingFiles{Files: NativeFiles()}
	store := Store{Root: root, FS: files}
	err := WithReviewOperationView(store, func(shared Store) {
		for repetition := 0; repetition < 2; repetition++ {
			for i := 0; i < 6; i++ {
				sp, err := Specs(shared).Get(fmt.Sprintf("sample-%d", i))
				if err != nil || !strings.Contains(sp.Body, fmt.Sprintf("body %d", i)) {
					t.Fatalf("lost body: %+v %v", sp, err)
				}
			}
		}
		if files.specReads != 6 {
			t.Fatalf("spec reads=%d want one captured read for each of six specs", files.specReads)
		}
		listed, err := Specs(shared).List("draft", "api")
		if err != nil || len(listed) != 6 {
			t.Fatalf("filter changed: %+v %v", listed, err)
		}
		listed[0].DependsOn[0] = "mutated"
		again, err := Specs(shared).List("draft", "api")
		if err != nil || again[0].DependsOn[0] != "other" {
			t.Fatalf("metadata alias: %+v %v", again, err)
		}
		if empty, err := Specs(shared).List("done", ""); err != nil || len(empty) != 0 {
			t.Fatalf("status filter changed: %+v %v", empty, err)
		}
		if _, err := Specs(shared).Get("missing"); err == nil {
			t.Fatal("missing slug selected")
		}
		if files.specReads != 6 {
			t.Fatalf("metadata lookup reread captured corpus: %d", files.specReads)
		}
	})
	if err != nil || files.specReads != 12 {
		t.Fatalf("capture/final audit reads=%d want12 err=%v", files.specReads, err)
	}
	t.Logf("producer=spec-catalogue specs=6 successful_body_queries=12 shared_capture_and_audit_readfile_calls=%d readfile_returned_bytes=%d", files.specReads, files.specBytes)
}

func TestReviewOperationViewSpecCatalogueChanges(t *testing.T) {
	for _, mutation := range []string{"body", "metadata", "duplicate", "delete", "foreign", "body-ABA"} {
		t.Run(mutation, func(t *testing.T) {
			root := t.TempDir()
			original := "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n\nbody\n"
			governanceWrite(t, root, "sample.md", original)
			var bodyABAModTime time.Time
			err := WithReviewOperationView(Store{Root: root}, func(shared Store) {
				if _, err := Specs(shared).Get("sample"); err != nil {
					t.Fatal(err)
				}
				switch mutation {
				case "body":
					governanceWrite(t, root, "sample.md", original+"changed\n")
				case "body-ABA":
					info, err := os.Stat(filepath.Join(root, ".pose/specs/sample.md"))
					if err != nil {
						t.Fatal(err)
					}
					bodyABAModTime = info.ModTime()
					governanceWrite(t, root, "sample.md", original+"changed\n")
				case "metadata":
					governanceWrite(t, root, "sample.md", strings.ReplaceAll(original, "draft", "done"))
				case "duplicate":
					governanceWrite(t, root, "2026-11-03-sample.md", original)
				case "delete":
					if err := os.Remove(filepath.Join(root, ".pose/specs/sample.md")); err != nil {
						t.Fatal(err)
					}
				case "foreign":
					outside := filepath.Join(t.TempDir(), "outside.md")
					if err := os.WriteFile(outside, []byte(original+"external sentinel\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					path := filepath.Join(root, ".pose/specs/sample.md")
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(outside, path); err != nil {
						t.Fatal(err)
					}
					if sp, err := Specs(shared).Get("sample"); err != nil || sp == nil || strings.Contains(sp.Body, "external sentinel") {
						t.Fatalf("operation did not retain only its captured spec bytes: %+v %v", sp, err)
					}
				}
				if mutation == "body-ABA" {
					if sp, err := Specs(shared).Get("sample"); err != nil || sp == nil || !strings.Contains(sp.Body, "body") {
						t.Fatalf("second consumer did not receive the operation's captured body: %+v %v", sp, err)
					}
					governanceWrite(t, root, "sample.md", original)
					if err := os.Chtimes(filepath.Join(root, ".pose/specs/sample.md"), bodyABAModTime, bodyABAModTime); err != nil {
						t.Fatal(err)
					}
				}
			})
			if mutation == "body-ABA" {
				// The operation serves one captured body and the final bytes match
				// it. An external A→B→A transition leaves no observable evidence;
				// this read-only view does not claim transition fencing.
				if err != nil {
					t.Fatalf("final content-equivalent view was refused: %v", err)
				}
				return
			}
			if err == nil || (!strings.Contains(err.Error(), "review inputs changed") && !strings.Contains(err.Error(), "review input closure is unknown")) {
				t.Fatalf("mutation %s accepted: %v", mutation, err)
			}
		})
	}
}

func TestReviewOperationViewAuditsConsumedGovernanceReadViewInputs(t *testing.T) {
	root := t.TempDir()
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	original := "{\"schema_version\":1}\n"
	if err := os.MkdirAll(filepath.Dir(policyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(policyPath, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	err := WithReviewOperationView(Store{Root: root}, func(shared Store) {
		if _, err := ReviewSettingsFor(shared.Root, shared.FS).GetReviewPolicy(); err != nil {
			t.Fatalf("read review policy: %v", err)
		}
		if err := os.WriteFile(policyPath, []byte("{\"schema_version\":1,\"enabled\":true}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "review inputs changed") {
		t.Fatalf("a consumed policy mutation escaped the shared read-view audit: %v", err)
	}

	stableErr := WithReviewOperationView(Store{Root: root}, func(shared Store) {
		if _, err := ReviewSettingsFor(shared.Root, shared.FS).GetReviewPolicy(); err != nil {
			t.Fatalf("read stable review policy: %v", err)
		}
	})
	if stableErr != nil {
		t.Fatalf("stable consumed input failed finalization: %v", stableErr)
	}
	if _, err := os.Stat(policyPath); err != nil {
		t.Fatalf("test policy was not preserved: %v", err)
	}
}

func TestPublicReviewCheckStartsFreshViewForEscapedStore(t *testing.T) {
	root, store := reviewFixture(t)
	var escaped Store
	if err := WithReviewOperationView(store, func(shared Store) {
		escaped = shared
		if _, _, err := loadReviewPolicy(shared.Root, FilesOrNative(shared.FS)); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":false}`)
	evaluation, err := ReviewChecks(escaped).ReviewCheck("spec:alpha")
	if err != nil {
		t.Fatal(err)
	}
	if evaluation.PolicyEnabled || evaluation.Required || evaluation.ReadView == nil || evaluation.ReadView.Freshness != ReadViewFreshnessCurrent {
		t.Fatalf("escaped finalized bytes served as a new review operation: %+v", evaluation)
	}
}

func TestReviewOperationViewAttributesGitStatusToConsumer(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"source.go": "package source\n"})
	err := WithReviewOperationView(Store{Root: root}, func(shared Store) {
		changed, detail := reviewBundleWorkingTreeChangeIn(FilesOrNative(shared.FS), root, "source.go")
		if changed || detail != "" {
			t.Fatalf("clean source reported changed: changed=%v detail=%q", changed, detail)
		}
		if err := os.WriteFile(filepath.Join(root, "source.go"), []byte("package source\nfunc Changed() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "review input") {
		t.Fatalf("a changed Git input attributed only to the helper escaped the consumer audit: %v", err)
	}
}

func TestReviewOperationViewSpecCatalogueFallbackAndRetirement(t *testing.T) {
	root := t.TempDir()
	first := "---\nslug: first\nstatus: draft\n---\n\n# First\n\nbody\n"
	late := strings.ReplaceAll(first, "first", "late")
	governanceWrite(t, root, "first.md", first)
	governanceWrite(t, root, "late.md", late)
	store := Store{Root: root}
	for _, budget := range []string{"records", "text"} {
		t.Run(budget, func(t *testing.T) {
			view := &reviewOperationView{root: root, files: NativeFiles(), maxRecords: 100, maxRetainedText: 10000}
			if budget == "records" {
				view.maxRecords = 1
			} else {
				view.maxRetainedText = 1
			}
			err := view.run(func() {
				shared := bindReviewOperation(store, view)
				sp, err := Specs(shared).Get("late")
				want, oldErr := Specs(store).Get("late")
				if err != nil || oldErr != nil || !reflect.DeepEqual(sp, want) {
					t.Fatalf("fallback lost later spec: %+v %v", sp, err)
				}
			})
			if err != nil || !view.specFallback || view.specEntries != nil || view.specBodySeen != nil {
				t.Fatalf("partial metadata retained: %+v %v", view, err)
			}
		})
	}
	prior := withSpecSnapshot(store)
	if _, err := Specs(prior).List("", ""); err != nil {
		t.Fatal(err)
	}
	var escaped Store
	err := WithReviewOperationView(prior, func(shared Store) {
		escaped = shared
		if _, err := Specs(shared).Get("first"); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	governanceWrite(t, root, "first.md", strings.ReplaceAll(first, "draft", "done"))
	sp, err := Specs(escaped).Get("first")
	if err != nil || sp.Status != "done" {
		t.Fatalf("retired view retained old metadata: %+v %v", sp, err)
	}
}

func TestReviewOperationViewUnkeyedFallbackDropsEarlierAdvisorySnapshot(t *testing.T) {
	root := t.TempDir()
	original := "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n"
	governanceWrite(t, root, "sample.md", original)
	prior := withSpecSnapshot(Store{Root: root})
	if specs, err := Specs(prior).List("draft", ""); err != nil || len(specs) != 1 {
		t.Fatalf("bad prior snapshot: %+v %v", specs, err)
	}
	governanceWrite(t, root, "sample.md", strings.ReplaceAll(original, "draft", "done"))
	prior.FS = nonComparableReviewFiles{Files: NativeFiles(), marker: []string{"unkeyed"}}
	prior.review.reuse = newReviewReuseTraversal()
	prior.capture.view = &reviewOperationView{}
	err := WithReviewOperationView(prior, func(shared Store) {
		if shared.capture.snapshots.specs != nil || shared.review.reuse != nil || shared.capture.view != nil {
			t.Fatal("earlier operation state reached live fallback")
		}
		specs, err := Specs(shared).List("done", "")
		if err != nil || len(specs) != 1 {
			t.Fatalf("live fallback used earlier metadata: %+v %v", specs, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewOperationViewSpecCatalogueLayoutsAndDuplicates(t *testing.T) {
	for _, layout := range []string{"flat", "nested", "split", "duplicate"} {
		t.Run(layout, func(t *testing.T) {
			root := t.TempDir()
			text := "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n\nbody\n"
			switch layout {
			case "flat":
				governanceWrite(t, root, "sample.md", text)
			case "nested":
				governanceWrite(t, root, "2026-11-03-sample/spec.md", text)
			case "split":
				governanceWrite(t, root, "sample/INTENT.md", "# Sample\n\nintent\n")
				governanceWrite(t, root, "sample/STATUS.md", "draft\n")
			case "duplicate":
				governanceWrite(t, root, "sample.md", text)
				governanceWrite(t, root, "2026-11-03-sample.md", text)
			}
			store := Store{Root: root}
			want, oldErr := Specs(store).Get("sample")
			err := WithReviewOperationView(store, func(shared Store) {
				got, err := Specs(shared).Get("sample")
				if viewError(err) != viewError(oldErr) || !reflect.DeepEqual(got, want) {
					t.Fatalf("layout %s changed result: %+v %v vs %+v %v", layout, got, err, want, oldErr)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func viewWrite(t *testing.T, root, name, text string) {
	t.Helper()
	writeReviewFixture(t, root, ".pose/review-bundles/"+name, text)
}

func viewError(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func TestReviewOperationViewCoverageAndStrictLoadParity(t *testing.T) {
	root := t.TempDir()
	records := []string{
		`{"schema_version":999,"payload":{"scope":{"ref":"spec:other"}},"unknown":"ignored only by another scope"}`,
		`{"payload":{"scope":{"ref":"spec:owned"}},"broken":`,
		`{"payload":{"scope":{"ref":"spec:owned","ref":"spec:owned"}}}`,
		`{"payload":{}}`,
		`{"payload":{"scope":{"ref":"spec:owned"}}} {}`,
		`{"payload":{"scope":{"ref":"spec:owned"},"scope":{"ref":"spec:other"}}}`,
		`{"payload":{"scope":{"re\u0066":"spec:other"}}}`,
		`{"payload":{"scope":{"ref":"spec:other"}}}`,
	}
	for i, raw := range records {
		viewWrite(t, root, fmt.Sprintf("rvb-%016x.json", i), raw)
	}
	fail := "rvb-ffffffffffffffff.json"
	viewWrite(t, root, fail, `{}`)
	files := &reviewViewCountingFiles{Files: NativeFiles(), fail: fail}
	store := Store{Root: root, FS: files}
	scopes := []string{"spec:absent", "spec:owned", "spec:other", ""}
	wants := make([]ReviewBundlesRead, len(scopes))
	errors := make([]string, len(scopes))
	for i, scope := range scopes {
		var err error
		wants[i], err = ReviewArchiveFor(store).ReadReviewBundles(scope)
		errors[i] = viewError(err)
	}
	err := WithReviewOperationView(store, func(shared Store) {
		for repetition := 0; repetition < 2; repetition++ {
			for i, scope := range scopes {
				got, err := ReviewArchiveFor(shared).ReadReviewBundles(scope)
				if viewError(err) != errors[i] || !reflect.DeepEqual(got, wants[i]) {
					t.Fatalf("scope %q changed read: got=%+v err=%v want=%+v err=%s", scope, got, err, wants[i], errors[i])
				}
				if len(got.Coverage.Losses) > 0 {
					got.Coverage.Losses[0].Detail = "caller mutation"
				}
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewOperationViewCapturesEachHeaderOnce(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 6; i++ {
		viewWrite(t, root, fmt.Sprintf("rvb-%016x.json", i), `{"payload":{"scope":{"ref":"spec:other"}}}`)
	}
	files := &reviewViewCountingFiles{Files: NativeFiles()}
	store := Store{Root: root, FS: files}
	err := WithReviewOperationView(store, func(shared Store) {
		for i := 0; i < 4; i++ {
			got, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent")
			if err != nil || len(got.Bundles) != 0 || len(got.Coverage.Losses) != 0 {
				t.Fatalf("lost unrelated coverage: %+v %v", got, err)
			}
		}
		if files.reads != 6 {
			t.Fatalf("headers read %d times, want 6", files.reads)
		}
	})
	if err != nil || files.reads != 12 {
		t.Fatalf("capture/final audit reads=%d err=%v", files.reads, err)
	}
	t.Logf("producer=bundle-headers records=6 scope_queries=4 capture_and_audit_readfile_calls=%d readfile_returned_bytes=%d", files.reads, files.headerBytes)
}

func TestReviewOperationViewBudgetFallback(t *testing.T) {
	root := t.TempDir()
	viewWrite(t, root, "rvb-0000000000000000.json", `{"payload":{"scope":{"ref":"spec:other"}}}`)
	viewWrite(t, root, "rvb-ffffffffffffffff.json", `{"payload":{"scope":{"ref":"spec:owned"}},"broken":`)
	store := Store{Root: root}
	want, err := ReviewArchiveFor(store).ReadReviewBundles("spec:owned")
	if err != nil || len(want.Coverage.Losses) != 1 {
		t.Fatalf("bad fixture: %+v %v", want, err)
	}
	for _, budget := range []string{"records", "input", "text"} {
		t.Run(budget, func(t *testing.T) {
			view := &reviewOperationView{root: root, files: NativeFiles(), maxRecords: 100, maxInputBytes: 100000, maxRetainedText: 100000}
			switch budget {
			case "records":
				view.maxRecords = 1
			case "input":
				view.maxInputBytes = 1
			case "text":
				view.maxRetainedText = 1
			}
			err := view.run(func() {
				shared := bindReviewOperation(store, view)
				for i := 0; i < 2; i++ {
					got, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:owned")
					if err != nil || !reflect.DeepEqual(got, want) {
						t.Fatalf("budget dropped later loss: %+v %v", got, err)
					}
				}
			})
			if err != nil || !view.fallback || view.headers != nil {
				t.Fatalf("partial cache retained: fallback=%v headers=%v err=%v", view.fallback, view.headers, err)
			}
		})
	}
}

func TestReviewOperationViewChangedInputs(t *testing.T) {
	for _, mutation := range []string{"rewrite", "append", "delete", "directory", "initially-absent"} {
		t.Run(mutation, func(t *testing.T) {
			root := t.TempDir()
			name := "rvb-0000000000000000.json"
			original := `{"payload":{"scope":{"ref":"spec:other"}}}`
			if mutation != "initially-absent" {
				viewWrite(t, root, name, original)
			}
			store := Store{Root: root}
			err := WithReviewOperationView(store, func(shared Store) {
				if _, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent"); err != nil {
					t.Fatal(err)
				}
				switch mutation {
				case "rewrite":
					path := filepath.Join(root, ".pose/review-bundles", name)
					info, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					viewWrite(t, root, name, strings.ReplaceAll(original, "other", "owned"))
					if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
						t.Fatal(err)
					}
				case "append", "initially-absent":
					viewWrite(t, root, "rvb-ffffffffffffffff.json", original)
				case "delete":
					if err := os.Remove(filepath.Join(root, ".pose/review-bundles", name)); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.RemoveAll(filepath.Join(root, ".pose/review-bundles")); err != nil {
						t.Fatal(err)
					}
				}
			})
			if err == nil || !strings.Contains(err.Error(), "review inputs changed") {
				t.Fatalf("mutation accepted: %v", err)
			}
		})
	}
}

func TestReviewOperationViewBindingAndRetirement(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	name := "rvb-0000000000000000.json"
	viewWrite(t, root, name, `{"payload":{"scope":{"ref":"spec:other"}}}`)
	viewWrite(t, other, name, `{"payload":{"scope":{"ref":"spec:owned"}},"broken":`)
	store := Store{Root: root}
	var escaped Store
	err := WithReviewOperationView(store, func(shared Store) {
		escaped = shared
		if _, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent"); err != nil {
			t.Fatal(err)
		}
		foreign := shared
		foreign.Root = other
		got, err := ReviewArchiveFor(foreign).ReadReviewBundles("spec:owned")
		if !errors.Is(err, errGovernanceReadViewOutsideRoot) || len(got.Bundles) != 0 || len(got.Coverage.Losses) != 0 {
			t.Fatalf("borrowed another root's read view: %+v %v", got, err)
		}
		preview := NewPreviewFiles(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC))
		if err := preview.WriteFile(filepath.Join(root, ".pose/review-bundles", name), []byte(`{"payload":{}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		staged := shared
		staged.FS = preview
		got, err = ReviewArchiveFor(staged).ReadReviewBundles("spec:absent")
		if !errors.Is(err, errGovernanceReadViewOutsideRoot) || len(got.Bundles) != 0 || len(got.Coverage.Losses) != 0 {
			t.Fatalf("borrowed another filesystem's read view: %+v %v", got, err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "Store context") {
		t.Fatalf("context borrowing did not withhold the operation result: %v", err)
	}
	viewWrite(t, root, name, `{"payload":{}}`)
	got, err := ReviewArchiveFor(escaped).ReadReviewBundles("spec:absent")
	if err != nil || len(got.Coverage.Losses) != 1 {
		t.Fatalf("escaped store retained observations: %+v %v", got, err)
	}
}

func TestReviewOperationViewParallelTraversalIsolation(t *testing.T) {
	_, store := reviewBundleFixture(t)
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	want, err := ReviewArchiveFor(store).ReadReviewBundles("spec:backend")
	if err != nil || len(want.Bundles) != 1 {
		t.Fatalf("invalid fixture: %+v %v", want, err)
	}
	store.review.reuse = newReviewReuseTraversal()
	wantSpec, err := Specs(store).Get("backend")
	if err != nil {
		t.Fatal(err)
	}
	err = WithReviewOperationView(store, func(shared Store) {
		var wg sync.WaitGroup
		traversals := make(chan *reviewReuseTraversal, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				worker := reviewOperation(shared)
				traversals <- worker.review.reuse
				sp, specErr := Specs(worker).Get("backend")
				if specErr != nil || !reflect.DeepEqual(sp, wantSpec) {
					t.Errorf("parallel spec read differed: %+v %v", sp, specErr)
				}
				got, err := ReviewArchiveFor(worker).ReadReviewBundles("spec:backend")
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("parallel read differed: %+v %v", got, err)
				}
			}()
		}
		wg.Wait()
		close(traversals)
		seen := map[*reviewReuseTraversal]bool{}
		for traversal := range traversals {
			if traversal == nil || seen[traversal] {
				t.Error("workers shared traversal state")
			}
			seen[traversal] = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewOperationViewSpecCatalogueAvailability(t *testing.T) {
	for _, create := range []bool{false, true} {
		t.Run(fmt.Sprint(create), func(t *testing.T) {
			root := t.TempDir()
			err := WithReviewOperationView(Store{Root: root}, func(shared Store) {
				if _, err := Specs(shared).List("", ""); err == nil {
					t.Fatal("missing catalogue accepted")
				}
				if create {
					governanceWrite(t, root, "sample.md", "---\nslug: sample\nstatus: draft\n---\n\n# Sample\n")
				}
			})
			if (err != nil) != create {
				t.Fatalf("availability disposition changed: create=%v err=%v", create, err)
			}
		})
	}
}

type nonComparableReviewFiles struct {
	Files
	marker []string
}

type reviewFilesEnvelope struct{ Files }

func TestReviewOperationViewContextBindingAndUnkeyedFiles(t *testing.T) {
	root := t.TempDir()
	viewWrite(t, root, "rvb-0000000000000000.json", `{"payload":{"scope":{"ref":"spec:other"}}}`)
	files := &reviewViewCountingFiles{Files: NativeFiles()}
	store := Store{Root: root, FS: files}
	err := WithReviewOperationView(store, func(shared Store) {
		if _, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent"); err != nil {
			t.Fatal(err)
		}
		if files.reads != 1 {
			t.Fatalf("initial capture reads=%d", files.reads)
		}
		project := shared
		project.Federation.ProjectID = "different"
		if _, err := ReviewArchiveFor(project).ReadReviewBundles("spec:absent"); !errors.Is(err, errGovernanceReadViewOutsideRoot) {
			t.Fatalf("changed project borrowed the captured view: %v", err)
		}
		resolver := shared
		resolver.Federation.Resolver = &ArtifactResolver{}
		if _, err := ReviewArchiveFor(resolver).ReadReviewBundles("spec:absent"); !errors.Is(err, errGovernanceReadViewOutsideRoot) {
			t.Fatalf("changed resolver borrowed the captured view: %v", err)
		}
		if files.reads != 1 {
			t.Fatalf("changed context read from captured bytes: reads=%d", files.reads)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "Store context") {
		t.Fatalf("changed context was not reported by operation finalization: %v", err)
	}
	store.FS = nonComparableReviewFiles{Files: files, marker: []string{"unkeyed"}}
	err = WithReviewOperationView(store, func(shared Store) {
		if shared.capture.view != nil {
			t.Fatal("noncomparable filesystem was assigned a cache identity")
		}
		if _, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent"); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	// The struct type is comparable, but its embedded interface holds a value
	// with a slice. Comparing interfaces must not panic or borrow a cache key.
	store.FS = reviewFilesEnvelope{Files: nonComparableReviewFiles{Files: files, marker: []string{"nested"}}}
	err = WithReviewOperationView(store, func(shared Store) {
		if shared.capture.view != nil {
			t.Fatal("nested noncomparable filesystem assigned a cache key")
		}
		if _, err := ReviewArchiveFor(shared).ReadReviewBundles("spec:absent"); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewOperationViewRetiresAfterPanic(t *testing.T) {
	view := &reviewOperationView{}
	original := withSpecSnapshot(Store{Root: t.TempDir()})
	original.review.reuse = newReviewReuseTraversal()
	scoped := bindReviewOperation(original, view)
	if scoped.capture.view != view || scoped.capture.snapshots.specs != nil || scoped.review.reuse != nil {
		t.Fatal("operation inherited an advisory catalogue or traversal")
	}
	marker := errors.New("worker interrupted")
	defer func() {
		if recover() != marker || !view.closed.Load() {
			t.Fatal("panic was lost or catalogue remained active")
		}
		if original.capture.snapshots.specs == nil || original.review.reuse == nil || original.capture.view != nil {
			t.Fatal("binding changed the original reader")
		}
	}()
	_ = view.run(func() { panic(marker) })
}
