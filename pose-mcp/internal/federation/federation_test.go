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

func TestTransferConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record")
	if err := WriteExclusive(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteExclusive(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if WriteExclusive(path, []byte("next")) == nil || WriteFile(path, []byte("next"), "stale") == nil {
		t.Fatal("overwrote a conflicting record")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatal(string(data), err)
	}
}

func TestAcceptanceOrdering(t *testing.T) {
	r := FederatedRoadmapAcceptanceReport{Blockers: []string{"b", "a", "a"}}
	v := Finalize(r)
	if v.Ready || v.Manifest.Ready || len(v.Manifest.Blockers) != 2 || v.Blockers[0] != "a" || v.Manifest.Digest == "" {
		t.Fatal(v)
	}
	if Finalize(v).Manifest.Digest != v.Manifest.Digest {
		t.Fatal("unstable digest")
	}
}

// Inspect direct filesystem effects in the cross-project adapters, including
// renamed imports. Authorization and lock coordination stay in the adapter.
func directWrites(file *ast.File) []string {
	var problems []string
	for _, imp := range file.Imports {
		if imp.Path.Value != "\"os\"" {
			continue
		}
		name := "os"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			problems = append(problems, "dot import")
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != name {
				return true
			}
			switch sel.Sel.Name {
			case "OpenFile", "WriteFile", "Rename", "Remove", "RemoveAll", "Mkdir", "MkdirAll", "MkdirTemp", "Create", "CreateTemp", "Link", "Symlink", "Truncate", "Chmod", "Chown":
				problems = append(problems, sel.Sel.Name)
			}
			return true
		})
	}
	return problems
}
func TestFederationAdapterWrites(t *testing.T) {
	set := token.NewFileSet()
	bad, err := parser.ParseFile(set, "test.go", `package sample;import disk "os";func mutate(){disk.Rename("a","b")}`, 0)
	if err != nil || len(directWrites(bad)) != 1 {
		t.Fatal("unguarded writes", err)
	}
	checked := map[string]bool{}
	for _, dir := range []string{"../pose", "../cli", "../mcpserver"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if !(strings.Contains(name, "federat") || strings.Contains(name, "xref") || strings.Contains(name, "transfer") || strings.HasPrefix(name, "artifact_ref")) {
				continue
			}
			path := filepath.Join(dir, name)
			f, err := parser.ParseFile(set, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			checked[filepath.ToSlash(path)] = true
			if writes := directWrites(f); len(writes) != 0 {
				t.Errorf("%s writes outside federation: %v", path, writes)
			}
		}
	}
	for _, path := range []string{"../pose/spec_transfer.go", "../pose/spec_transfer_locks.go", "../pose/federated_acceptance.go", "../pose/artifact_ref.go"} {
		if !checked[path] {
			t.Errorf("missing adapter: %s", path)
		}
	}
}
