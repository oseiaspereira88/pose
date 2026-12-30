package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/index"
	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

func indexBuildFailure(err error) (string, string) {
	switch {
	case errors.Is(err, posepkg.ErrGovernanceReadViewUnknown):
		return "index-generation-read-view-unknown", "index input closure could not be proved: " + err.Error() + "; nothing was written"
	case errors.Is(err, posepkg.ErrGovernanceReadViewChanged):
		return "index-generation-read-view-changed", "index inputs changed during generation; nothing was written, run `pose index` again"
	}
	var buildErr *index.BuildFailure
	if errors.As(err, &buildErr) {
		return buildErr.Code, buildErr.Message
	}
	return "index-generation-read-view-unknown", "index generation could not be built safely: " + err.Error() + "; nothing was written"
}

func (op *patchRead) generateIndexGeneration(files posepkg.Files, root string, gate *gateOutput, out *cliout.Renderer, fail func(code, message string) int) int {
	resolver, project, err := posepkg.EnvironmentArtifactResolverIn(files, root, "")
	if err != nil {
		return fail("invalid-project-configuration", "invalid-project-configuration: "+err.Error())
	}
	store := posepkg.ProjectRead{Root: root, FS: files, Federation: posepkg.ProjectBinding{ProjectID: project, Resolver: &resolver}}
	preflight, err := captureIndexMaterialPreflight(store)
	if err != nil {
		code, message := indexBuildFailure(err)
		return fail(code, message)
	}

	status := 1
	guardErr := posepkg.WithGovernanceWriteGuardForProjects(store, "index.generate", preflight.Projects, func(guarded posepkg.ProjectRead) error {
		built, receipt, err := index.PublishCaptured(preflight, func() (index.Build, error) {
			return op.captureIndexGeneration(guarded)
		}, func(encoded map[string][]byte, inputs map[string]string) (posepkg.IndexGenerationReceipt, error) {
			// Capture prepares the verifier. Only the guarded source is writable.
			return posepkg.IndexWrites(guarded).PublishIndexGenerationChecked(encoded, inputs, op.verifySources)
		})
		if err != nil {
			failure, ok := err.(*index.PublishError)
			if !ok {
				code, message := indexBuildFailure(err)
				status = fail(code, message)
				return nil
			}
			publishErr := failure.Err
			switch {
			case receipt.Committed:
				out.RecordField("index_generation", receipt.GenerationID)
				status = fail(indexPublishCode(publishErr), fmt.Sprintf("generation %s was committed but not confirmed durable: %v; run `pose index --verify`", receipt.GenerationID, publishErr))
			case errors.Is(publishErr, posepkg.ErrIndexGenerationBusy):
				status = fail(indexPublishCode(publishErr), fmt.Sprintf("%v; nothing was written, run `pose index` again when it finishes", publishErr))
			default:
				status = fail(indexPublishCode(publishErr), fmt.Sprintf("publishing the index generation: %v (the previous generation stays in force; run `pose index` again)", publishErr))
			}
			return nil
		}
		out.RecordField("index_generation", receipt.GenerationID)
		if receipt.Previous != "" {
			out.RecordField("index_generation_previous", receipt.Previous)
		}
		if receipt.CleanupError != nil {
			out.Finding(cliout.Finding{State: cliout.StateWarning, Code: "index-generation-cleanup", Message: "retention of old index generations failed: " + receipt.CleanupError.Error()})
		}
		indexesDir := posepkg.InstancePath(root, "indexes")
		out.RecordField("indexes_dir", indexesDir)
		out.RecordCount("specs", built.Specs)
		out.RecordCount("roadmaps", built.Roadmaps)
		out.RecordCount("modules", built.Modules)
		out.RecordCount("delivery_findings", built.DeliveryFindings)
		gate.Verdict(cliout.StatePass, "POSE indexes updated at "+indexesDir, "indexes updated")
		status = 0
		return nil
	})
	if guardErr != nil {
		message := fmt.Sprintf("%v; nothing was written, run `pose index` again when the roots are available", guardErr)
		return fail(indexPublishCode(guardErr), message)
	}
	return status
}

func captureIndexMaterialPreflight(store posepkg.ProjectRead) (index.Preflight, error) {
	var preflight index.Preflight
	err := posepkg.WithGovernanceReadViewForIndexBuild(store, "index.generate.preflight", func(captured posepkg.ProjectRead) (bool, error) {
		material, err := posepkg.BuildIndexFederatedMaterialIn(captured)
		if err != nil {
			return false, err
		}
		preflight = index.Preflight{Projects: material.Projects, ReferencedProjects: material.ReferencedProjects}
		return material.RequiresPrimaryRevision, nil
	})
	if err != nil {
		return index.Preflight{}, err
	}
	return preflight, nil
}

func (op *patchRead) captureIndexGeneration(store posepkg.ProjectRead) (index.Build, error) {
	var built index.Build
	err := posepkg.WithGovernanceReadViewForIndexBuild(store, "index.generate", func(captured posepkg.ProjectRead) (bool, error) {
		op.verifySources = nil
		attempt, err := op.buildIndexGenerationIn(captured)
		if err != nil {
			return false, err
		}
		built = attempt
		return attempt.RequiresPrimaryRevision, nil
	})
	if err != nil {
		return index.Build{}, err
	}
	return built, nil
}

// buildIndexGenerationIn is a pure in-memory projection over the captured
// Store. It performs no publication and binds the exact federated projections
// it used to build the output files.
func (op *patchRead) buildIndexGenerationIn(store posepkg.ProjectRead) (index.Build, error) {
	files, root := store.FS, store.Root
	modules, manifests, dockers, charts, readmes, scanErr := scanModulesBoundedIn(files, root)
	if scanErr != nil {
		return index.Build{}, &index.BuildFailure{Code: "module-discovery-unavailable", Message: fmt.Sprintf("module discovery: %v", scanErr)}
	}
	metadataDefaults, metadata := loadModuleMetadataIn(files, root)
	repo, services, packages := index.RepositoryMap(modules, manifests, dockers, charts, readmes, metadataDefaults, metadata, posepkg.InstanceRel(store.Root, "indexes/module-metadata.json"))

	material, err := posepkg.BuildIndexFederatedMaterialIn(store)
	if err != nil {
		code := "index-material-unavailable"
		if strings.Contains(err.Error(), "federated roadmap ") {
			code = "federated-roadmap"
		}
		return index.Build{}, &index.BuildFailure{Code: code, Message: err.Error()}
	}
	specs := make([]index.SpecInput[posepkg.ArtifactResolution], 0, len(material.Specs))
	for _, spec := range material.Specs {
		specs = append(specs, index.SpecInput[posepkg.ArtifactResolution]{Slug: spec.Slug, Status: spec.Status, Path: spec.Path, DependsOn: spec.DependsOn, Priority: spec.Priority, Resolutions: material.SpecDependencyResolutions[spec.Slug]})
	}
	specGraph, ok := index.SpecGraph(root, store.Federation.ProjectID, specs)
	if !ok {
		return index.Build{}, &index.BuildFailure{Code: "conflicting-artifact-identity", Message: "conflicting-artifact-identity"}
	}
	roadmapMap := map[string]any{}
	for _, roadmap := range material.Roadmaps {
		roadmapMap[roadmap.Slug] = map[string]any{"status": roadmap.Status, "created_at": roadmap.CreatedAt, "depends_on": roadmap.DependsOn, "consumes": roadmap.Consumes, "milestones": roadmap.Milestones, "federated_acceptance": material.RoadmapAcceptances[roadmap.Slug], "path": relativePath(root, roadmap.Path)}
	}
	deliveryGraph, err := op.buildCurrentDeliveryGraphIn(files, root)
	if err != nil {
		return index.Build{}, &index.BuildFailure{Code: "delivery-integrity", Message: fmt.Sprintf("delivery integrity: %v", err)}
	}
	releaseStatus, err := posepkg.ReleaseHistory(store).GetReleaseStatus("")
	if err != nil {
		return index.Build{}, &index.BuildFailure{Code: "release-lifecycle", Message: fmt.Sprintf("release lifecycle: %v", err)}
	}
	encoded, err := index.Encode(repo, services, packages, specGraph, roadmapMap, deliveryGraph, releaseStatus)
	if err != nil {
		return index.Build{}, err
	}
	inputs, unknown := posepkg.IndexInputBindingsForFederatedMaterialIn(files, root, material.Projection)
	if len(unknown) > 0 {
		return index.Build{}, &index.BuildFailure{Code: "index-input-unknown", Message: "index inputs could not be bound: " + strings.Join(unknown, ", ")}
	}
	for _, name := range posepkg.IndexInputNames {
		if strings.TrimSpace(inputs[name]) == "" {
			return index.Build{}, &index.BuildFailure{Code: "index-input-unknown", Message: "required index input has no binding: " + name}
		}
	}
	retainPublishedIndexSource(store.Root, store.FS, store.Federation.ProjectID, material.SpecDependencyResolutions, specGraph, encoded, inputs)
	return index.Build{
		Encoded: encoded, Inputs: inputs, Projects: material.Projects, ReferencedProjects: material.ReferencedProjects,
		RequiresPrimaryRevision: material.RequiresPrimaryRevision, Specs: len(specs), Roadmaps: len(roadmapMap),
		Modules: len(modules), DeliveryFindings: len(deliveryGraph.Findings),
	}, nil
}

// A commit publishing only the index moves HEAD. Keep the source revision it
// recorded if rebuilding at that revision would reproduce every file and input.
// The normal output is already encoded. Only the temporary graph shares these
// resolution slices, and no foreign or redirected observation is rewritten.
func retainPublishedIndexSource(root string, files posepkg.Files, project string, resolutions map[string][]posepkg.ArtifactResolution, graph any, encoded map[string][]byte, inputs map[string]string) {
	var local []*posepkg.ArtifactResolution
	var head string
	for _, deps := range resolutions {
		for i := range deps {
			dep := &deps[i]
			if !dep.Resolved || dep.Identity.Project != project || dep.Redirected || dep.CanonicalIdentity != nil || dep.Revision == "" {
				continue
			}
			if head != "" && dep.Revision != head {
				return
			}
			head = dep.Revision
			local = append(local, dep)
		}
	}
	parent, published := posepkg.IndexPublicationSourceIn(files, root, head)
	if parent == "" {
		return
	}
	for _, dep := range local {
		dep.Revision = parent
	}
	candidate, err := json.MarshalIndent(graph, "", "  ")
	for _, dep := range local {
		dep.Revision = head
	}
	if err != nil {
		return
	}
	const name = "spec-graph.json"
	observed := encoded[name]
	encoded[name] = append(candidate, '\n')
	desc, err := posepkg.NewIndexGenerationDescriptor(encoded, inputs)
	if err != nil || !reflect.DeepEqual(desc, published) {
		encoded[name] = observed
	}
}
