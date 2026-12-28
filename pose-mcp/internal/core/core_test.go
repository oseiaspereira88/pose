package core

import (
	"context"
	"errors"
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
