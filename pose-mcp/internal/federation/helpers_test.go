package federation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type localFunction struct {
	file *ast.File
	fn   *ast.FuncDecl
}

// Follow references to package functions across filenames, including helpers
// passed as callbacks. Methods require type resolution and are checked by
// selector in directWrites.
func helperWrites(index map[string][]localFunction, roots []localFunction) []string {
	seen := map[*ast.FuncDecl]bool{}
	var found []string
	for len(roots) > 0 {
		item := roots[0]
		roots = roots[1:]
		if seen[item.fn] {
			continue
		}
		seen[item.fn] = true
		unit := &ast.File{Imports: item.file.Imports, Decls: []ast.Decl{item.fn}}
		for _, name := range directWrites(unit) {
			found = append(found, item.fn.Name.Name+"."+name)
		}
		ast.Inspect(item.fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					if id.Obj == nil {
						roots = append(roots, index[id.Name]...)
					}
					return false
				}
			case *ast.Ident:
				if x.Obj == nil || x.Obj.Kind == ast.Fun {
					roots = append(roots, index[x.Name]...)
				}
			}
			return true
		})
	}
	return found
}

func TestFederationHelperWrites(t *testing.T) {
	for _, dir := range []string{"../pose", "../cli", "../mcpserver"} {
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		index := map[string][]localFunction{}
		var roots []localFunction
		set := token.NewFileSet()
		for _, file := range files {
			name := file.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(set, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				item := localFunction{f, fn}
				if fn.Recv == nil {
					index[fn.Name.Name] = append(index[fn.Name.Name], item)
				}
				if strings.Contains(name, "federat") || strings.Contains(name, "transfer") || strings.Contains(name, "xref") || strings.HasPrefix(name, "artifact_ref") {
					roots = append(roots, item)
				}
			}
		}
		// Shared lock primitives also serve start and close. Bound each known
		// selector count so a new writer in a shared helper still fails the guard.
		allowed := map[string]int{}
		if dir == "../pose" {
			allowed = map[string]int{
				"acquireGovernanceRootLocks.OpenFile": 1,
				"ensureGovernanceLockDirectory.Mkdir": 1,
				"lockStart.MkdirAll":                  1, "lockStart.Remove": 1,
				"publishStartLock.CreateTemp": 1, "publishStartLock.Remove": 2,
				"publishStartLock.Link": 1, "publishStartLock.OpenFile": 1,
				"openRegularNoFollow.OpenFile": 1, // O_RDONLY on Unix
			}
		}
		for _, op := range helperWrites(index, roots) {
			if allowed[op] <= 0 {
				t.Errorf("%s: unexpected helper effect %s", dir, op)
			}
			allowed[op]--
		}
	}
}

func TestIndirectTransferCallback(t *testing.T) {
	parse := func(src string) localFunction {
		file, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package sample;"+src, 0)
		if err != nil {
			t.Fatal(err)
		}
		return localFunction{file, file.Decls[0].(*ast.FuncDecl)}
	}
	root := parse("func transfer(){visit(helper)}")
	helper := parse("func helper(){save()}")
	save := parse("func save(){disk.Rename(a,b);helper()}")
	got := helperWrites(map[string][]localFunction{"helper": {helper}, "save": {save}}, []localFunction{root})
	if len(got) != 1 || got[0] != "save.Rename" {
		t.Fatal(got)
	}
}
