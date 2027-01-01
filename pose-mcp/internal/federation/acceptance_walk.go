package federation

import (
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// Roadmap is what acceptance reads of a roadmap: the edges it declares.
type Roadmap struct {
	Slug                string
	Active              bool
	DependsOn, Consumes []string
	Milestones          []Milestone
}

type Milestone struct{ After, Specs, Consumes []string }

// Edge is one reference a coordinator declares, read in Project.
type Edge struct{ Project, Raw, Relationship string }

// RoadmapEdges lists what a roadmap waits for, owns and consumes. A bare
// reference takes the kind its field implies.
func RoadmapEdges(project string, roadmap Roadmap) []Edge {
	edges := []Edge{}
	add := func(refs []string, kind, relationship string) {
		for _, raw := range refs {
			if raw == "" {
				continue
			}
			if !strings.Contains(raw, ":") {
				if kind == "milestone" {
					raw = "milestone:" + roadmap.Slug + "/" + raw
				} else {
					raw = kind + ":" + raw
				}
			}
			edges = append(edges, Edge{Project: project, Raw: raw, Relationship: relationship})
		}
	}
	add(roadmap.DependsOn, "roadmap", "prerequisite")
	add(roadmap.Consumes, "roadmap", "outcome-consumption")
	for _, milestone := range roadmap.Milestones {
		add(milestone.After, "milestone", "prerequisite")
		add(milestone.Specs, "spec", "ownership")
		add(milestone.Consumes, "roadmap", "outcome-consumption")
	}
	return edges
}

// ForeignEdges are the dependencies of a spec that name another project.
func ForeignEdges(project string, dependencies []string) []Edge {
	edges := []Edge{}
	for _, raw := range dependencies {
		ref, err := core.ParseArtifactRef(raw)
		if err != nil || ref.Project == "" || ref.Project == project {
			continue
		}
		edges = append(edges, Edge{Project: project, Raw: raw, Relationship: "prerequisite"})
	}
	return edges
}

// Source is a project an accepted dependency is proven in. Every function
// reads; acceptance writes nothing, in this project or another.
type Source struct {
	Root     string
	Roadmaps func() ([]Roadmap, error)
	// AtRevision refuses an artifact whose bytes are not those of its
	// resolved revision.
	AtRevision func(identity core.ArtifactRef, resolved Resolution) error
	// LastChange is the commit that last changed the artifact, empty when
	// it is unknown.
	LastChange func(identity core.ArtifactRef) string
	Trust      func() (FederatedProjectTrust, error)
	Prove      func(identity core.ArtifactRef, revision string) SourceProof
}

// StateError is a refusal that already has its resolution state.
type StateError string

func (e StateError) Error() string { return string(e) }

// Acceptance projects the dependencies of one coordinator and says what
// blocks them.
type Acceptance struct {
	Project      string
	Coordinator  core.ArtifactRef
	Policy       FederatedRoadmapPolicy
	PolicyDigest string
	Local        Source
	Resolve      func(project, raw string) Resolution
	// Graph names why the graph below a reference is invalid.
	Graph func(project, raw string) string
	// Open selects the project a dependency is proven in. Its error text is
	// the resolution state.
	Open func(project string) (Source, error)
	// ClosedLocally asks the terminal projection for a local milestone or
	// roadmap; nil leaves the status its members give it.
	ClosedLocally func(identity core.ArtifactRef) bool
	// Gitlink compares the commit the parent project pins for a nested
	// source. Its error text is the resolution state.
	Gitlink func(parent string, source Source, revision string) error
	Head    func(root string) string
}

const maxAcceptedDependencies = 256

// UncommittedSource is the state of an artifact that differs from its revision.
const UncommittedSource = "source-artifact-uncommitted"

// Report follows the edges and everything they depend on.
func (a Acceptance) Report(edges []Edge) FederatedRoadmapAcceptanceReport {
	revision := a.Head(a.Local.Root)
	coordinatorRevision := revision
	if stable := a.Local.LastChange(a.Coordinator); stable != "" {
		coordinatorRevision = stable
	}
	walk := acceptanceWalk{Acceptance: a, indexes: map[string]int{}, sources: map[string]Source{a.Project: a.Local}, revisions: map[string]string{},
		report: FederatedRoadmapAcceptanceReport{Manifest: FederatedRoadmapManifest{
			SchemaVersion: 1, Coordinator: a.Coordinator, CoordinatorRevision: coordinatorRevision,
			TrustPolicyDigest: a.PolicyDigest, Dependencies: []FederatedDependency{},
		}, Blockers: []string{}}}
	if revision != "" {
		walk.revisions[a.Project] = revision
	}
	for _, edge := range edges {
		walk.queue = append(walk.queue, queuedEdge{Edge: edge, parent: edge.Project})
	}
	visited := map[string]bool{}
	for len(walk.queue) > 0 {
		item := walk.queue[0]
		walk.queue = walk.queue[1:]
		resolved := a.Resolve(item.Project, item.Raw)
		if resolved.Identity.Project == "" {
			resolved.Identity.Project = item.Project
		}
		key := resolved.Identity.String()
		if visited[key] {
			walk.relate(key, item.Relationship)
			continue
		}
		if len(visited) >= maxAcceptedDependencies {
			walk.block("resolution-limit")
			break
		}
		visited[key] = true
		walk.visit(item, key, resolved)
	}
	for project, selected := range walk.revisions {
		if selected == "" {
			continue
		}
		source, ok := walk.sources[project]
		if ok && a.Head(source.Root) != selected {
			walk.block("source-snapshot-changed-during-resolution:" + project)
		}
	}
	walk.block(OwnershipConflicts(walk.sources, a.Resolve)...)
	return Finalize(walk.report)
}

// Blocked is the report of a coordinator whose dependencies cannot be read.
func Blocked(coordinator core.ArtifactRef, revision, blocker string) FederatedRoadmapAcceptanceReport {
	manifest := FederatedRoadmapManifest{SchemaVersion: 1, Coordinator: coordinator, CoordinatorRevision: revision, Dependencies: []FederatedDependency{}, Blockers: []string{blocker}}
	manifest.Digest = CanonicalDigest(manifest)
	return FederatedRoadmapAcceptanceReport{Manifest: manifest, Blockers: []string{blocker}}
}

type queuedEdge struct {
	Edge
	parent string
}

type acceptanceWalk struct {
	Acceptance
	report    FederatedRoadmapAcceptanceReport
	queue     []queuedEdge
	indexes   map[string]int
	sources   map[string]Source
	revisions map[string]string
}

func (w *acceptanceWalk) block(blockers ...string) {
	w.report.Blockers = append(w.report.Blockers, blockers...)
}

// relate records another relationship of a dependency already projected.
func (w *acceptanceWalk) relate(key, relationship string) {
	index, ok := w.indexes[key]
	if !ok {
		return
	}
	entry := &w.report.Manifest.Dependencies[index]
	if relationship == entry.Relationship {
		return
	}
	for _, known := range entry.Relationships {
		if known == relationship {
			return
		}
	}
	entry.Relationships = append(entry.Relationships, relationship)
	sort.Strings(entry.Relationships)
	entry.Relationship = entry.Relationships[0]
}

func (w *acceptanceWalk) visit(item queuedEdge, key string, resolved Resolution) {
	entry := FederatedDependency{Ref: key, Relationship: item.Relationship, Relationships: []string{item.Relationship}, Identity: resolved.Identity,
		ResolutionState: resolved.State, Status: resolved.Status, SourceRevision: resolved.Revision, SourceDigest: resolved.Digest}
	w.indexes[key] = len(w.report.Manifest.Dependencies)
	defer func() { w.report.Manifest.Dependencies = append(w.report.Manifest.Dependencies, entry) }()
	refuse := func(state string) {
		entry.ResolutionState = state
		w.block(key + ":" + state)
	}
	if !resolved.Resolved {
		w.block(key + ":" + resolved.State)
		return
	}
	// The dependency keeps the identity it was named by, as the manifest
	// records it; a transferred artifact is proven at its canonical
	// destination: its store, revision, trust and closeout (review
	// round 7, N25). The resolver authorized the redirect chain.
	proven := resolved.Identity
	if resolved.CanonicalIdentity != nil {
		proven = *resolved.CanonicalIdentity
	}
	if selected, exists := w.revisions[proven.Project]; exists && selected != "" && resolved.Revision != selected {
		w.block(key + ":source-revision-changed-during-resolution")
	} else if !exists && resolved.Revision != "" {
		w.revisions[proven.Project] = resolved.Revision
	}
	sound := true
	if reason := w.Graph(item.Project, item.Raw); reason != "" {
		sound = false
		refuse(reason)
	}
	if resolved.Status != "done" {
		sound = false
		w.block(key + ":not-done")
	}
	source, err := w.Open(proven.Project)
	if err != nil {
		refuse(err.Error())
		return
	}
	w.sources[proven.Project] = source
	closable := sound
	if err := source.AtRevision(proven, resolved); err != nil {
		sound = false
		entry.ResolutionState = err.Error()
		blocker := key + ":" + err.Error()
		if err.Error() == UncommittedSource {
			blocker += ": commit the artifact, its working file differs from its revision"
		}
		w.block(blocker)
	}
	if proven.Project == w.Project {
		// Same-project dependencies need the revision of their own artifact.
		// Using repository HEAD makes every unrelated evidence commit stale a
		// sealed milestone or roadmap. External dependencies retain the explicit
		// whole-repository pin checked below.
		if stable := source.LastChange(proven); stable != "" {
			entry.SourceRevision = stable
		}
		// Under an adopted closeout review policy a local milestone or
		// roadmap is closed by its explicit close, never by the status
		// its members give it: the edge asks the terminal projection,
		// along a chain that stops at a cycle (review round 6, N22).
		if closable && w.ClosedLocally != nil && (proven.Kind == "milestone" || proven.Kind == "roadmap") && !w.ClosedLocally(proven) {
			w.block(key + ":closeout-not-terminal")
		}
	} else if w.trusted(item, proven, source, resolved.Revision, &entry, refuse) && sound {
		// Do not recurse into source closeout when graph traversal has already
		// found a cycle or stale artifact. The blocker is conclusive, and
		// recursively asking each side of a cycle for its review would never
		// converge.
		proof := source.Prove(proven, resolved.Revision)
		entry.ReviewBundleID, entry.ReviewBundleDigest = proof.BundleID, proof.BundleDigest
		entry.ImplementationDigest, entry.PlanDigest = proof.SubjectDigest, proof.PlanDigest
		entry.GoverningContracts, entry.Evidence = proof.Contracts, proof.Evidence
		w.block(proof.Blockers...)
		if len(proof.Blockers) > 0 {
			entry.ResolutionState = "source-evidence-incomplete"
		}
	}
	for _, dep := range resolved.Dependencies {
		w.queue = append(w.queue, queuedEdge{Edge: Edge{Project: dep.Project, Raw: dep.String(), Relationship: "prerequisite"}, parent: proven.Project})
	}
}

// trusted records the governance inputs of a foreign source and reports
// whether the consumer accepted exactly those.
func (w *acceptanceWalk) trusted(item queuedEdge, proven core.ArtifactRef, source Source, revision string, entry *FederatedDependency, refuse func(string)) bool {
	pin, err := source.Trust()
	if err != nil {
		refuse(err.Error())
	} else {
		entry.SourceContractDigest, entry.SourcePolicyDigest = pin.ContractDigest, pin.PolicyDigest
	}
	if !w.Policy.Enabled {
		refuse("consumer-trust-not-adopted")
		return false
	}
	if err != nil {
		return false
	}
	accepted, exists := w.Policy.TrustedProjects[proven.Project]
	if !exists {
		refuse("consumer-trust-not-adopted")
		return false
	}
	if accepted != pin {
		refuse("consumer-trust-stale")
		return false
	}
	// An edge that remains inside the selected source repository inherits
	// that repository's pin.
	if proven.Project != item.parent {
		if err := w.Gitlink(item.parent, source, revision); err != nil {
			refuse(err.Error())
			return false
		}
	}
	return true
}

// OwnershipConflicts names every spec two active roadmaps own.
func OwnershipConflicts(sources map[string]Source, resolve func(project, raw string) Resolution) []string {
	owners := map[string]string{}
	blockers := []string{}
	for project, source := range sources {
		roadmaps, err := source.Roadmaps()
		if err != nil {
			blockers = append(blockers, "federated-ownership-unavailable:"+project)
			continue
		}
		for _, roadmap := range roadmaps {
			if !roadmap.Active {
				continue
			}
			for _, milestone := range roadmap.Milestones {
				for _, raw := range milestone.Specs {
					if !strings.Contains(raw, ":") {
						raw = "spec:" + raw
					}
					resolved := resolve(project, raw)
					if !resolved.Resolved || resolved.Identity.Kind != "spec" {
						continue
					}
					key := resolved.Identity.String()
					owner := (core.ArtifactRef{Project: project, Kind: "roadmap", Slug: roadmap.Slug}).String()
					if previous := owners[key]; previous != "" && previous != owner {
						blockers = append(blockers, "conflicting-roadmap-ownership:"+key)
					} else {
						owners[key] = owner
					}
				}
			}
		}
	}
	return uniqueSorted(blockers)
}
