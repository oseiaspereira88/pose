// gen syncs the POSE distribution (pose-dist/) into internal/scaffold/dist
// so it can be embedded in the unified binary (spec pose-cli-embed-standalone).
//
// go:embed cannot reference files outside the module nor symlinks, so this
// generator materializes a copy: everything except .claude/ (symlinks —
// recreated programmatically at install time) and binaries. The drift test in
// scaffold_test.go fails whenever pose-dist and the embedded copy diverge —
// run `go generate ./internal/scaffold` after touching pose-dist/.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/scaffold/distpolicy"
	"github.com/harne8/pose-mcp/internal/scaffold/distsource"
	"github.com/harne8/pose-mcp/internal/scaffold/practices"
)

func main() {
	// Module root = cwd when invoked via `go generate ./internal/scaffold`
	// (go generate runs in the package dir).
	pkgDir, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	src := filepath.Clean(filepath.Join(pkgDir, "..", "..", "..", "pose-dist"))
	if _, err := os.Stat(filepath.Join(src, "install.sh")); err != nil {
		// Standalone repo: the dist IS the module parent root.
		src = filepath.Clean(filepath.Join(pkgDir, "..", "..", ".."))
	}
	dst := filepath.Join(pkgDir, "dist")

	if _, err := os.Stat(filepath.Join(src, "install.sh")); err != nil {
		fatal(fmt.Errorf("pose dist not found (monorepo pose-dist/ or standalone root): %w", err))
	}
	catalog, err := os.ReadFile(filepath.Join(src, core.InstanceDirectory, "governance", "rules", "operating-practices.json"))
	if err != nil {
		fatal(err)
	}
	rows, err := practices.Parse(catalog, os.DirFS(filepath.Join(pkgDir, "../..")))
	if err != nil {
		fatal(err)
	}
	for name, body := range practices.Pages(rows) {
		if err := os.WriteFile(filepath.Join(src, "docs-site/docs", name), []byte(body), 0644); err != nil {
			fatal(err)
		}
	}
	if err := os.RemoveAll(dst); err != nil {
		fatal(err)
	}

	copied := 0
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "." {
			return nil
		}
		if skip(rel, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		// The checkout keeps its own layout; the scaffold keeps the layout-1
		// vocabulary (spec pose-instance-layout-switch R2).
		distRel, included := distsource.Rel(src, rel)
		if !included {
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(distRel))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b = distpolicy.StripDynamicContributorSectionBytes(b)
		info, _ := d.Info()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, b, info.Mode().Perm()); err != nil {
			return err
		}
		copied++
		return nil
	})
	if err != nil {
		fatal(err)
	}
	neutralTemplates := map[string][]byte{}
	for rel, content := range distpolicy.NeutralPolicyTemplates() {
		neutralTemplates[rel] = content
	}
	for rel, content := range distpolicy.NeutralIndexTemplates() {
		neutralTemplates[rel] = content
	}
	for rel, content := range neutralTemplates {
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			fatal(err)
		}
		copied++
	}
	fmt.Printf("scaffold: %d files synced from pose-dist\n", copied)
}

// skip mirrors the exclusion rules of the drift test: .claude (symlinks),
// stray binaries, git noise.
func skip(rel string, d fs.DirEntry) bool {
	if strings.HasPrefix(rel, ".claude") {
		return true
	}
	// Allowlist (distpolicy): only what an instance actually reads is embedded.
	// Inclusion-by-default is what let a published product contract reach the
	// scaffold, and what made the binary carry the project's own specs,
	// reviews and release manifests. Files are matched by their scaffold path
	// (distsource.Rel); a directory is skipped only when nothing under it can
	// be embedded.
	if d.IsDir() && !distsource.Descend(rel) {
		return true
	}
	base := filepath.Base(rel)
	if base == "pose-mcp" || base == "pose-mcp-claude" {
		return true // binaries and legacy launchers are never embedded
	}
	if d.Type()&fs.ModeSymlink != 0 {
		return true
	}
	return false
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gen:", err)
	os.Exit(1)
}
