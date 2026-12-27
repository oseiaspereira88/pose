package index

import (
	"path/filepath"
	"sort"
)

// ModuleManifest records the manifest path and the stack selected by its
// filename. Paths are relative to the project root and use slash separators.
type ModuleManifest struct {
	Path  string `json:"path"`
	Stack string `json:"stack"`
}

// ModuleDiscoveryInventory is the complete bounded decision input consumed by
// `pose index` when it builds repo-map.json. Keeping the scanner's decisions in
// one value lets the generation descriptor bind discovery without hashing
// unrelated source contents.
type ModuleDiscoveryInventory struct {
	Manifests     []ModuleManifest `json:"manifests"`
	Dockerfiles   []string         `json:"dockerfiles"`
	HelmCharts    []string         `json:"helm_charts"`
	Readmes       []string         `json:"readmes"`
	AndroidModule []string         `json:"android_modules"`
}

type Module struct {
	Name              string            `json:"name"`
	Path              string            `json:"path"`
	Language          string            `json:"language"`
	HasDockerfile     bool              `json:"hasDockerfile"`
	HasHelmChart      bool              `json:"hasHelmChart"`
	Owner             string            `json:"owner"`
	Criticality       string            `json:"criticality"`
	Domain            string            `json:"domain"`
	ValidationProfile string            `json:"validationProfile"`
	Metadata          map[string]string `json:"metadata"`
	MetadataStatus    map[string]any    `json:"metadataStatus"`
}

func ModuleManifestPaths(inventory ModuleDiscoveryInventory) []string {
	manifests := make([]string, 0, len(inventory.Manifests))
	for _, manifest := range inventory.Manifests {
		manifests = append(manifests, manifest.Path)
	}
	return manifests
}
func IndexedModulesFromInventory(root string, inventory ModuleDiscoveryInventory) []Module {
	byDir := map[string]string{}
	for _, manifest := range inventory.Manifests {
		moduleDir := filepath.Join(root, filepath.FromSlash(filepath.Dir(manifest.Path)))
		lang := manifest.Stack
		// Preserve repo-map's existing Javascript label for package.json.
		if lang == "node" {
			lang = "javascript"
		}
		// Inventory manifests are path-sorted, matching WalkDirIn's previous
		// lexical traversal and its last-recognized-manifest-wins behavior.
		byDir[moduleDir] = lang
	}
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	mods := make([]Module, 0, len(dirs))
	androidModules := make(map[string]bool, len(inventory.AndroidModule))
	for _, module := range inventory.AndroidModule {
		androidModules[module] = true
	}
	for _, d := range dirs {
		rel := RelativePath(root, d)
		if rel == "." {
			rel = ""
		}
		lang := byDir[d]
		if lang == "java" && androidModules[filepath.ToSlash(rel)] {
			lang = "android"
		}
		mods = append(mods, Module{Name: filepath.Base(d), Path: filepath.ToSlash(rel), Language: lang, HasDockerfile: ContainsParent(inventory.Dockerfiles, rel), HasHelmChart: ContainsParent(inventory.HelmCharts, rel)})
	}
	return mods
}
func ContainsParent(paths []string, parent string) bool {
	for _, p := range paths {
		if filepath.ToSlash(filepath.Dir(p)) == parent {
			return true
		}
	}
	return false
}
func RelativePath(root, path string) string {
	r, e := filepath.Rel(root, path)
	if e != nil {
		return path
	}
	return filepath.ToSlash(r)
}
