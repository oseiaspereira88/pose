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
	const maxPublic, maxPrivate, maxExtraFields = 0, 0, 4
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]string{"Root": "string", "FS": "Files", "Federation": "ProjectBinding", "capture": "readCapture", "review": "reviewContext", "closeout": "closeoutContext"}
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
							t.Error("Store must not embed extra state")
							extraFields++
						}
						for _, name := range field.Names {
							id, ok := field.Type.(*ast.Ident)
							if !ok || allowed[name.Name] != id.Name {
								t.Errorf("unreviewed Store field or type: %s", name.Name)
							}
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
	reader := reviewReaderFor(s.Root, s.FS, s.capture.view, s.Federation)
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

// Check direct Store parameters in every platform file. A binding passed to
// another operation may carry additional state. Only flag parameters whose
// uses are entirely accounted for by Root and FS (including unused ones).
func TestStoreParameterScope(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob("../*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		// Resolve local identifiers so shadowed names do not count as uses.
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		pkg := ""
		if filepath.Base(filepath.Dir(path)) != "pose" {
			for _, imp := range file.Imports {
				if strings.Trim(imp.Path.Value, "\"") == "github.com/harne8/pose-mcp/internal/pose" {
					pkg = "pose"
					if imp.Name != nil {
						pkg = imp.Name.Name
					}
				}
			}
			if pkg == "" {
				continue
			}
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			checkStoreInputs(t, path, pkg, fn.Name.Name, fn.Type.Params, fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.FuncLit)
				if !ok {
					return true
				}
				// Only the guard adapter projects a Store onto its files.
				if pkg == "" && fn.Name.Name == "GuardedFiles" {
					return true
				}
				checkStoreInputs(t, path, pkg, fn.Name.Name+" callback", lit.Type.Params, lit.Body)
				return true
			})
		}
	}
}

func checkStoreInputs(t *testing.T, path, pkg, label string, params *ast.FieldList, body *ast.BlockStmt) {
	t.Helper()
	for _, param := range params.List {
		typ := param.Type
		if ptr, ok := typ.(*ast.StarExpr); ok {
			typ = ptr.X
		}
		if pkg != "" {
			sel, ok := typ.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			prefix, ok := sel.X.(*ast.Ident)
			if !ok || prefix.Name != pkg {
				continue
			}
			typ = sel.Sel
		}
		if id, ok := typ.(*ast.Ident); !ok || id.Name != "Store" {
			continue
		}
		for _, name := range param.Names {
			if name.Name != "_" && onlyProjectFiles(body, name) {
				t.Errorf("%s: %s can replace Store parameter %s with its required inputs", path, label, name)
			}
		}
	}
}

func onlyProjectFiles(body *ast.BlockStmt, param *ast.Ident) bool {
	limited := true
	ast.Inspect(body, func(n ast.Node) bool {
		if !limited {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == param.Obj {
				limited = sel.Sel.Name == "Root" || sel.Sel.Name == "FS"
				return false
			}
		}
		if id, ok := n.(*ast.Ident); ok && id.Obj == param.Obj {
			limited = false
		}
		return limited
	})
	return limited
}

// Check local collections as well as fields, including platform-specific files.
func TestStoreProjectMaps(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var publicSlices int
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		var adapter *ast.FuncDecl
		ast.Inspect(file, func(node ast.Node) bool {
			var element ast.Expr
			switch n := node.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil && n.Name.Name == "WithGovernanceWriteGuard" {
					adapter = n
				}
				return true
			case *ast.MapType:
				element = n.Value
			case *ast.ArrayType:
				element = n.Elt
			default:
				return true
			}
			element = ast.Unparen(element)
			ptr, pointer := element.(*ast.StarExpr)
			if pointer {
				element = ast.Unparen(ptr.X)
			}
			id, ok := element.(*ast.Ident)
			if !ok || id.Name != "Store" {
				return true
			}
			// Two parameters and one result allocation preserve the public contract.
			if a, ok := node.(*ast.ArrayType); ok && a.Len == nil && !pointer && adapter != nil && adapter.Pos() < a.Pos() && a.End() <= adapter.End() {
				publicSlices++
			} else {
				t.Errorf("%s: use project-specific inputs for collections of Store", fset.Position(node.Pos()))
			}
			return true
		})
	}
	if publicSlices > 3 {
		t.Errorf("guard adapter uses %d Store slices, maximum 3", publicSlices)
	}
}
