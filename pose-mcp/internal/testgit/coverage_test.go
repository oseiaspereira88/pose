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
	dirs := map[string][]string{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, "_test.go") {
			dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir, files := range dirs {
		starts, isolates := false, false
		for _, f := range files {
			file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			s, i := gitUseOf(file)
			starts, isolates = starts || s, isolates || i
		}
		if starts && !isolates {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s starts git in its tests but its TestMain does not call testgit.Isolate", rel)
		}
	}
}

// gitUseOf reads the syntax of a test file, never its comments or strings
// (batch round 28, N5-StartupGuard): starts is a call to exec.Command or
// exec.CommandContext whose program is the literal "git"; isolates is a
// call to Isolate in the body of TestMain (or, in this package, its loop
// over repositoryVariables).
func gitUseOf(file *ast.File) (starts, isolates bool) {
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "exec" {
			return true
		}
		program := -1
		switch sel.Sel.Name {
		case "Command":
			program = 0
		case "CommandContext":
			program = 1
		}
		if program >= 0 && len(call.Args) > program {
			if lit, ok := call.Args[program].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if v, err := strconv.Unquote(lit.Value); err == nil && v == "git" {
					starts = true
				}
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch f := call.Fun.(type) {
			case *ast.Ident:
				isolates = isolates || f.Name == "Isolate"
			case *ast.SelectorExpr:
				isolates = isolates || f.Sel.Name == "Isolate"
			}
			return true
		})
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
		{"package p\nfunc TestMain(m *testing.M) { testgit.Isolate(); os.Exit(m.Run()) }\n", false, true},
		{"package p\nfunc helper() { testgit.Isolate() }\n", false, false},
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
