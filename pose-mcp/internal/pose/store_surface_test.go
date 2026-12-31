package pose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Count every platform, including files excluded by the host's build tags.
// A new capability belongs in its domain. Raising the ceiling requires an
// explicit review of the remaining adapter surface (pose-store-facade-retired).
func TestStoreMethodBudget(t *testing.T) {
	t.Parallel()
	const maxPublic, maxPrivate, maxExtraFields = 0, 0, 0
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]string{"Root": "string", "FS": "Files"}
	var public, private, extraFields, stores, fields int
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
							fields++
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
			if id, ok := receiver.(*ast.Ident); ok && bindingName(id.Name) {
				if fn.Name.IsExported() {
					public++
				} else {
					private++
				}
			}
		}
	}
	t.Logf("Store: %d methods (%d exported, %d private), %d fields beyond Root and FS", public+private, public, private, extraFields)
	if stores != 1 || fields != len(allowed) || public > maxPublic || private > maxPrivate || extraFields > maxExtraFields {
		t.Fatalf("Store exceeds its architecture budget or is missing: %d/%d exported, %d/%d private, %d/%d extra fields", public, maxPublic, private, maxPrivate, extraFields, maxExtraFields)
	}
}

// A reader saved before retirement must not serve the old catalogue or
// consult its fallback after the binding has been closed.
func TestReviewReaderRetirement(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := ProjectRead{Root: root}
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

func walkStoreSources(t *testing.T, check func(*testing.T, string, string, *ast.File)) {
	t.Helper()
	var paths []string
	if err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			paths = append(paths, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		// Resolve local identifiers so shadowed names do not count as uses.
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkDomainImports(t, path, file)
		pkg := ""
		if filepath.Dir(path) != filepath.Join("..", "pose") {
			for _, imp := range file.Imports {
				if strings.Trim(imp.Path.Value, "\"\x60") == internalPath+"pose" {
					pkg = "pose"
					if imp.Name != nil {
						pkg = imp.Name.Name
					}
				}
			}
			if pkg == "." {
				t.Errorf("%s: dot import hides Store", path)
			}
			if pkg == "" {
				continue
			}
		}
		check(t, path, pkg, file)
	}
}

func TestStoreProjectMaps(t *testing.T) {
	t.Parallel()
	walkStoreSources(t, checkStoreTypes)
}

// Check direct and readInput-constrained parameters in every platform file. A binding passed to
// another operation may carry additional state. Only flag parameters whose
// uses are accounted for by Root, FS and at most one imported service.
func TestStoreParameterScope(t *testing.T) {
	t.Parallel()
	walkStoreSources(t, func(t *testing.T, path, pkg string, file *ast.File) {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			checkStoreInputs(t, path, pkg, fn.Name.Name, fn.Type.TypeParams, fn.Type.Params, fn.Body, false)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.FuncLit)
				if !ok {
					return true
				}
				// Only the guard adapter projects a Store onto its files.
				if pkg == "" && fn.Name.Name == "GuardedFiles" {
					return true
				}
				// Public callback signatures receive the binding after capture or locking.
				// Check projections here, but permit constructing the service inside.
				checkStoreInputs(t, path, pkg, fn.Name.Name+" callback", fn.Type.TypeParams, lit.Type.Params, lit.Body, true)
				return true
			})
		}
	})
}

func checkStoreInputs(t *testing.T, path, pkg, label string, typeParams, params *ast.FieldList, body *ast.BlockStmt, callback bool) {
	t.Helper()
	for _, param := range params.List {
		typ := ast.Unparen(param.Type)
		if ptr, ok := typ.(*ast.StarExpr); ok {
			typ = ast.Unparen(ptr.X)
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
		if id, ok := typ.(*ast.Ident); !ok || !(bindingName(id.Name) || pkg == "" && constrainedReadInput(id, typeParams)) {
			continue
		}
		for _, name := range param.Names {
			adapter := pkg
			if callback {
				adapter = ""
			}
			if name.Name != "_" && narrowStoreInput(body, name, adapter) {
				t.Errorf("%s: %s can replace Store parameter %s with its required inputs", path, label, name)
			}
		}
	}
}

// Resolve the constraint through the declaration, independent of the type
// parameter spelling. A same-named local type must not match.
func constrainedReadInput(id *ast.Ident, params *ast.FieldList) bool {
	if id.Obj == nil || params == nil {
		return false
	}
	for _, field := range params.List {
		constraint, ok := ast.Unparen(field.Type).(*ast.Ident)
		if !ok || constraint.Name != "readInput" || constraint.Obj != nil {
			continue
		}
		for _, name := range field.Names {
			if id.Obj == name.Obj {
				return true
			}
		}
	}
	return false
}

// Follow simple local copies by object identity, including shadowing in closures.
// Unknown uses (including reassignment) conservatively count as a full binding.
func narrowStoreInput(body *ast.BlockStmt, param *ast.Ident, pkg string) bool {
	var service string
	aliases := map[*ast.Object]bool{param.Obj: true}
	// projectRead preserves the binding. Only unwrap the package function,
	// never a local replacement or a call whose result is passed on intact.
	readsAlias := func(expr ast.Expr) bool {
		expr = ast.Unparen(expr)
		if call, ok := expr.(*ast.CallExpr); ok && pkg == "" && len(call.Args) == 1 {
			target := ast.Unparen(call.Fun)
			if inst, ok := target.(*ast.IndexExpr); ok {
				target = ast.Unparen(inst.X)
			}
			fun, ok := target.(*ast.Ident)
			if !ok || fun.Name != "projectRead" || fun.Obj != nil {
				return false
			}
			expr = ast.Unparen(call.Args[0])
		}
		id, ok := expr.(*ast.Ident)
		return ok && aliases[id.Obj]
	}
	isCopy := func(lhs, rhs ast.Expr) bool {
		dst, ok := lhs.(*ast.Ident)
		if ok && dst.Obj != nil && readsAlias(rhs) {
			aliases[dst.Obj] = true
			return true
		}
		return false
	}
	limited := true
	ast.Inspect(body, func(n ast.Node) bool {
		if !limited {
			return false
		}
		switch v := n.(type) {
		case *ast.CallExpr:
			// A single service can be supplied directly by the adapter's caller.
			sel, ok := v.Fun.(*ast.SelectorExpr)
			if pkg != "" && ok && len(v.Args) == 1 {
				prefix, qualified := sel.X.(*ast.Ident)
				arg, direct := ast.Unparen(v.Args[0]).(*ast.Ident)
				if qualified && prefix.Name == pkg && prefix.Obj == nil && direct && aliases[arg.Obj] {
					limited = service == "" || service == sel.Sel.Name
					service = sel.Sel.Name
					return false
				}
			}
		case *ast.AssignStmt:
			if v.Tok == token.DEFINE && len(v.Lhs) == 1 && len(v.Rhs) == 1 && isCopy(v.Lhs[0], v.Rhs[0]) {
				return false
			}
		case *ast.ValueSpec:
			if len(v.Names) == 1 && len(v.Values) == 1 && isCopy(v.Names[0], v.Values[0]) {
				return false
			}
		case *ast.SelectorExpr:
			if readsAlias(v.X) {
				limited = v.Sel.Name == "Root" || v.Sel.Name == "FS"
				return false
			}
		case *ast.Ident:
			if aliases[v.Obj] {
				limited = false
			}
		}
		return limited
	})
	return limited
}

const internalPath = "github.com/harne8/pose-mcp/internal/"

func checkDomainImports(t *testing.T, path string, file *ast.File) {
	switch strings.Split(filepath.ToSlash(path), "/")[1] {
	case "core", "settings", "specs", "review", "delivery", "delegation", "release", "federation", "index", "validate", "usage":
	default:
		return
	}
	for _, imp := range file.Imports {
		name := strings.Trim(imp.Path.Value, "\"\x60")
		if !strings.HasPrefix(name, internalPath) {
			continue
		}
		switch strings.Split(strings.TrimPrefix(name, internalPath), "/")[0] {
		case "pose", "cli", "mcpserver", "bootstrap":
			t.Errorf("%s: domain imports adapter %s", path, name)
		}
	}
}

// Function signatures are allowed at composition boundaries. Retaining the
// binding as a value, even behind a generic wrapper, is a separate decision.
func bindingName(name string) bool { return name == "Store" || name == "ProjectRead" }

// An exact union only constrains an input. An alias or any other type
// expression would allow additional ways to retain or transport a binding.
func readInputUnion(n *ast.TypeSpec) bool {
	if n.Assign.IsValid() || n.Name.Name != "readInput" {
		return false
	}
	it, ok := n.Type.(*ast.InterfaceType)
	if !ok || len(it.Methods.List) != 1 {
		return false
	}
	union, ok := it.Methods.List[0].Type.(*ast.BinaryExpr)
	if !ok || union.Op != token.OR {
		return false
	}
	a, ok := union.X.(*ast.Ident)
	b, other := union.Y.(*ast.Ident)
	return ok && other && a.Name == "Store" && b.Name == "ProjectRead"
}

func containsStore(expr ast.Expr, pkg string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		switch v := n.(type) {
		case *ast.FuncType:
			if v.Results != nil {
				for _, field := range v.Results.List {
					if containsStore(field.Type, pkg) {
						found = true
						break
					}
				}
			}
			return false
		case *ast.SelectorExpr:
			id, ok := v.X.(*ast.Ident)
			found = ok && id.Name == pkg && bindingName(v.Sel.Name)
			return false
		case *ast.Ident:
			found = pkg == "" && bindingName(v.Name)
		}
		return !found
	})
	return found
}

func checkStoreTypes(t *testing.T, path, pkg string, file *ast.File) {
	var adapter *ast.FuncDecl
	var slices int
	ast.Inspect(file, func(node ast.Node) bool {
		var expr ast.Expr
		switch n := node.(type) {
		case *ast.FuncDecl:
			if pkg == "" && n.Recv == nil && n.Name.Name == "WithGovernanceWriteGuard" {
				adapter = n
			}
			return true
		case *ast.TypeSpec:
			if pkg == "" && readInputUnion(n) {
				return false
			}
			if _, ok := n.Type.(*ast.StructType); ok {
				return true
			}
			expr = n.Type
		case *ast.StructType:
			for _, field := range n.Fields.List {
				if containsStore(field.Type, pkg) {
					t.Errorf("%s: retained Store field at %d", path, field.Pos())
				}
			}
			return true
		case *ast.ArrayType:
			// Two parameters and one result allocation preserve the public contract.
			if id, ok := n.Elt.(*ast.Ident); ok && id.Name == "ProjectRead" && n.Len == nil && adapter != nil && adapter.Pos() < n.Pos() && n.End() <= adapter.End() {
				slices++
				return true
			}
			expr = n
		case *ast.MapType:
			expr = n
		case *ast.ChanType:
			expr = n
		default:
			return true
		}
		if containsStore(expr, pkg) {
			t.Errorf("%s: Store alias or collection at %d", path, expr.Pos())
			return false
		}
		return true
	})
	if slices > 3 {
		t.Errorf("guard adapter uses %d ProjectRead slices, maximum 3", slices)
	}
}

func TestStoreBoundaryRules(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]bool{
		"x:=s; var y=x; use(y.Root, x.FS)":    true,
		"x:=s; p.Read(x).Get()":               true,
		"p.Read(s);p.Write(s)":                false,
		"x:=s; consume(x)":                    false,
		"use(s.Root); {s:=other; consume(s)}": true,
		"x:=s; x=other; consume(x)":           false,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package cli; func example(s p.Store){"+body+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		fn := file.Decls[0].(*ast.FuncDecl)
		if got := narrowStoreInput(fn.Body, fn.Type.Params.List[0].Names[0], "p"); got != want {
			t.Errorf("%s: narrow=%t", body, got)
		}
	}
	for typ, want := range map[string]bool{
		"map[string][]*p.Store": true, "Box[*p.ProjectRead]": true, "interface{Read() p.ProjectRead}": true, "Box[int,*p.Store]": true, "func(p.Store) error": false, "func() func() *p.ProjectRead": true, "other.Store": false,
	} {
		expr, err := parser.ParseExpr(typ)
		if err != nil {
			t.Fatal(err)
		}
		if got := containsStore(expr, "p"); got != want {
			t.Errorf("%s: containsStore=%t", typ, got)
		}
	}
}

func TestReadBindingBudget(t *testing.T) {
	t.Parallel()
	// Review any growth here as well as on Store. A diagnostic or a reuse
	// traversal must never follow a producer, a write lease or a new capture.
	for typ, allowed := range map[reflect.Type]map[string]reflect.Type{
		reflect.TypeOf(ProjectRead{}): {"Root": reflect.TypeFor[string](), "FS": reflect.TypeFor[Files](), "Federation": reflect.TypeFor[ProjectBinding](), "capture": reflect.TypeFor[readCapture]()},
		reflect.TypeOf(proofWalk{}):   {"diagnostic": reflect.TypeFor[diagnosticContext](), "reuse": reflect.TypeFor[*reviewReuseTraversal]()},
		reflect.TypeOf(proofPolicy{}): {"at": reflect.TypeFor[*time.Time](), "onVerify": reflect.TypeFor[func(string)](), "ancestors": reflect.TypeFor[[]string]()},
		reflect.TypeOf(readCapture{}): {"snapshots": reflect.TypeFor[readSnapshots](), "memoHits": reflect.TypeFor[*atomic.Int64](), "view": reflect.TypeFor[*reviewOperationView](), "inventory": reflect.TypeFor[*reviewInventoryBudget](), "policy": reflect.TypeFor[proofPolicy]()},
	} {
		if typ.NumField() != len(allowed) {
			t.Errorf("%s has %d fields, expected %d", typ, typ.NumField(), len(allowed))
		}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.Anonymous || allowed[field.Name] != field.Type {
				t.Errorf("%s: unexpected %s %s", typ, field.Name, field.Type)
			}
		}
	}
}

func TestStoreGenericInputScope(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]bool{
		"s:=projectRead(input); use(s.Root,s.FS)":                           true,
		"use(projectRead[T](input).FS)":                                     true,
		"use(projectRead(input).Root)":                                      true,
		"var a=input; b:=projectRead(a); use(b.FS)":                         true,
		"s:=projectRead(input); func(){s:=other;consume(s)}(); use(s.Root)": true,
		"s:=projectRead(input); use(s.Federation)":                          false,
		"use(projectRead(input).capture)":                                   false,
		"consume(projectRead(input))":                                       false,
		"s:=projectRead(input); s=other; use(s.Root)":                       false,
		"projectRead:=other; use(projectRead(input).Root)":                  false,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "example.go", "package pose; func example[T readInput, U any](input T, other U){"+body+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		fn := file.Decls[0].(*ast.FuncDecl)
		args := fn.Type.Params.List
		if !constrainedReadInput(args[0].Type.(*ast.Ident), fn.Type.TypeParams) || constrainedReadInput(args[1].Type.(*ast.Ident), fn.Type.TypeParams) {
			t.Fatal("incorrect type parameter identity")
		}
		if got := narrowStoreInput(fn.Body, args[0].Names[0], ""); got != want {
			t.Errorf("%s: narrow=%t", body, got)
		}
	}
}
