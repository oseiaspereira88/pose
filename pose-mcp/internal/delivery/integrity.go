package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

const DeliveryIntegritySchemaVersion = 1

type DeliveryTarget struct {
	Spec       string `json:"spec"`
	Ref        string `json:"ref"`
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Module     string `json:"module"`
	Profile    string `json:"profile"`
	Entrypoint string `json:"entrypoint"`
}

type DeliveryValidationResult struct {
	ID               string            `json:"id"`
	Module           string            `json:"module"`
	Check            string            `json:"check"`
	EvidenceClass    string            `json:"evidence_class"`
	Severity         string            `json:"severity,omitempty"`
	Outcome          string            `json:"outcome"`
	GitHead          string            `json:"git_head,omitempty"`
	GeneratedAt      string            `json:"generated_at,omitempty"`
	ProvenanceDigest string            `json:"provenance_digest,omitempty"`
	Report           string            `json:"report,omitempty"`
	ScopeProvenance  map[string]string `json:"scope_provenance,omitempty"`
	// MaterialProvenance binds the result to the material of each scope (ADR
	// validation-evidence-binds-to-validated-material).
	MaterialProvenance map[string]string `json:"material_provenance,omitempty"`
	// Target and TargetSpec name the one delivery target a result observed —
	// a delegated smoke run's — which it is evidence of and of no other
	// (spec pose-delegated-verdict-destinations R2; review round 1, B03).
	Target     string `json:"target,omitempty"`
	TargetSpec string `json:"target_spec,omitempty"`
}

type RoadmapCriterion struct {
	ManualAssurance string   `json:"manual_assurance,omitempty"`
	Roadmap         string   `json:"roadmap"`
	ID              string   `json:"id"`
	Refs            []string `json:"refs"`
	Raw             string   `json:"raw"`
	Passed          bool     `json:"passed"`
	Reasons         []string `json:"reasons,omitempty"`
}

type DeliveryIntegrityGraph struct {
	SchemaVersion     int                        `json:"schema_version"`
	InputDigest       string                     `json:"input_digest"`
	ProvenanceDigest  string                     `json:"provenance_digest,omitempty"`
	Nodes             []DeliveryIntegrityNode    `json:"nodes"`
	Edges             []DeliveryIntegrityEdge    `json:"edges"`
	Claims            []ArtifactClaim            `json:"claims"`
	ChangeSets        []ChangeSet                `json:"change_sets"`
	Reverse           map[string][]string        `json:"reverse"`
	Findings          []DeliveryIntegrityFinding `json:"findings"`
	Deliveries        []DeliveryTarget           `json:"deliveries,omitempty"`
	ValidationResults []DeliveryValidationResult `json:"validation_results,omitempty"`
	RoadmapCriteria   []RoadmapCriterion         `json:"roadmap_criteria,omitempty"`
	// PreBaseline counts the undeclared changes the history baseline leaves
	// unjudged; they are information, not findings.
	PreBaseline int                 `json:"pre_baseline,omitempty"`
	Paths       map[string][]string `json:"paths,omitempty"`
	// Archivals lists the release archivals that resolved a claim (spec
	// pose-release-archival-attested-by-the-ledger).
	Archivals []ArchivedFragment `json:"archivals,omitempty"`
	// Removals lists the later removals that resolved a claim (spec
	// pose-delivery-later-removal).
	Removals []ArtifactRemoval `json:"removals,omitempty"`
}

// ArtifactRemoval is what Git says about a path a spec declares removed and
// that is absent at the head (spec pose-delivery-later-removal R1–R3): the
// commit of the removing spec's change set that deleted it, and, for each
// other spec that declares the path created or modified, the deletion that
// all of that spec's changes to the path precede (Supersedes, spec to
// deleting commit) or why none does (Refusals). Commit is the first deleting
// commit, empty when the removing spec's change set deletes nothing there.
type ArtifactRemoval struct {
	Spec       string            `json:"spec"`
	Path       string            `json:"path"`
	Commit     string            `json:"commit,omitempty"`
	Supersedes map[string]string `json:"supersedes,omitempty"`
	Refusals   map[string]string `json:"refusals,omitempty"`
}

// SpecNode is a spec as the graph shows it.
type SpecNode struct{ Slug, Status string }

// GraphInput is what the delivery graph is built from.
type GraphInput struct {
	Specs      []SpecNode
	Claims     []ArtifactClaim
	ChangeSets []ChangeSet
	// Tracked are the paths the selected head tracks. Empty, no claim is judged
	// on whether its artifact exists.
	Tracked  []string
	Policy   ArtifactPolicy
	Archived []ArchivedFragment
	Removals []ArtifactRemoval
	// Relocations is the journal of the moves the engine made, and
	// JournalUnreadable why it could not be read.
	Relocations       Relocations
	JournalUnreadable string
	// LayoutV1 maps a path of a layout-2 instance to the vocabulary claims are
	// written in. Nil for a layout-1 instance.
	LayoutV1 func(string) string
}

// BuildIntegrity builds the graph of declared and observed changes. What a
// release archived, a later spec removed or the engine moved satisfies the
// existence of a declared artifact.
func BuildIntegrity(in GraphInput) DeliveryIntegrityGraph {
	specs, claims, changeSets, tracked, policy := in.Specs, in.Claims, in.ChangeSets, in.Tracked, in.Policy
	archived, removals, relocated, journalUnreadable := in.Archived, in.Removals, in.Relocations, in.JournalUnreadable
	// The graph speaks the layout-1 vocabulary claims are written in: tracked
	// and observed paths of a layout-2 instance are mapped back, so a claim
	// matches in both layouts and the published graph does not depend on
	// the layout (spec pose-instance-path-resolver).
	// A layout-1 instance keeps every path as recorded: a file whose name has
	// the shape of a layout-2 path is its own file there, and the published
	// graph stays byte for byte what it was (R4; batch round 23,
	// Resolver6Identity).
	if in.LayoutV1 != nil {
		toV1 := layoutV1(in.LayoutV1)
		tracked, changeSets = toV1.tracked(tracked), toV1.changeSets(changeSets)
		// Claims are read in the same vocabulary, so a claim spelled with a
		// layout-2 path matches the file it names (batch review F14).
		claims = toV1.claims(claims)
	}
	graph := DeliveryIntegrityGraph{SchemaVersion: DeliveryIntegritySchemaVersion, Claims: append([]ArtifactClaim{}, claims...), ChangeSets: append([]ChangeSet{}, changeSets...), Reverse: map[string][]string{}, Nodes: []DeliveryIntegrityNode{}, Edges: []DeliveryIntegrityEdge{}, Findings: []DeliveryIntegrityFinding{}}
	sort.Slice(graph.Claims, func(i, j int) bool { return ClaimKey(graph.Claims[i]) < ClaimKey(graph.Claims[j]) })
	sort.Slice(graph.ChangeSets, func(i, j int) bool { return graph.ChangeSets[i].ID < graph.ChangeSets[j].ID })
	claimBySpec := map[string][]ArtifactClaim{}
	claimedPaths := map[string]bool{}
	trackedSet := map[string]bool{}
	normalizedTrackedSet := map[string]bool{}
	for _, path := range tracked {
		p := filepath.ToSlash(path)
		trackedSet[p] = true
		normalizedTrackedSet[NormalizeSpecPath(p)] = true
	}
	isTracked := func(path string) bool {
		return len(tracked) == 0 || trackedSet[path] || normalizedTrackedSet[NormalizeSpecPath(path)]
	}
	ledger := NewArchivalLedger(archived, isTracked)
	// recordArchival records a release archival that resolved a claim: the
	// declared artifact is archived-by the release, which archives the file at
	// its new path, and that path counts as claimed by the spec.
	recordArchival := func(a ArchivedFragment) {
		for _, used := range graph.Archivals {
			if used == a {
				return
			}
		}
		graph.Archivals = append(graph.Archivals, a)
		claimedPaths[a.Archived] = true
		graph.Reverse[a.Archived] = AppendUnique(graph.Reverse[a.Archived], a.Spec)
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "release:" + a.Version, Type: "release", Attributes: map[string]string{"version": a.Version}})
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + a.Archived, Type: "artifact", Attributes: map[string]string{"path": a.Archived}})
		graph.Edges = append(graph.Edges,
			DeliveryIntegrityEdge{From: "artifact:" + a.Pending, To: "release:" + a.Version, Type: "archived-by"},
			DeliveryIntegrityEdge{From: "release:" + a.Version, To: "artifact:" + a.Archived, Type: "archives"})
	}
	// recordRemoval records a later removal that satisfied a claim: the
	// artifact is removed-by the removing spec, at the deleting commit.
	recordRemoval := func(r ArtifactRemoval, claim ArtifactClaim) {
		used := false
		for _, have := range graph.Removals {
			if have.Spec == r.Spec && have.Path == r.Path {
				used = true
			}
		}
		if !used {
			graph.Removals = append(graph.Removals, r)
		}
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "spec:" + r.Spec, Type: "spec"})
		graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "artifact:" + claim.Path, To: "spec:" + r.Spec, Type: "removed-by"})
	}
	// recordRelocation resolves a missing path through the journal and
	// records the move with a destination node a client can traverse and
	// look up (batch round 28, GraphDanglingEdge).
	recordRelocation := func(path string) bool {
		to, ok := relocated.Destination(path, func(p string) bool { return trackedSet[p] || normalizedTrackedSet[NormalizeSpecPath(p)] })
		if !ok {
			return false
		}
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + to, Type: "artifact", Attributes: map[string]string{"path": to}})
		for _, owner := range graph.Reverse[path] {
			graph.Reverse[to] = AppendUnique(graph.Reverse[to], owner)
		}
		graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "artifact:" + path, To: "artifact:" + to, Type: "relocated-to"})
		return true
	}
	for _, claim := range graph.Claims {
		claimBySpec[claim.Spec] = append(claimBySpec[claim.Spec], claim)
		if claim.Action == "none" {
			continue
		}
		paths := []string{claim.Path}
		if claim.Action == "renamed" {
			paths = []string{claim.OldPath, claim.NewPath}
		}
		for _, path := range paths {
			claimedPaths[path] = true
			claimedPaths[NormalizeSpecPath(path)] = true
			graph.Reverse[path] = AppendUnique(graph.Reverse[path], claim.Spec)
			graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + path, Type: "artifact", Attributes: map[string]string{"path": path}})
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + claim.Spec, To: "artifact:" + path, Type: "declares"})
		}
		existencePath := claim.Path
		if claim.Action == "renamed" {
			existencePath = claim.NewPath
		}
		if len(tracked) > 0 && (claim.Action == "created" || claim.Action == "modified" || claim.Action == "renamed") && !trackedSet[existencePath] && !normalizedTrackedSet[NormalizeSpecPath(existencePath)] {
			message := "declared current artifact is not tracked at the selected head"
			// A renamed artifact the engine moved afterwards is where the
			// journal says its new path went (GraphLayoutAndRename).
			// A renamed claim whose new path is a pending fragment goes
			// through the release ledger like any other claim of one: a
			// move does not stand in for the manifest's owner and digest
			// checks (batch round 30, J12Ledger).
			if claim.Action == "renamed" {
				a, note, ok := ledger.Resolve(claim.Spec, existencePath, "")
				if ok {
					recordArchival(a)
					continue
				}
				if note != "" {
					message += "; " + note
				} else if recordRelocation(existencePath) {
					continue
				}
			}
			if claim.Action != "renamed" {
				// A fragment the spec created and a release then archived
				// is where the manifest says it went.
				a, note, ok := ledger.Resolve(claim.Spec, claim.Path, "")
				if ok {
					recordArchival(a)
					continue
				}
				if note != "" {
					message += "; " + note
				}
				// A file the engine moved is where its journal entry says
				// (spec pose-instance-relocation-journal R4) — unless the
				// release ledger already refused it: a pending fragment is
				// resolved by the ledger alone, and a move does not clear a
				// rejected manifest (batch round 28, ReleaseLedgerBypass).
				if note == "" && recordRelocation(claim.Path) {
					continue
				}
				// A later spec that removed the file, after this spec's
				// change to it, is where it went (spec
				// pose-delivery-later-removal R1–R3).
				if r, note, ok := laterRemoval(removals, claim); ok {
					recordRemoval(r, claim)
					continue
				} else if note != "" {
					message += "; " + note
				}
			}
			hint := "correct the exact path or commit the artifact before closeout"
			if problem := relocated.destinationProblem[claim.Path]; problem != "" {
				// The artifact was moved and its destination changed: the
				// remedy is the destination's content, not a commit of a
				// missing file (batch round 31, J13Reason).
				message += "; " + problem
				hint = "restore the moved file's content at its destination, or record the change of content under the spec that made it"
			}
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("existence", Severity(policy, "existence"), claim.Spec, existencePath, "", message, hint))
		}
	}
	if journalUnreadable != "" {
		graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("existence", Severity(policy, "existence"), "", "", "", "the relocation journal cannot be read, so no moved artifact resolves through it: "+journalUnreadable, "repair or restore the relocation journal, then check again"))
	}
	for _, spec := range specs {
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "spec:" + spec.Slug, Type: "spec", Attributes: map[string]string{"status": spec.Status}})
		if _, ok := claimBySpec[spec.Slug]; !ok {
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("legacy-narrative", Severity(policy, "legacy-narrative"), spec.Slug, "", "", "spec has no structured Artifacts section", "add a machine-parseable ### Artifacts section"))
		}
	}
	observedBySpec := map[string]map[string]bool{}
	for _, set := range graph.ChangeSets {
		if observedBySpec[set.Spec] == nil {
			observedBySpec[set.Spec] = map[string]bool{}
		}
		for _, path := range set.Paths {
			observedBySpec[set.Spec][ObservedKey(path)] = true
		}
	}
	for spec, declared := range claimBySpec {
		for _, claim := range declared {
			if claim.Action == "none" || observedBySpec[spec][ClaimKeyNoSpec(claim)] {
				continue
			}
			// A path the spec created and later deleted nets to nothing in
			// its change sets, yet its deleting commit is attributed to it and
			// is what supersedes another spec's change in between: the
			// declared removal stands on that commit (batch round 39,
			// relocation-journal seal).
			if claim.Action == "removed" && attributedDeletion(removals, spec, claim.Path) {
				continue
			}
			message := "declared artifact action is absent from the attributed Git change sets"
			path := claim.Path
			if claim.Action == "renamed" {
				path = claim.OldPath + " -> " + claim.NewPath
				// An earlier release wrote this rename into the spec; its
				// manifest, not the spec's change set, performed it.
				a, note, ok := ledger.Resolve(spec, claim.OldPath, claim.NewPath)
				if ok {
					recordArchival(a)
					continue
				}
				if note != "" {
					message += "; " + note
				}
			}
			details := "correct the action or record the exact attributed revisions"
			if len(observedBySpec[spec]) == 0 {
				details = fmt.Sprintf("no Git change sets are attributed to spec %s (ensure commits carry 'POSE-Spec: %s' trailer or generate report with pose report)", spec, spec)
			}
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("action-mismatch", Severity(policy, "action-mismatch"), spec, path, "", message, details))
		}
	}
	for _, set := range graph.ChangeSets {
		graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "change-set:" + set.ID, Type: "change-set", Attributes: map[string]string{"selector": set.Selector, "diff_digest": set.DiffDigest}})
		if set.Spec != "" {
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + set.Spec, To: "change-set:" + set.ID, Type: "observed-by"})
		}
		observed := map[string]ObservedPath{}
		for _, path := range set.Paths {
			key := ObservedKey(path)
			observed[key] = path
			for _, value := range ObservedPaths(path) {
				graph.Nodes = AppendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + value, Type: "artifact", Attributes: map[string]string{"path": value}})
				graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "change-set:" + set.ID, To: "artifact:" + value, Type: "changes"})
			}
		}
		declared := claimBySpec[set.Spec]
		preBaseline := map[string]bool{}
		for _, p := range set.PreBaselinePaths {
			preBaseline[p] = true
		}
		for _, path := range set.Paths {
			if !ClaimMatchesObserved(declared, path) && !ledger.ExplainsCreation(set.Spec, declared, path) && GovernedPath(FirstObservedPath(path), policy) {
				if preBaseline[FirstObservedPath(path)] {
					graph.PreBaseline++
					continue
				}
				graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("undeclared", Severity(policy, "undeclared"), set.Spec, FirstObservedPath(path), set.ID, "Git observed a governed path not declared by the spec", "declare the exact action or narrow the attributed change set"))
			}
		}
	}
	for _, path := range tracked {
		path = filepath.ToSlash(path)
		if GovernedPath(path, policy) && !claimedPaths[path] && !claimedPaths[NormalizeSpecPath(path)] {
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("orphan", Severity(policy, "orphan"), "", path, "", "governed tracked path has no spec provenance claim", "backfill an explicit claim or add an exact reviewed exclusion"))
		}
	}
	sort.Slice(graph.Nodes, func(i, j int) bool { return graph.Nodes[i].ID < graph.Nodes[j].ID })
	sort.Slice(graph.Edges, func(i, j int) bool { return EdgeLess(graph.Edges[i], graph.Edges[j]) })
	graph.Edges = DedupeSortedEdges(graph.Edges)
	sort.Slice(graph.Findings, func(i, j int) bool { return graph.Findings[i].ID < graph.Findings[j].ID })
	for path := range graph.Reverse {
		sort.Strings(graph.Reverse[path])
	}
	sort.Slice(graph.Archivals, func(i, j int) bool { return graph.Archivals[i].Archived < graph.Archivals[j].Archived })
	sort.Slice(graph.Removals, func(i, j int) bool {
		if graph.Removals[i].Path != graph.Removals[j].Path {
			return graph.Removals[i].Path < graph.Removals[j].Path
		}
		return graph.Removals[i].Spec < graph.Removals[j].Spec
	})
	// Archived is omitted when empty, so a repository with no releases keeps
	// the digest it had before archivals were an input.
	input := struct {
		Claims     []ArtifactClaim    `json:"claims"`
		ChangeSets []ChangeSet        `json:"change_sets"`
		Tracked    []string           `json:"tracked"`
		Policy     ArtifactPolicy     `json:"policy"`
		Archived   []ArchivedFragment `json:"archived,omitempty"`
		Removals   []ArtifactRemoval  `json:"removals,omitempty"`
	}{graph.Claims, graph.ChangeSets, append([]string{}, tracked...), policy, archived, removals}
	sort.Strings(input.Tracked)
	raw, _ := json.Marshal(input)
	sum := sha256.Sum256(raw)
	graph.InputDigest = "sha256:" + hex.EncodeToString(sum[:])
	provenanceRaw, _ := json.Marshal(struct {
		Claims     []ArtifactClaim `json:"claims"`
		ChangeSets []ChangeSet     `json:"change_sets"`
	}{graph.Claims, WithoutMaterialDigest(graph.ChangeSets)})
	provenanceSum := sha256.Sum256(provenanceRaw)
	graph.ProvenanceDigest = "sha256:" + hex.EncodeToString(provenanceSum[:])
	return graph
}

// laterRemoval finds the removal of claim's path by another spec that
// supersedes claim's spec, or says why the removals of the path do not.
func laterRemoval(removals []ArtifactRemoval, claim ArtifactClaim) (ArtifactRemoval, string, bool) {
	var notes []string
	for _, r := range removals {
		if r.Path != claim.Path {
			continue
		}
		refusal := r.Refusals[claim.Spec]
		switch {
		case r.Spec == claim.Spec:
			notes = append(notes, "spec "+r.Spec+" removes the path it declares current")
		case r.Supersedes[claim.Spec] != "":
			return r, "", true
		case refusal != "" && r.Commit == "":
			notes = append(notes, "spec "+r.Spec+" declares the path removed, but "+refusal)
		case r.Commit == "":
			notes = append(notes, "spec "+r.Spec+" declares the path removed, but its change set deletes nothing there")
		case refusal != "":
			notes = append(notes, "spec "+r.Spec+" removed the path at "+r.Commit+", but "+refusal)
		default:
			notes = append(notes, "spec "+r.Spec+" removed the path at "+r.Commit+", but this spec's change to it does not precede the removal")
		}
	}
	return ArtifactRemoval{}, strings.Join(notes, "; "), false
}

// layoutV1 maps the paths of a layout-2 instance to the layout-1 vocabulary.
type layoutV1 func(string) string

func (toV1 layoutV1) claims(claims []ArtifactClaim) []ArtifactClaim {
	out := make([]ArtifactClaim, len(claims))
	for i, c := range claims {
		c.Path, c.OldPath, c.NewPath = toV1.optional(c.Path), toV1.optional(c.OldPath), toV1.optional(c.NewPath)
		out[i] = c
	}
	return out
}

func (toV1 layoutV1) tracked(tracked []string) []string {
	out := make([]string, len(tracked))
	for i, p := range tracked {
		out[i] = toV1(p)
	}
	return out
}

func (toV1 layoutV1) changeSets(sets []ChangeSet) []ChangeSet {
	out := make([]ChangeSet, len(sets))
	for i, set := range sets {
		paths := make([]ObservedPath, len(set.Paths))
		for j, p := range set.Paths {
			p.Path, p.OldPath, p.NewPath = toV1.optional(p.Path), toV1.optional(p.OldPath), toV1.optional(p.NewPath)
			paths[j] = p
		}
		set.Paths = paths
		out[i] = set
	}
	return out
}

func (toV1 layoutV1) optional(p string) string {
	if p == "" {
		return ""
	}
	return toV1(p)
}

// attributedDeletion says whether a commit attributed to spec deleted path
// and, by that deletion, proved superseding another spec's declared change
// to it. A file the spec created and deleted with no other spec's claim in
// between proves nothing: its removal still needs an observed action
// (batch round 40, knowledge Scope10).
func attributedDeletion(removals []ArtifactRemoval, spec, path string) bool {
	for _, r := range removals {
		if r.Spec != spec || r.Path != path || r.Commit == "" {
			continue
		}
		for other, commit := range r.Supersedes {
			if other != spec && commit != "" {
				return true
			}
		}
	}
	return false
}
