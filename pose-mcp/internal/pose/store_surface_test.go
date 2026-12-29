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
	const ceiling = 600
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			receiver := ast.Unparen(fn.Recv.List[0].Type)
			if ptr, ok := receiver.(*ast.StarExpr); ok {
				receiver = ast.Unparen(ptr.X)
			}
			if id, ok := receiver.(*ast.Ident); ok && id.Name == "Store" {
				count++
			}
		}
	}
	t.Logf("production Store methods: %d", count)
	if count == 0 || count > ceiling {
		t.Fatalf("found %d Store methods, expected 1..%d", count, ceiling)
	}
}
