package cli

// Stack-to-extension resolution (spec pose-adaptive-rule-delivery,
// github.com/oseiaspereira88/pose issues #21/#24). A curated, small
// mapping — not a catalog — matching what actually exists today: two
// content extensions produced by pose-domain-rule-extension-migration
// plus the pre-existing pose-rule-kubernetes. `node` deliberately does
// not map to a stack name alone: pose-rule-frontend-react is about React
// specifically, and a Node.js backend with no React dependency must never
// be recommended it (R3) — the exact "wrong rule for the stack" complaint
// issue #21/#24 raised about the old embedded-by-default machinery.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

// ruleExtensionByStack maps a stack-detection domain (module-metadata.json's
// "domain" field, as written by seedModuleMetadataFromDiscovery) to the
// extension ID that applies unconditionally — every stack needing an extra
// content check (currently only "node") is resolved by resolveRuleExtension
// instead of appearing here.
var ruleExtensionByStack = map[string]string{
	"go":                 "pose-rule-backend-go",
	"python":             "pose-rule-backend-python",
	"rust":               "pose-rule-backend-rust",
	"java":               "pose-rule-backend-java",
	"dotnet":             "pose-rule-backend-dotnet",
	"cloudflare-workers": "pose-rule-serverless-cloudflare",
}

// resolveRuleExtension resolves the rule extension matching a discovered
// module's stack, or ok=false when no extension applies — including when
// the stack is real but no extension has been authored for it yet (R2),
// and when the manifest-level signal is too coarse on its own (Node without
// a confirmed React/Vue/Svelte dependency — R3).
func resolveRuleExtension(root, modulePath, stack string) (string, bool) {
	if id, ok := ruleExtensionByStack[stack]; ok {
		return id, true
	}
	if stack == "node" {
		if hasReactDependency(root, modulePath) {
			return "pose-rule-frontend-react", true
		}
		if hasVueDependency(root, modulePath) {
			return "pose-rule-frontend-vue", true
		}
		if hasSvelteDependency(root, modulePath) {
			return "pose-rule-frontend-svelte", true
		}
	}
	return "", false
}

// hasReactDependency reports whether modulePath's package.json lists
// "react" under dependencies or devDependencies.
func hasReactDependency(root, modulePath string) bool {
	return hasPackageDependency(root, modulePath, "react")
}

// hasVueDependency reports whether modulePath's package.json lists
// "vue" or "nuxt" under dependencies or devDependencies.
func hasVueDependency(root, modulePath string) bool {
	return hasPackageDependency(root, modulePath, "vue", "nuxt", "@vue/runtime-core")
}

// hasSvelteDependency reports whether modulePath's package.json lists
// "svelte" or "@sveltejs/kit" under dependencies or devDependencies.
func hasSvelteDependency(root, modulePath string) bool {
	return hasPackageDependency(root, modulePath, "svelte", "@sveltejs/kit")
}

func hasPackageDependency(root, modulePath string, names ...string) bool {
	raw, ok := readProjectManifest(root, filepath.Join(filepath.FromSlash(modulePath), "package.json"))
	if !ok {
		return false
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return false
	}
	for _, name := range names {
		if _, ok := pkg.Dependencies[name]; ok {
			return true
		}
		if _, ok := pkg.DevDependencies[name]; ok {
			return true
		}
	}
	return false
}

// ruleExtensionFile maps an extension ID to the rule file it installs
// under .pose/rules/, for the doctor advisory's "already installed?" check.
var ruleExtensionFile = map[string]string{
	"pose-rule-backend-go":            "backend-go.md",
	"pose-rule-backend-python":        "backend-python.md",
	"pose-rule-backend-rust":          "backend-rust.md",
	"pose-rule-backend-java":          "backend-java.md",
	"pose-rule-backend-dotnet":        "backend-dotnet.md",
	"pose-rule-serverless-cloudflare": "serverless-cloudflare.md",
	"pose-rule-infra-terraform":       "infra-terraform.md",
	"pose-rule-frontend-react":        "frontend-react.md",
	"pose-rule-frontend-vue":          "frontend-vue.md",
	"pose-rule-frontend-svelte":       "frontend-svelte.md",
	"pose-rule-infra-docker":          "infra-docker.md",
	"pose-rule-cicd-github-actions":   "cicd-github-actions.md",
	"pose-rule-kubernetes":            "kubernetes.md",
}

// ruleExtensionInstalled reports whether the extension's rule file is
// already present at .pose/rules/<file>.md — either because the operator
// already installed it, or because it predates the migration to
// extensions and still lives on disk untouched (deliverMachinery never
// deletes a retired file). Either way, no advisory is needed.
func ruleExtensionInstalled(root, ruleFile string) bool {
	state, _ := ruleFileState(root, ruleFile)
	return state == ruleFileReadable
}

// State of a rule file: a rule is installed when a regular file can be read, absent when
// there is none, and unreadable when something is there (or the directory cannot be
// looked into) and cannot be read. Only the first two say anything about an extension.
const (
	ruleFileReadable   = "readable"
	ruleFileAbsent     = "absent"
	ruleFileUnreadable = "unreadable"
)

func ruleFileState(root, ruleFile string, operationFiles ...posepkg.Files) (string, error) {
	files := posepkg.NativeFiles()
	if len(operationFiles) > 0 {
		files = posepkg.FilesOrNative(operationFiles[0])
	}
	rulesDir := filepath.Join(root, ".pose", "rules")
	path := filepath.Join(rulesDir, ruleFile)
	// The directory of the rules first: one that is there as an entry and cannot be looked into
	// (a link to a place that was lost, no access) is a loss, not a project without rules.
	if _, lerr := files.Lstat(rulesDir); lerr == nil {
		if _, serr := files.Stat(rulesDir); serr != nil {
			return ruleFileUnreadable, fmt.Errorf("the rules directory %s cannot be read: %w", rulesDir, serr)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return ruleFileUnreadable, lerr
	} else {
		return ruleFileAbsent, nil
	}
	linfo, lerr := files.Lstat(path)
	if errors.Is(lerr, os.ErrNotExist) {
		return ruleFileAbsent, nil
	}
	if lerr != nil {
		return ruleFileUnreadable, lerr
	}
	info, err := files.Stat(path)
	if err != nil {
		if linfo.Mode()&os.ModeSymlink != 0 {
			// The rule is there as a link whose target was lost: not an absent rule.
			return ruleFileUnreadable, fmt.Errorf("%s is a link whose target cannot be read: %w", path, err)
		}
		return ruleFileUnreadable, err
	}
	if !info.Mode().IsRegular() {
		return ruleFileUnreadable, fmt.Errorf("%s is not a regular file", path)
	}
	file, err := files.Open(path)
	if err != nil {
		return ruleFileUnreadable, err
	}
	file.Close()
	return ruleFileReadable, nil
}

// maxProjectManifestBytes bounds the manifest the doctor reads.
const maxProjectManifestBytes = 1 << 20

// readProjectManifest reads a regular file named by a path that comes from
// module-metadata.json. The open itself is confined to the project by
// os.Root, so `..`, an absolute path or a link that leaves the project is
// refused even when the path changes after any earlier check; a special
// file or one over the bound is not read (spec
// pose-module-metadata-typed-fields-keep-string-readers, review rounds 2
// and 3, N5, N7, N11).
func readProjectManifest(root, rel string) ([]byte, bool) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, false
	}
	defer dir.Close()
	// The type is checked before the file is opened for data, so a device or
	// a FIFO named as a manifest is never opened; the open does not block and
	// the type is checked again on the open file (review round 6, N20; the
	// window between the two is L3).
	if info, err := dir.Stat(rel); err != nil || !info.Mode().IsRegular() || info.Size() > maxProjectManifestBytes {
		return nil, false
	}
	f, err := dir.OpenFile(rel, os.O_RDONLY|manifestOpenFlags, 0)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxProjectManifestBytes {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxProjectManifestBytes+1))
	if err != nil || len(raw) > maxProjectManifestBytes {
		return nil, false
	}
	return raw, true
}
