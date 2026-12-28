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

// Check selector references as well as calls, including method values on
// injected file ports. This is a syntactic guard, not a call graph.
func directWrites(file *ast.File) []string {
	var problems []string
	ports := map[string]bool{}
	for _, imp := range file.Imports {
		if imp.Path.Value == `"os"` && imp.Name != nil && imp.Name.Name == "." {
			problems = append(problems, "dot import")
		}
		if imp.Path.Value == `"github.com/harne8/pose-mcp/internal/federation"` {
			name := "federation"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			ports[name] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil && ports[id.Name] {
			return true
		}
		switch sel.Sel.Name {
		case "OpenFile", "WriteFile", "Rename", "Remove", "RemoveAll", "Mkdir", "MkdirAll", "MkdirTemp", "Create", "CreateTemp", "Link", "Symlink", "Truncate", "Chmod", "Chown", "Publish", "CreateExclusive", "PublishFile", "WriteExclusive", "CreateDirectory", "RenameNoReplace", "WriteFileAtomic", "RemoveFile", "ReplaceFile", "WriteAt", "Chtimes", "Lchown":
			problems = append(problems, sel.Sel.Name)
		}
		return true
	})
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

func TestFederationAdapterIndirectWrites(t *testing.T) {
	for _, body := range []string{"files.WriteFile", "store.Files.Publish", "store.fsys().CreateExclusive", "dir.Rename", "root.RemoveAll", "fs.WriteExclusive", "fs.CreateDirectory", "files.RenameNoReplace", "file.WriteAt"} {
		f, err := parser.ParseFile(token.NewFileSet(), "adapter.go", "package sample;func mutate(){operation:="+body+"; operation()}", 0)
		if err != nil || len(directWrites(f)) != 1 {
			t.Errorf("missed %s: %v", body, err)
		}
	}
}
