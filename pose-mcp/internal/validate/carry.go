package validate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func DeclaredDependencyHits(file string, deps []string) []string {
	var hits []string
	for _, dep := range deps {
		dep = filepath.ToSlash(filepath.Clean(dep))
		if dep == "." || file == dep || strings.HasPrefix(file, dep+"/") || strings.HasPrefix(dep, file+"/") {
			hits = append(hits, dep)
		}
	}
	return hits
}

func AliasedModule(modules []Module, resolve func(string) (string, error), stat func(string) (os.FileInfo, error)) string {
	seen := make([]os.FileInfo, 0, len(modules))
	for _, module := range modules {
		resolved, err := resolve(module.Abs)
		if err != nil || filepath.Clean(resolved) != filepath.Clean(module.Abs) {
			return fmt.Sprintf("module %s is reached through a symlink, so its changes cannot be attributed", module.Rel)
		}
		info, err := stat(module.Abs)
		if err != nil {
			return fmt.Sprintf("module %s cannot be read", module.Rel)
		}
		for _, other := range seen {
			if os.SameFile(info, other) {
				return fmt.Sprintf("module %s shares its directory with another module, so its changes cannot be attributed", module.Rel)
			}
		}
		seen = append(seen, info)
	}
	return ""
}

func WithoutDeclaredDependencies(exclude []string, modules []Module, dependencies func(string) []string) []string {
	out := exclude[:0:0]
	for _, file := range exclude {
		declared := false
		for _, m := range modules {
			if len(DeclaredDependencyHits(file, dependencies(m.Rel))) > 0 {
				declared = true
				break
			}
		}
		if !declared {
			out = append(out, file)
		}
	}
	return out
}
