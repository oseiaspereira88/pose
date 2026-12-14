package testgit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Batch round 26, IsolationCoverage: every package of the module whose tests
// start git calls Isolate from its TestMain, so no fixture git runs against an
// inherited repository or the runner's configuration.
func TestEveryPackageThatRunsGitIsIsolated(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dirs, sources := map[string][]string{}, map[string][]string{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		switch {
		case d.IsDir():
		case strings.HasSuffix(path, "_test.go"):
			dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], path)
		case strings.HasSuffix(path, ".go"):
			sources[filepath.Dir(path)] = append(sources[filepath.Dir(path)], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir, files := range dirs {
		starts, isolates, err := packageGitUse(files, sources[dir])
		if err != nil {
			t.Fatal(err)
		}
		if starts && !isolates {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s starts git in its tests but its TestMain does not call testgit.Isolate", rel)
		}
	}
}

// packageGitUse reads a package's test files and its production files: a
// test that calls the package's own code starts what that code starts, so
// a child its production files start counts as the tests' (batch round 39,
// reclaims Z7).
func packageGitUse(tests, sources []string) (starts, isolates bool, err error) {
	for _, f := range tests {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, false, err
		}
		s, i := gitUseOf(file)
		starts, isolates = starts || s, isolates || i
	}
	for _, f := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, false, err
		}
		s, _ := gitUseOf(file)
		starts = starts || s
	}
	return starts, isolates, nil
}

// Batch round 39, reclaims Z7: a test that only calls a wrapper of its
// package, whose production code starts the child, starts that child.
func TestAWrapperOfThePackageStartsItsChild(t *testing.T) {
	dir := t.TempDir()
	test := filepath.Join(dir, "x_test.go")
	source := filepath.Join(dir, "x.go")
	os.WriteFile(test, []byte("package p\nimport \"testing\"\nfunc TestX(t *testing.T) { run() }\n"), 0o644)
	os.WriteFile(source, []byte("package p\nimport \"os/exec\"\nfunc run() { _ = exec.Command(\"pose\").Run() }\n"), 0o644)
	starts, isolates, err := packageGitUse([]string{test}, []string{source})
	if err != nil {
		t.Fatal(err)
	}
	if !starts || isolates {
		t.Fatalf("Z7: a package whose wrapper starts a child passes the guard: starts %v isolates %v", starts, isolates)
	}
}

// Batch round 34, reclaims C9: a package whose tests start any process, or
// drive the engine, which starts git and creates runtimes under TMPDIR, is
// one that must isolate: the guard refuses a fixture package that starts a
// child without Isolate, and accepts it once its TestMain isolates.
func TestTheGuardRefusesAChildWithoutIsolation(t *testing.T) {
	parse := func(src string) *ast.File {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture_test.go", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	for name, src := range map[string]string{
		"child":  "package fixture\nimport \"os/exec\"\nfunc TestX() { _ = exec.Command(\"sh\", \"-c\", \"true\").Run() }\n",
		"engine": "package fixture\nimport posemodel \"github.com/harne8/pose-mcp/internal/pose\"\nvar _ = posemodel.Store{}\n",
		// Batch round 35, reclaims J8: an alias, or a dot import, of os/exec.
		"aliased": "package fixture\nimport run \"os/exec\"\nfunc TestX() { _ = run.Command(\"pose\", \"review\").Run() }\n",
		"dot":     "package fixture\nimport . \"os/exec\"\nfunc TestX() { _ = Command(\"pose\").Run() }\n",
	} {
		if starts, isolates := gitUseOf(parse(src)); !starts || isolates {
			t.Errorf("C9 (%s): a package starting a child without Isolate passes the guard", name)
		}
	}
	isolated := "package fixture\nimport (\"os\"; \"os/exec\"; \"testing\"; \"github.com/harne8/pose-mcp/internal/testgit\")\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); c(); os.Exit(code) }\nfunc TestX() { _ = exec.Command(\"sh\").Run() }\n"
	if _, isolates := gitUseOf(parse(isolated)); !isolates {
		t.Error("C9: an isolated package is refused")
	}
}

// enginePackages are the packages whose code starts git and creates
// runtimes under TMPDIR.
var enginePackages = map[string]bool{
	"github.com/harne8/pose-mcp/internal/pose":      true,
	"github.com/harne8/pose-mcp/internal/cli":       true,
	"github.com/harne8/pose-mcp/internal/mcpserver": true,
}

// gitUseOf reads the syntax of a test file, never its comments or strings
// (batch round 28, N5-StartupGuard): starts is a call to exec.Command or
// exec.CommandContext whose program is the literal "git"; isolates is a
// call to Isolate in the body of TestMain (or, in this package, its loop
// over repositoryVariables).
func gitUseOf(file *ast.File) (starts, isolates bool) {
	// The name os/exec is imported under, aliased or dot-imported, is
	// resolved from the imports: an alias never hides a child (batch round
	// 35, reclaims J8).
	execNames, execDot := map[string]bool{}, false
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "os/exec" {
			continue
		}
		switch {
		case imp.Name == nil:
			execNames["exec"] = true
		case imp.Name.Name == ".":
			execDot = true
		case imp.Name.Name != "_":
			execNames[imp.Name.Name] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		var fun string
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			pkg, ok := f.X.(*ast.Ident)
			if !ok || !execNames[pkg.Name] {
				return true
			}
			fun = f.Sel.Name
		case *ast.Ident:
			if !execDot {
				return true
			}
			fun = f.Name
		default:
			return true
		}
		program := -1
		switch fun {
		case "Command":
			program = 0
		case "CommandContext":
			program = 1
		}
		// Any child counts, not only a literal git: a child inherits TMPDIR,
		// and an engine binary or script it runs creates runtimes there
		// (batch round 34, reclaims C9).
		if program >= 0 && len(call.Args) > program {
			starts = true
		}
		return true
	})
	// Driving the engine in-process starts git and creates runtimes too.
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err == nil && enginePackages[path] {
			starts = true
		}
	}
	if enginePackages["github.com/harne8/pose-mcp/internal/"+file.Name.Name] {
		starts = true
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || fn.Body == nil {
			continue
		}
		// The isolation's lifecycle, not a mention of Isolate: its cleanup
		// is assigned from the call before m.Run, and called after it
		// (batch round 36, reclaims K7).
		// Isolate is resolved to this package, by the import's name, and
		// the direct drop of the repository variables counts only here,
		// where Isolate itself is tested (batch round 37, reclaims S8).
		isolates = isolates || isolationLifecycle(fn, testgitImportNames(file), exitImportNames(file))
		if file.Name.Name != "testgit" {
			continue
		}
		// This package tests Isolate itself, so its TestMain drops the
		// repository variables directly, without the global configuration
		// Isolate would also set.
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if r, ok := n.(*ast.RangeStmt); ok {
				if id, ok := r.X.(*ast.Ident); ok && id.Name == "repositoryVariables" {
					isolates = true
				}
			}
			return true
		})
	}
	return starts, isolates
}

// Batch round 28, N5-StartupGuard: comments and strings are no evidence,
// and CommandContext with any context expression is a git start.
func TestTheStartupGuardReadsSyntax(t *testing.T) {
	cases := []struct {
		src              string
		starts, isolates bool
	}{
		{"package p\nimport \"os/exec\"\nvar _ = exec.CommandContext(context.Background(), \"git\", \"status\")\n", true, false},
		{"package p\n// exec.Command(\"git\")\nvar s = `exec.Command(\"git\"`\nfunc TestMain(m *testing.M) { /* Isolate() */ _ = \"Isolate()\" }\n", false, false},
		// Batch round 36, reclaims K7: a call whose cleanup never runs, or
		// one after the tests ran, is no isolation.
		{"package p\nimport \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { testgit.Isolate(); os.Exit(m.Run()) }\n", false, false},
		{"package p\nimport \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { code := m.Run(); c, _ := testgit.Isolate(); c(); os.Exit(code) }\n", false, false},
		{"package p\nimport \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); c(); os.Exit(code) }\n", false, true},
		{"package p\nfunc helper() { testgit.Isolate() }\n", false, false},
		// Batch round 37, reclaims S8: an Isolate of another package, and
		// the direct drop outside testgit, are no isolation.
		{"package p\nimport other \"example.com/other\"\nfunc TestMain(m *testing.M) { c, _ := other.Isolate(); code := m.Run(); c(); os.Exit(code) }\n", false, false},
		{"package p\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); c(); os.Exit(code) }\n", false, false},
		{"package p\nfunc TestMain(m *testing.M) { for _, n := range repositoryVariables { os.Unsetenv(n) }; os.Exit(m.Run()) }\n", false, false},
		{"package p\nimport tg \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { c, _ := tg.Isolate(); code := m.Run(); c(); os.Exit(code) }\n", false, true},
		// Batch round 38, reclaims W8: an exit before the cleanup leaves it
		// unreachable.
		{"package p\nimport \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); os.Exit(m.Run()); c() }\n", false, false},
		{"package p\nimport \"github.com/harne8/pose-mcp/internal/testgit\"\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); if code != 0 { os.Exit(code) }; c(); os.Exit(code) }\n", false, false},
		// Batch round 39, reclaims Z7: an exit through an alias or a dot
		// import is an exit, and a name that is not the package is not.
		{"package p\nimport (sys \"os\"; \"github.com/harne8/pose-mcp/internal/testgit\")\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); sys.Exit(m.Run()); c() }\n", false, false},
		{"package p\nimport (. \"os\"; \"github.com/harne8/pose-mcp/internal/testgit\")\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); Exit(code); c() }\n", false, false},
		{"package p\nimport (l \"log\"; \"github.com/harne8/pose-mcp/internal/testgit\")\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); if code != 0 { l.Fatalf(\"x\") }; c() }\n", false, false},
		{"package p\nimport (\"os\"; \"github.com/harne8/pose-mcp/internal/testgit\")\nfunc TestMain(m *testing.M) { c, _ := testgit.Isolate(); code := m.Run(); c(); os.Exit(code) }\nvar sys = struct{ Exit func(int) }{}\n", false, true},
	}
	for i, c := range cases {
		file, err := parser.ParseFile(token.NewFileSet(), "x_test.go", c.src, 0)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if s, iso := gitUseOf(file); s != c.starts || iso != c.isolates {
			t.Fatalf("N5-StartupGuard case %d: starts %v isolates %v", i, s, iso)
		}
	}
}

// testgitImportNames are the names this package's Isolate is called by in
// file: its import's name, "." for a dot import or the package itself.
func testgitImportNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	if file.Name.Name == "testgit" {
		names["."] = true
	}
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "github.com/harne8/pose-mcp/internal/testgit" {
			continue
		}
		switch {
		case imp.Name == nil:
			names["testgit"] = true
		case imp.Name.Name != "_":
			names[imp.Name.Name] = true
		}
	}
	return names
}

// exitImportNames maps the names os, log and runtime are imported under
// in file to their paths, "." keyed by path for a dot import: an alias
// never hides an exit (batch round 39, reclaims Z7).
func exitImportNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || (path != "os" && path != "log" && path != "runtime") {
			continue
		}
		switch {
		case imp.Name == nil:
			names[path] = path
		case imp.Name.Name == ".":
			names["."+path] = path
		case imp.Name.Name != "_":
			names[imp.Name.Name] = path
		}
	}
	// A package's own name, bound by no other import, is read as it: the
	// fixtures of the guard omit their imports.
	bound := map[string]bool{}
	for _, imp := range file.Imports {
		if imp.Name != nil {
			bound[imp.Name.Name] = true
		}
	}
	for _, path := range []string{"os", "log", "runtime"} {
		if _, ok := names[path]; !ok && !bound[path] {
			names[path] = path
		}
	}
	return names
}

// exitCall reports whether a call of path's function fn leaves TestMain.
func exitCall(path, fn string) bool {
	return path == "os" && fn == "Exit" || path == "log" && (strings.HasPrefix(fn, "Fatal") || strings.HasPrefix(fn, "Panic")) || path == "runtime" && fn == "Goexit"
}

// isolationLifecycle reports whether TestMain fn, in its own statements,
// assigns a cleanup from a call to Isolate, then runs the tests, then calls
// that cleanup.
func isolationLifecycle(fn *ast.FuncDecl, names map[string]bool, exitNames map[string]string) bool {
	runner := ""
	if params := fn.Type.Params.List; len(params) == 1 && len(params[0].Names) == 1 {
		runner = params[0].Names[0].Name
	}
	cleanup, ran := "", false
	isIsolate := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		switch f := call.Fun.(type) {
		case *ast.Ident:
			return f.Name == "Isolate" && names["."]
		case *ast.SelectorExpr:
			pkg, ok := f.X.(*ast.Ident)
			return ok && f.Sel.Name == "Isolate" && names[pkg.Name]
		}
		return false
	}
	runs := func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == runner {
						found = true
					}
				}
			}
			return !found
		})
		return found
	}
	// A statement that leaves TestMain, such as os.Exit(m.Run()) or a
	// return, before the cleanup is called makes the cleanup unreachable
	// (batch round 38, reclaims W8).
	exits := func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				found = true
			case *ast.CallExpr:
				switch f := x.Fun.(type) {
				case *ast.Ident:
					found = found || f.Name == "panic"
					for _, path := range []string{"os", "log", "runtime"} {
						if _, dot := exitNames["."+path]; dot && exitCall(path, f.Name) {
							found = true
						}
					}
				case *ast.SelectorExpr:
					if pkg, ok := f.X.(*ast.Ident); ok {
						if path, ok := exitNames[pkg.Name]; ok && exitCall(path, f.Sel.Name) {
							found = true
						}
					}
				}
			}
			return !found
		})
		return found
	}
	for _, stmt := range fn.Body.List {
		switch {
		case cleanup == "":
			if as, ok := stmt.(*ast.AssignStmt); ok && len(as.Rhs) == 1 && isIsolate(as.Rhs[0]) && len(as.Lhs) > 0 {
				if id, ok := as.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
					cleanup = id.Name
				}
			}
		case !ran:
			// An exit before the tests run leaves nothing to clean.
			if ran = runs(stmt); ran && exits(stmt) {
				return false
			}
		default:
			if es, ok := stmt.(*ast.ExprStmt); ok {
				if call, ok := es.X.(*ast.CallExpr); ok && len(call.Args) == 0 {
					if id, ok := call.Fun.(*ast.Ident); ok && id.Name == cleanup {
						return true
					}
				}
			}
			if exits(stmt) {
				return false
			}
		}
	}
	return false
}
