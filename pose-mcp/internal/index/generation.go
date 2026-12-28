package index

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Build struct {
	Encoded                 map[string][]byte
	Inputs                  map[string]string
	Projects                []string
	ReferencedProjects      []string
	RequiresPrimaryRevision bool
	Specs                   int
	Roadmaps                int
	Modules                 int
	DeliveryFindings        int
}

type Preflight struct {
	Projects           []string
	ReferencedProjects []string
}

type BuildFailure struct {
	Code    string
	Message string
}

func (e *BuildFailure) Error() string { return e.Message }

func expandedIndexMaterialProjects(preflight Preflight, guarded Build) []string {
	initialProjects := make(map[string]bool, len(preflight.Projects))
	for _, project := range preflight.Projects {
		initialProjects[project] = true
	}
	initialReferences := make(map[string]bool, len(preflight.ReferencedProjects))
	for _, project := range preflight.ReferencedProjects {
		initialReferences[project] = true
	}
	expanded := []string{}
	for _, project := range guarded.Projects {
		if !initialProjects[project] {
			expanded = append(expanded, project)
		}
	}
	for _, project := range guarded.ReferencedProjects {
		if !initialReferences[project] {
			expanded = append(expanded, project)
		}
	}
	return UniqueSortedStrings(expanded)
}

func UniqueSortedStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	sort.Strings(values)
	unique := values[:1]
	for _, value := range values[1:] {
		if value != unique[len(unique)-1] {
			unique = append(unique, value)
		}
	}
	return unique
}

// PublishCaptured runs inside the caller's project guard. Capture must finish
// its read audit before returning. Keep failures after publication distinct
// because the descriptor may already have been committed.
func PublishCaptured[R any](preflight Preflight, capture func() (Build, error), publish func(map[string][]byte, map[string]string) (R, error)) (Build, R, error) {
	var zero R
	built, err := capture()
	if err != nil {
		return Build{}, zero, err
	}
	if extra := expandedIndexMaterialProjects(preflight, built); len(extra) > 0 {
		return Build{}, zero, &BuildFailure{Code: "index-material-expanded", Message: "federated index material expanded after root preflight (" + strings.Join(extra, ", ") + "); nothing was written, rerun `pose index`"}
	}
	receipt, err := publish(built.Encoded, built.Inputs)
	if err != nil {
		return built, receipt, &PublishError{Err: err}
	}
	return built, receipt, nil
}

type PublishError struct{ Err error }

func (e *PublishError) Error() string { return e.Err.Error() }
func (e *PublishError) Unwrap() error { return e.Err }

// RepositoryMap copies metadata before merging so each module receives an
// independent set of defaults. The ordering matches module discovery.
func RepositoryMap(modules []Module, manifests, dockers, charts, readmes []string, metadataDefaults map[string]string, metadata map[string]map[string]string, sourcePath string) (map[string]any, []Module, []Module) {
	apps, services, packages := []Module{}, []Module{}, []Module{}
	for _, module := range modules {
		decl := metadata[module.Path]
		defaults := map[string]string{"owner": "unknown", "criticality": "medium", "domain": "unknown", "validationProfile": "baseline"}
		for key, value := range metadataDefaults {
			if value != "" {
				defaults[key] = value
			}
		}
		missing := []string{}
		for key := range defaults {
			if value := decl[key]; value != "" {
				defaults[key] = value
			} else {
				missing = append(missing, key)
			}
		}
		sort.Strings(missing)
		module.Owner = defaults["owner"]
		module.Criticality = defaults["criticality"]
		module.Domain = defaults["domain"]
		module.ValidationProfile = defaults["validationProfile"]
		module.Metadata = defaults
		source := "declared"
		if len(decl) == 0 {
			source = "defaulted"
		} else if len(missing) > 0 {
			source = "partial"
		}
		module.MetadataStatus = map[string]any{"isComplete": len(missing) == 0 && len(decl) > 0, "source": source, "missingFields": missing}
		lower := strings.ToLower(module.Path + "/" + module.Name)
		if strings.Contains(lower, "service") || strings.Contains(lower, "/services/") {
			services = append(services, module)
		} else if strings.Contains(lower, "/app") || strings.Contains(lower, "web") || strings.Contains(lower, "portal") || strings.HasSuffix(lower, "-ui") {
			apps = append(apps, module)
		} else {
			packages = append(packages, module)
		}
	}
	repo := map[string]any{"root": ".", "apps": apps, "services": services, "packages": packages, "manifests": manifests, "dockerfiles": dockers, "helmCharts": charts, "readmes": readmes, "moduleMetadata": map[string]any{"schemaVersion": 1, "source": sourcePath}}

	return repo, services, packages
}

// Encode produces the complete seven-file set in memory. Delivery owns
// its compact representation. Each file has one trailing newline.
func Encode(repo map[string]any, services, packages []Module, specGraph any, roadmapMap map[string]any, deliveryGraph interface{ IndexJSON() ([]byte, error) }, releaseStatus any) (map[string][]byte, error) {
	var err error
	outputs := map[string]any{"repo-map.json": repo, "services.json": services, "packages.json": packages, "spec-graph.json": specGraph, "roadmaps.json": map[string]any{"schemaVersion": 1, "roadmaps": roadmapMap}, "delivery-integrity.json": deliveryGraph, "releases.json": releaseStatus}
	encoded := make(map[string][]byte, len(outputs))
	for name, value := range outputs {
		var raw []byte
		if name == "delivery-integrity.json" {
			raw, err = deliveryGraph.IndexJSON()
		} else {
			raw, err = json.MarshalIndent(value, "", "  ")
		}
		if err != nil {
			return nil, &BuildFailure{Code: "encode", Message: fmt.Sprintf("encoding %s: %v", name, err)}
		}
		encoded[name] = append(raw, '\n')
	}
	return encoded, nil
}
