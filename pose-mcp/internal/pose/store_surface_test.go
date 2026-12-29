package pose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Count every platform, including files excluded by the host's build tags.
// A new capability belongs in its domain. Raising the ceiling requires an
// explicit review of the remaining adapter surface (pose-store-facade-retired).
func TestStoreMethodBudget(t *testing.T) {
	t.Parallel()
	const maxPublic, maxPrivate, maxExtraFields = 0, 0, 8
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var public, private, extraFields, stores int
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.TYPE {
				for _, spec := range group.Specs {
					typ := spec.(*ast.TypeSpec)
					if typ.Name.Name != "Store" {
						continue
					}
					stores++
					st, ok := typ.Type.(*ast.StructType)
					if !ok {
						t.Fatal("expected Store to be a struct")
					}
					for _, field := range st.Fields.List {
						if len(field.Names) == 0 {
							extraFields++
						}
						for _, name := range field.Names {
							if name.Name != "Root" && name.Name != "FS" {
								extraFields++
							}
						}
					}
				}
			}
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			receiver := ast.Unparen(fn.Recv.List[0].Type)
			if ptr, ok := receiver.(*ast.StarExpr); ok {
				receiver = ast.Unparen(ptr.X)
			}
			if id, ok := receiver.(*ast.Ident); ok && id.Name == "Store" {
				if fn.Name.IsExported() {
					public++
				} else {
					private++
				}
			}
		}
	}
	t.Logf("Store: %d methods (%d exported, %d private), %d fields beyond Root and FS", public+private, public, private, extraFields)
	if stores != 1 || public > maxPublic || private > maxPrivate || extraFields > maxExtraFields {
		t.Fatalf("Store exceeds its architecture budget or is missing: %d/%d exported, %d/%d private, %d/%d extra fields", public, maxPublic, private, maxPrivate, extraFields, maxExtraFields)
	}
}

// A reader saved before retirement must not serve the old catalogue or
// consult its fallback after the binding has been closed.
func TestReviewReaderRetirement(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := Store{Root: root}
	v := &reviewOperationView{root: root, files: FilesOrNative(s.FS), specBySlug: map[string]int{"alpha": 0}, specEntries: []Spec{{Slug: "alpha"}}}
	v.specOnce.Do(func() {})
	s.capture.view = v
	reader := reviewReaderFor(s)
	if entries, ok, err := reader.reviewViewSpecs("", ""); err != nil || !ok || len(entries) != 1 {
		t.Fatal(entries, ok, err)
	}
	v.closed.Store(true)
	if entries, ok, err := reader.reviewViewSpecs("", ""); err != nil || ok || entries != nil {
		t.Fatal(entries, ok, err)
	}
	if spec, ok, err := reader.reviewViewSpec("alpha", nil); err != nil || ok || spec != nil {
		t.Fatal(spec, ok, err)
	}
}

func TestReviewAttemptLedgerRejectsIncompleteRead(t *testing.T) {
	t.Parallel()
	ledger := reviewAttemptLedger{readRuns: func(id string) ([]ReviewRun, []string, error) {
		if id != "rvb-ledger" {
			t.Fatal(id)
		}
		return nil, []string{"lost witness"}, nil
	}}
	attempts, count, err := ledger.reviewAttemptAdmission(attemptLedgerPlan())
	if err == nil || !strings.Contains(err.Error(), "lost witness") || count != 0 || attempts != nil {
		t.Fatal(attempts, count, err)
	}
}

func TestReviewReuseWithoutSourcesDoesNotStartTraversal(t *testing.T) {
	t.Parallel()
	evaluator := reviewReuseEvaluator{begin: func() reviewReuseEvaluator {
		t.Fatal("no sources require a clock or traversal")
		return reviewReuseEvaluator{}
	}}
	if blockers, disclosures := evaluator.evaluateReviewReuse(ReviewBundle{}, ReviewAttestation{}, true); blockers != nil || disclosures != nil {
		t.Fatal(blockers, disclosures)
	}
}
