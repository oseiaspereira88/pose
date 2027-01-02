package federation

import (
	"bytes"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/harne8/pose-mcp/internal/"

// callGraph holds which functions of the adapters each one names, with types
// resolved, so methods, callbacks and helpers in any file are followed.
type callGraph struct {
	calls  map[string][]string
	writes map[string][]string
	opens  map[string]bool
}

type ownPackages struct {
	types.ImporterFrom
	own map[string]*types.Package
}

func (p ownPackages) Import(path string) (*types.Package, error) { return p.ImportFrom(path, "", 0) }
func (p ownPackages) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if found := p.own[path]; found != nil {
		return found, nil
	}
	return p.ImporterFrom.ImportFrom(path, dir, mode)
}

// writeEffects are the selectors directWrites watches, here only on packages
// that reach the filesystem: a list or a time also has Remove and Truncate.
func writeEffect(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return false
	}
	path := fn.Pkg().Path()
	if path != "os" && !strings.HasPrefix(path, modulePath) {
		return false
	}
	file := &ast.File{Decls: []ast.Decl{&ast.FuncDecl{Name: ast.NewIdent("x"), Type: &ast.FuncType{}, Body: &ast.BlockStmt{List: []ast.Stmt{
		&ast.ExprStmt{X: &ast.SelectorExpr{X: ast.NewIdent("x"), Sel: ast.NewIdent(fn.Name())}},
	}}}}}
	return len(directWrites(file)) != 0
}

func adapterCalls(t *testing.T, dirs ...string) callGraph {
	t.Helper()
	list := exec.Command("go", append([]string{"list", "-export", "-deps", "-f", "{{.ImportPath}}={{.Export}}"}, dirs...)...)
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list: %v: %s", err, stderr.String())
	}
	exports := map[string]string{}
	for _, line := range strings.Fields(string(out)) {
		path, file, _ := strings.Cut(line, "=")
		exports[path] = file
	}
	set := token.NewFileSet()
	packages := ownPackages{own: map[string]*types.Package{}, ImporterFrom: importer.ForCompiler(set, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	}).(types.ImporterFrom)}
	graph := callGraph{calls: map[string][]string{}, writes: map[string][]string{}, opens: map[string]bool{}}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var files []*ast.File
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if matches, err := build.Default.MatchFile(dir, name); err != nil || !matches {
				continue
			}
			file, err := parser.ParseFile(set, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
		config := types.Config{Importer: packages}
		checked, err := config.Check(modulePath+filepath.Base(dir), set, files, info)
		if err != nil {
			t.Fatal(err)
		}
		packages.own[checked.Path()] = checked
		for _, file := range files {
			for _, decl := range file.Decls {
				switch decl := decl.(type) {
				case *ast.FuncDecl:
					if fn, ok := info.Defs[decl.Name].(*types.Func); ok && decl.Body != nil {
						graph.add(functionName(fn), decl.Body, info)
					}
				}
			}
		}
	}
	return graph
}

func functionName(fn *types.Func) string {
	return strings.ReplaceAll(fn.Origin().FullName(), modulePath, "")
}

func (g callGraph) add(name string, body ast.Node, info *types.Info) {
	g.calls[name] = append(g.calls[name], "")
	ast.Inspect(body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		used, ok := info.Uses[id].(*types.Func)
		if !ok {
			return true
		}
		g.calls[name] = append(g.calls[name], functionName(used))
		if writeEffect(used) {
			g.writes[name] = append(g.writes[name], functionName(used))
		}
		if used.Name() == "StoreFor" {
			g.opens[name] = true
		}
		return true
	})
}

// reached lists the write effects a function can lead to, each with the path
// that leads there. A function of stop is not entered.
func (g callGraph) reached(root string, stop ...string) []string {
	from := map[string]string{root: ""}
	var found []string
	for queue := []string{root}; len(queue) > 0; queue = queue[1:] {
		name := queue[0]
		if _, local := g.calls[name]; !local || slices.Contains(stop, name) {
			continue
		}
		for _, effect := range g.writes[name] {
			if _, local := g.calls[effect]; local {
				continue // its own body is followed
			}
			path := name + " -> " + effect
			for step := from[name]; step != ""; step = from[step] {
				path = step + " > " + path
			}
			found = append(found, path)
		}
		for _, next := range g.calls[name] {
			if _, seen := from[next]; !seen {
				from[next] = name
				queue = append(queue, next)
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func TestReachedFollowsMethodsAndStops(t *testing.T) {
	graph := callGraph{
		calls:  map[string][]string{"open": {"(T).step", "read"}, "(T).step": {"save", "open"}, "save": {""}, "read": {""}},
		writes: map[string][]string{"save": {"os.Rename"}},
	}
	if got := graph.reached("open"); len(got) != 1 || got[0] != "open > (T).step > save -> os.Rename" {
		t.Fatal(got)
	}
	if got := graph.reached("open", "(T).step"); len(got) != 0 {
		t.Fatal(got)
	}
}

// Every function that opens another project either only reads it, or is named
// here with what it may do. A new one that leads to a write, through any chain
// of helpers, methods or callbacks, fails.
func TestForeignProjectWrites(t *testing.T) {
	graph := adapterCalls(t, "../pose", "../cli", "../mcpserver")
	const readOpen = "pose.openRegularNoFollow" // O_RDONLY on Unix
	// The proof of a source and the close of its aggregates are the source's own
	// readers, which share types with its writers; acceptanceInWalk builds the
	// reader of the coordinator itself. The analysis stops there, and
	// TestFederatedAcceptanceLeavesTheSourceUntouched in internal/pose compares
	// the source byte by byte around them.
	readers := []string{readOpen, "pose.federatedProofFor", "pose.aggregateInWalk", "pose.acceptanceInWalk"}
	governanceLocks := []string{readOpen, "pose.acquireGovernanceRootLocks", "pose.ensureGovernanceLockDirectory"}
	// The transfer writes its records and specs through this package. What it
	// reaches outside it is the lock a spec shares with start and close, and the
	// action journal, which the package orders to invalidate what the move ends.
	transfer := append([]string{"pose.lockStart", "pose.ActionHistoryFor", "pose.Closeouts", "pose.ActionWrites", "(pose.ActionWriter).appendActionEvent"}, governanceLocks...)
	roles := map[string][]string{
		"pose.WithGovernanceWriteGuardForProjects": governanceLocks,
		"pose.withSpecTransferWriteGuard":          governanceLocks,
		"pose.transfersFor":                        transfer,
		"cli.cmdSpecTransfer":                      transfer,
		// The selected project is the one the call acts on, not a foreign one.
		"(*mcpserver.Server).dispatch": nil,
	}
	openers := 0
	for name := range graph.opens {
		openers++
		stop, listed := roles[name]
		if listed && stop == nil {
			continue
		}
		if !listed {
			stop = readers
		}
		for _, path := range graph.reached(name, stop...) {
			t.Errorf("%s writes in another project: %s", name, path)
		}
	}
	for name := range roles {
		if !graph.opens[name] {
			t.Errorf("%s no longer opens another project: remove it here", name)
		}
	}
	if openers < 15 {
		t.Fatalf("only %d functions open another project: the analysis lost them", openers)
	}
}
