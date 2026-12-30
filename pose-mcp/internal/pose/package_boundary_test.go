package pose

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The Harness copies pose at its local module root and its dependencies
// under internal/. Inspect all production files, including inactive GOOS
// variants, so a Linux sync cannot silently omit a Windows dependency.
func TestProductionMirrorPackages(t *testing.T) {
	raw, err := os.ReadFile("../../mirror-packages.txt")
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/harne8/pose-mcp/"
	seen := map[string]bool{}
	queue := []string{"pose"}
	var got []string
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		got = append(got, dir)
		entries, err := os.ReadDir(filepath.Join("..", dir))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			count++
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, im := range file.Imports {
				path, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(path, module) {
					continue
				}
				dep, ok := strings.CutPrefix(path, module+"internal/")
				if !ok || !filepath.IsLocal(dep) || filepath.ToSlash(filepath.Clean(dep)) != dep || dep == "pose" || dep == "version" {
					t.Fatalf("%s/%s imports unsupported mirror dependency %q", dir, name, path)
				}
				queue = append(queue, dep)
			}
		}
		if count == 0 {
			t.Fatalf("empty mirror package %s", dir)
		}
	}
	slices.Sort(got)
	if want := strings.Join(got, "\n") + "\n"; string(raw) != want {
		t.Fatalf("mirror-packages.txt must match the production import closure, got %q, want %q", raw, want)
	}
}
