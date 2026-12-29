package core

import (
	"bytes"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// An unlisted capability has only its own packages and core. Infrastructure
// and transport adapters are not capability roots.
func allowed(from, to string) bool {
	return to == from || to == "core"
}

func TestCoreDirection(t *testing.T) {
	if allowed("core", "settings") || allowed("settings", "pose") || allowed("delivery", "release") || !allowed("settings", "core") {
		t.Fatal("dependency direction")
	}
	const prefix = "github.com/harne8/pose-mcp/internal/"
	adapters := adapterRoots()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel("..", path)
		if err != nil {
			return err
		}
		from, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if adapters[from] {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if target, ok := strings.CutPrefix(name, prefix); ok {
				to, _, _ := strings.Cut(target, "/")
				if !allowed(from, to) {
					t.Errorf("%s cannot import %s", path, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoreEffects(t *testing.T) {
	t.Setenv("GIT_DIR", "wrong")
	t.Setenv("GIT_ATTR_SOURCE", "wrong")
	var e Effects = Native{}
	if e.Now().IsZero() || e.Now().After(time.Now().Add(time.Second)) {
		t.Fatal("clock")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := e.Git(ctx, "version")
	values := "\n" + strings.Join(cmd.Env, "\n") + "\n"
	if strings.Contains(values, "\nGIT_DIR=") || strings.Contains(values, "\nGIT_ATTR_SOURCE=") {
		t.Fatal("redirected")
	}
	for _, pair := range []string{"LC_ALL=C", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1"} {
		if !strings.Contains(values, "\n"+pair+"\n") {
			t.Error(pair)
		}
	}
	if err := e.Run(cmd); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if out, err := e.Output(e.Git(context.Background(), "version")); err != nil || !strings.HasPrefix(string(out), "git version") {
		t.Fatal(err)
	}
}

func adapterRoots() map[string]bool {
	return map[string]bool{"pose": true, "cli": true, "mcpserver": true, "bootstrap": true, "observability": true, "scaffold": true, "testgit": true, "usage": true, "version": true, "worktreeruntime": true}
}

func missingReadmes(tree fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(tree, ".")
	if err != nil {
		return nil, err
	}
	var missing []string
	adapters := adapterRoots()
	for _, d := range entries {
		if !d.IsDir() || adapters[d.Name()] {
			continue
		}
		raw, err := fs.ReadFile(tree, d.Name()+"/README.md")
		if err != nil || strings.TrimSpace(string(raw)) == "" {
			missing = append(missing, d.Name())
		}
	}
	return missing, nil
}

func TestCapabilityReadmes(t *testing.T) {
	bad := fstest.MapFS{"sample/case.go": {Data: []byte("package sample")}}
	if got, err := missingReadmes(bad); err != nil || len(got) != 1 || got[0] != "sample" {
		t.Fatal(got, err)
	}
	if got, err := missingReadmes(os.DirFS("..")); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestCoreDirectoryAuditCharge(t *testing.T) {
	tree := fstest.MapFS{"é": {}, "dir/link": {}}
	entries, err := fs.ReadDir(tree, ".")
	if err != nil {
		t.Fatal(err)
	}
	// Two copies of the name, its NUL-delimited octal identity and overhead.
	want := int64(2*2 + len("é\x000") + 128 + 2*3 + len("dir\x0020000000000") + 128)
	if got := DirectoryMetadataBytes(entries); got != want || DirectoryMetadataBytes(nil) != 0 {
		t.Fatal(got, want)
	}
}

// A transport can configure an exec.Cmd, but creating one must go through
// Processes. Inspect every platform, including imported aliases and method values.
func TestCoreProcessConstruction(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "dist" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.Clean(path) == filepath.Join("..", "core", "effects.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte("os/exec")) {
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, path, raw, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			mod, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if mod != "os/exec" {
				continue
			}
			name := "exec"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "." {
				t.Errorf("%s imports os/exec unqualified", path)
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if ok && pkg.Name == name && (sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext") {
					t.Errorf("%s: construct commands through core.Processes", set.Position(sel.Pos()))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoreNativeProcesses(t *testing.T) {
	p := SystemProcesses()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Start(p.NewProcessContext(ctx, "git", "version")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	cmd := p.NewProcess("git", "version")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := p.Start(cmd); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(cmd); err != nil {
		t.Fatal(err)
	}
	out, err := p.CombinedOutput(p.NewProcess("git", "version"))
	if err != nil || !bytes.Equal(out, stdout.Bytes()) || !bytes.HasPrefix(out, []byte("git version")) {
		t.Fatal(err, string(out))
	}
}

// Include files for foreign platforms, even when the current build does not
// compile them. A method value such as time.Now is a clock dependency too.
func TestCoreWallClockBoundary(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", "dist", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == filepath.Join("..", "core", "effects.go") {
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if name != "time" {
				continue
			}
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "." {
				t.Errorf("%s imports time unqualified", path)
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Now" {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil && id.Name == name {
					t.Errorf("%s: read the wall clock through core.Clock", set.Position(sel.Pos()))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
