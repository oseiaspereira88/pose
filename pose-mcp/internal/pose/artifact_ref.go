package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// ArtifactRef is identity, not evidence. Project is empty only for an unbound
// local reference. Milestone identities retain their owning roadmap.
type ArtifactRef struct {
	Project   string `json:"project_id,omitempty"`
	Kind      string `json:"kind"`
	Slug      string `json:"slug"`
	Milestone string `json:"milestone,omitempty"`
}

func (r ArtifactRef) String() string {
	local := r.Kind + ":" + r.Slug
	if r.Milestone != "" {
		local += "/" + r.Milestone
	}
	if r.Project != "" {
		return "xref:" + r.Project + "/" + local
	}
	return local
}

// ParseArtifactRef is the shared grammar for dependency and projection readers.
// Never clean a path-like input: rejecting traversal is part of the contract.
func ParseArtifactRef(raw string) (ArtifactRef, error) {
	r := ArtifactRef{Kind: "spec"}
	bad := func() (ArtifactRef, error) { return ArtifactRef{}, errors.New("invalid-artifact-reference") }
	if len(raw) == 0 || len(raw) > 1024 || strings.TrimSpace(raw) != raw {
		return bad()
	}
	if strings.HasPrefix(raw, "xref:") {
		var ok bool
		r.Project, raw, ok = strings.Cut(strings.TrimPrefix(raw, "xref:"), "/")
		if !ok || ValidateSlug(r.Project) != nil {
			return bad()
		}
	}
	if kind, rest, ok := strings.Cut(raw, ":"); ok {
		r.Kind, raw = kind, rest
	}
	switch r.Kind {
	case "spec", "roadmap":
		r.Slug = raw
	case "project":
		// The project itself, for obligations no spec owns (spec
		// pose-attention-projects-every-source).
		r.Slug = raw
	case "milestone":
		var ok bool
		r.Slug, r.Milestone, ok = strings.Cut(raw, "/")
		if !ok || ValidateSlug(r.Milestone) != nil {
			return bad()
		}
	default:
		return bad()
	}
	if ValidateSlug(r.Slug) != nil {
		return bad()
	}
	return r, nil
}

// ArtifactResolution intentionally contains no paths or artifact bodies. Digest
// describes observed source content; it does not certify a review or closeout.
type ArtifactResolution struct {
	SchemaVersion     int           `json:"schema_version"`
	Identity          ArtifactRef   `json:"identity"`
	CanonicalIdentity *ArtifactRef  `json:"canonical_identity,omitempty"`
	Redirected        bool          `json:"redirected,omitempty"`
	Resolved          bool          `json:"resolved"`
	State             string        `json:"resolution_state"`
	OperationID       string        `json:"operation_id,omitempty"`
	Status            string        `json:"status,omitempty"`
	Revision          string        `json:"source_revision,omitempty"`
	Digest            string        `json:"source_digest,omitempty"`
	Dependencies      []ArtifactRef `json:"dependencies,omitempty"`
	// Diagnostic says why an unavailable project is unavailable when the
	// state alone loses it, such as the update instruction of a layout this
	// engine does not know (batch round 28, Resolver11ReferenceDiagnostic).
	Diagnostic string `json:"diagnostic,omitempty"`

	// Traversal cost only: excluded from JSON and historical identity/digests.
	// Count every verified redirect, even if the chain returns to its origin.
	redirectCrossings int
}

type ArtifactResolver struct {
	Roots *Roots
	// Authorize runs BEFORE registry lookup, including for transitive refs.
	// nil is the trusted local CLI boundary: explicitly configured roots only.
	Authorize func(projectID string) bool
	// snapshots, when set, gives every store this resolver opens one spec
	// listing per project for the operation (spec
	// pose-attention-within-a-second).
	snapshots *sync.Map
	// FS is the filesystem of the operation the resolver serves; every store
	// it opens carries it (spec pose-update-dry-run-reports-the-whole-update D2).
	FS Files

	// Governance bounds project crossings in dependency graphs, and separately
	// bounds authority-transfer redirect chains (legacy redirect depth is 16).
	governanceDepthLimit int
}

func (r ArtifactResolver) fsys() Files { return FilesOrNative(r.FS) }

// WithSpecSnapshots returns a resolver whose stores read each project's specs
// once for the rest of the operation.
func (r ArtifactResolver) WithSpecSnapshots() ArtifactResolver {
	r.snapshots = &sync.Map{}
	return r
}

// withSpecSnapshot gives a store the operation's one spec listing of its project, when the
// resolver carries snapshots; without them the store is returned as it is.
func (r ArtifactResolver) withSpecSnapshot(project string, s Store) Store {
	if r.snapshots != nil {
		// A resolver copy can be rebound to another root or captured reader.
		// Never use a project name alone as the operation key.
		reader, ok := s.catalogueReaderKey()
		if !ok {
			return s.withSpecSnapshot()
		}
		key := struct {
			project, root string
			roots         *Roots
			reader        any
		}{project, filepath.Clean(s.Root), r.Roots, reader}
		snapshot, _ := r.snapshots.LoadOrStore(key, &specSnapshot{})
		s.specs = snapshot.(*specSnapshot)
	}
	return s
}

func (r ArtifactResolver) Resolve(localProject, raw string) ArtifactResolution {
	return r.resolve(localProject, raw, map[string]bool{}, 0)
}

func (r ArtifactResolver) resolve(localProject, raw string, redirectPath map[string]bool, redirectDepth int) ArtifactResolution {
	out := ArtifactResolution{SchemaVersion: 1}
	ref, err := ParseArtifactRef(raw)
	if err != nil || !filepath.IsLocal(ref.Slug) {
		out.State = "invalid-artifact-reference"
		return out
	}
	if ref.Project == "" {
		ref.Project = localProject
	}
	out.Identity = ref
	if r.Authorize != nil && !r.Authorize(ref.Project) {
		out.State = "unauthorized-project"
		return out
	}
	if r.Roots == nil {
		out.State = "unknown-project"
		return out
	}
	s, err := r.Roots.StoreFor(ref.Project)
	if err == nil {
		s = r.withSpecSnapshot(ref.Project, s)
	}
	if err != nil {
		out.State = "unknown-project"
		var conflict ProjectBindingConflictError
		var ambiguous ProjectAmbiguousError
		if errors.As(err, &conflict) || errors.As(err, &ambiguous) {
			out.State = "conflicting-project-binding"
		}
		return out
	}
	if info, err := r.fsys().Stat(filepath.Join(s.Root, ".pose")); err != nil || !info.IsDir() {
		out.State = "unavailable-project"
		return out
	}
	// A referenced root is admitted like a selected one before its
	// transfers and specs are read (P2-N5).
	if err := CheckReferencedInstanceLayoutVersion(s.Root); err != nil {
		out.State = "unavailable-project"
		out.Diagnostic = strings.TrimPrefix(err.Error(), "pose: ")
		return out
	}
	// A direct spec in a captured catalogue has one body and dependency
	// list. Admit the root and ask authorization on every traversal. Never
	// memoize a redirect (its target needs a fresh authorization and depth
	// check), a failure, or an aggregate with transitive decisions.
	type directSpecKey struct {
		snapshot *specSnapshot
		files    *governanceReadViewFiles
		slug     string
		layout   int
	}
	var key directSpecKey
	if files, ok := r.fsys().(*governanceReadViewFiles); ok && r.snapshots != nil && s.specs != nil && ref.Kind == "spec" && files.view.operation != nil {
		if source, ok := s.fsys().(*governanceReadViewFiles); ok && source.view == files.view && source.producer == files.producer && files.view.begin() == nil {
			defer files.view.end()
			key = directSpecKey{s.specs, files, ref.Slug, InstanceLayoutVersion(s.Root)}
			if cached, ok := r.snapshots.Load(key); ok {
				result := cached.(ArtifactResolution)
				result.Dependencies = slices.Clone(result.Dependencies)
				return result
			}
		}
	}
	var pending bool
	var operationID string
	if s.specs != nil {
		// One read of the project's transfer plans for the whole operation.
		s.specs.transfersOnce.Do(func() { s.specs.transfers = listTransfers(r.fsys(), s.Root) })
		operationID, pending = incompleteTransferIn(r.fsys(), s.Root, ref, s.specs.transfers)
	} else {
		operationID, pending = incompleteTransferFor(r.fsys(), s.Root, ref)
	}
	if pending {
		out.State = "transfer-in-progress"
		out.OperationID = operationID
		return out
	}
	policyPath := InstancePath(s.Root, "policy/review.json")
	if _, err := r.fsys().Lstat(policyPath); err == nil && !artifactPathWithin(r.fsys(), s.Root, policyPath) {
		out.State = "unsupported-artifact-contract"
		return out
	}
	if raw, err := r.fsys().ReadFile(policyPath); err == nil {
		var policy struct {
			SchemaVersion   int `json:"schema_version"`
			RefsVersion     int `json:"qualified_artifact_refs_version"`
			TransferVersion int `json:"spec_authority_transfer_version"`
		}
		if json.Unmarshal(raw, &policy) != nil {
			out.State = "unsupported-artifact-contract"
			return out
		}
		refsRequired := policy.SchemaVersion == QualifiedArtifactPolicySchemaVersion || policy.SchemaVersion == SpecAuthorityTransferPolicySchemaVersion
		transferValid := policy.SchemaVersion == SpecAuthorityTransferPolicySchemaVersion && policy.TransferVersion == 1 || policy.SchemaVersion != SpecAuthorityTransferPolicySchemaVersion && policy.TransferVersion == 0
		refsCompatible := policy.RefsVersion == 0 || policy.RefsVersion == 1 && refsRequired
		if policy.SchemaVersion == CloseoutReviewPolicySchemaVersion {
			// Schema 5 (closeout review pair) keeps references and transfer
			// optional: 0, or 1 as schemas 3 and 4 define them.
			refsCompatible = policy.RefsVersion == 0 || policy.RefsVersion == 1
			transferValid = policy.TransferVersion == 0 || policy.TransferVersion == 1 && policy.RefsVersion == 1
		}
		if !refsCompatible || refsRequired && policy.RefsVersion != 1 || policy.SchemaVersion > CloseoutReviewPolicySchemaVersion || !transferValid {
			out.State = "unsupported-artifact-contract"
			return out
		}
	} else if !os.IsNotExist(err) {
		out.State = "unavailable-project"
		return out
	}
	var body string
	var deps []string
	switch ref.Kind {
	case "spec":
		redirect, found, err := readSpecTransferRedirect(r.fsys(), s, ref)
		if err != nil {
			out.State = "invalid-spec-redirect"
			return out
		}
		if found {
			key := ref.String()
			maxDepth := 16
			if r.governanceDepthLimit > 0 {
				maxDepth = r.governanceDepthLimit
			}
			if redirectPath[key] {
				out.State = "redirect-cycle"
				return out
			}
			if redirectDepth >= maxDepth {
				r.markResolutionBudgetUnknown(ref.Project, "artifact redirect chain exceeded its depth budget")
				out.State = "resolution-limit"
				return out
			}
			redirectPath[key] = true
			target := r.resolve(redirect.Destination.Project, redirect.Destination.String(), redirectPath, redirectDepth+1)
			delete(redirectPath, key)
			if !target.Resolved {
				out.State = "redirect-target-" + target.State
				out.Diagnostic = target.Diagnostic
				return out
			}
			canonical := target.Identity
			if target.CanonicalIdentity != nil {
				canonical = *target.CanonicalIdentity
			}
			out.Resolved, out.State, out.Redirected = true, "redirected", true
			out.CanonicalIdentity = &canonical
			out.Status, out.Revision, out.Digest = target.Status, target.Revision, target.Digest
			out.Dependencies = append([]ArtifactRef{}, target.Dependencies...)
			out.redirectCrossings = 1 + target.redirectCrossings
			return out
		}
		sp, err := s.getSpec(ref.Slug, &body)
		if err != nil {
			out.State = "unknown-spec"
			var loss *specCatalogueLoss
			if errors.As(err, &loss) {
				out.State = "catalogue-incomplete"
			}
			if errors.Is(err, ErrGovernanceReadViewChanged) {
				out.State = "inputs-changed"
			}
			var duplicate SpecIdentityConflictError
			if errors.As(err, &duplicate) {
				out.State = "conflicting-artifact-identity"
			}
			return out
		}
		out.Status, deps = sp.Status, sp.DependsOn
	case "roadmap", "milestone":
		if err := validateProjectPathIn(r.fsys(), s.Root, filepath.Join(".pose", "roadmaps", ref.Slug+".md")); err != nil {
			out.State = "unavailable-artifact"
			return out
		}
		path := filepath.Join(s.roadmapsDir(), ref.Slug+".md")
		if _, err := r.fsys().Lstat(path); os.IsNotExist(err) {
			out.State = "unknown-roadmap"
			return out
		}
		if !artifactPathWithin(r.fsys(), s.Root, path) {
			out.State = "unavailable-artifact"
			return out
		}
		rm, err := s.GetRoadmap(ref.Slug)
		if err != nil {
			out.State = "unknown-roadmap"
			return out
		}
		out.Status, body = rm.Status, rm.Body
		if raw, err := r.fsys().ReadFile(path); err == nil {
			body = string(raw)
		} else {
			out.State = "unavailable-artifact"
			return out
		}
		for _, dep := range rm.DependsOn {
			if !strings.Contains(dep, ":") {
				dep = "roadmap:" + dep
			}
			deps = append(deps, dep)
		}
		for _, consumed := range rm.Consumes {
			if !strings.Contains(consumed, ":") {
				consumed = "roadmap:" + consumed
			}
			deps = append(deps, consumed)
		}
		if ref.Kind == "roadmap" {
			for _, ms := range rm.Milestones {
				deps = append(deps, "milestone:"+rm.Slug+"/"+ms.ID)
			}
		}
		if ref.Kind == "milestone" {
			found := false
			for _, ms := range rm.Milestones {
				if ms.ID != ref.Milestone {
					continue
				}
				if found {
					out.State = "conflicting-artifact-identity"
					return out
				}
				found = true
				deps = append([]string{}, ms.Specs...)
				for _, consumed := range ms.Consumes {
					if !strings.Contains(consumed, ":") {
						consumed = "roadmap:" + consumed
					}
					deps = append(deps, consumed)
				}
				for _, after := range ms.After {
					if !strings.Contains(after, ":") {
						after = "milestone:" + rm.Slug + "/" + after
					}
					deps = append(deps, after)
				}
				out.Status = "done"
				for _, rawSpec := range ms.Specs {
					if !strings.Contains(rawSpec, ":") {
						rawSpec = "spec:" + rawSpec
					}
					sp := r.resolve(ref.Project, rawSpec, redirectPath, redirectDepth)
					if !sp.Resolved || sp.Status != "done" {
						out.Status = "pending"
					}
				}
			}
			if !found {
				out.State = "unknown-milestone"
				return out
			}
		}
	}
	if len(deps) > 256 {
		r.markResolutionBudgetUnknown(ref.Project, "artifact dependency list exceeded its 256-edge budget")
		out.State = "resolution-limit"
		return out
	}
	for _, dep := range deps {
		parsed, err := ParseArtifactRef(dep)
		if err != nil {
			out.State = "invalid-artifact-reference"
			return out
		}
		if parsed.Project == "" {
			parsed.Project = ref.Project
		}
		out.Dependencies = append(out.Dependencies, parsed)
	}
	out.Resolved, out.State = true, "resolved"
	digest := sha256.Sum256([]byte(body))
	out.Digest = hex.EncodeToString(digest[:])
	// rev-parse can walk to an ancestor repository: require this root to be its
	// own Git top level before reporting a revision for a registered project.
	producer := governanceProducerFromFiles(r.fsys(), "artifact-resolver")
	top, gitErr := CaptureGovernanceRawHistoryGitIn(r.fsys(), s.Root, producer, 1024, "rev-parse", "--show-toplevel")
	if gitErr != nil {
		markArtifactResolverRevisionUnknown(r.fsys(), s.Root, ref.Project, localProject, "artifact source Git root could not be identified")
	} else if sameProjectRoot(r.fsys(), s.Root, strings.TrimSpace(string(top))) {
		revision, revisionErr := CaptureGovernanceRawHistoryGitIn(r.fsys(), s.Root, producer, 1024, "rev-parse", "--verify", "HEAD")
		if revisionErr == nil && strings.TrimSpace(string(revision)) != "" {
			out.Revision = strings.TrimSpace(string(revision))
		} else {
			markArtifactResolverRevisionUnknown(r.fsys(), s.Root, ref.Project, localProject, "artifact source Git revision could not be read")
		}
	} else {
		markArtifactResolverRevisionUnknown(r.fsys(), s.Root, ref.Project, localProject, "artifact source root is not its own Git worktree")
	}
	if key.snapshot != nil && out.Revision != "" {
		saved := out
		saved.Dependencies = slices.Clone(out.Dependencies)
		r.snapshots.Store(key, saved)
	}
	return out
}

func markArtifactResolverRevisionUnknown(files Files, root, project, localProject, reason string) {
	files = FilesOrNative(files)
	if project == localProject && !hasGitMetadataIn(files, root) {
		return
	}
	view, _ := governanceReadViewFromFiles(files)
	if view == nil {
		return
	}
	if view.operation != nil && view.operation.mayOmitPrimaryRevision(root) {
		return
	}
	producer := governanceProducerFromFiles(files, "artifact-resolver")
	markGovernanceReadUnknownForProject(files, root, project, producer, reason)
}

// ValidateGraph checks existence/authorization/cycles, not lifecycle acceptance.
// It is bounded even for adversarial cross-project graphs and produces path-free
// diagnostics. A done node does not conceal a broken or cyclic dependency.
func (r ArtifactResolver) ValidateGraph(project, raw string) string {
	// Local dependency edges retain the legacy 64-depth/256-node bounds.
	// B34's additional depth bound counts project crossings, not local edges.
	// Keep suffix heights so a shared DAG node reached by a longer path cannot
	// bypass either depth bound, without resolving its dependencies again.
	type height struct{ depth, federated int }
	visiting, visited := map[string]bool{}, map[string]height{}
	nodes := 0
	var visit func(string, string, int, int) string
	visit = func(project, raw string, depth, federatedDepth int) string {
		ref, err := ParseArtifactRef(raw)
		if err != nil {
			return "invalid-artifact-reference"
		}
		if ref.Project == "" {
			ref.Project = project
		}
		if ref.Project != project {
			federatedDepth++
		}
		key := ref.String()
		if visiting[key] {
			return "dependency-cycle"
		}
		suffix, seen := visited[key]
		if depth+suffix.depth > 64 ||
			r.governanceDepthLimit > 0 && federatedDepth+suffix.federated > r.governanceDepthLimit ||
			!seen && nodes >= 256 {
			r.markResolutionBudgetUnknown(ref.Project, "artifact dependency graph exceeded its depth or node budget")
			return "resolution-limit"
		}
		if seen {
			return ""
		}
		nodes++
		resolved := r.Resolve(project, raw)
		if !resolved.Resolved {
			return resolved.State
		}
		// The memo is relative to the requested identity, excluding only the
		// caller's entry crossing. Its own redirect cost belongs in every hit.
		suffix.federated = resolved.redirectCrossings
		federatedDepth += resolved.redirectCrossings
		if r.governanceDepthLimit > 0 && federatedDepth > r.governanceDepthLimit {
			r.markResolutionBudgetUnknown(ref.Project, "artifact dependency graph exceeded its federated depth budget")
			return "resolution-limit"
		}
		dependencyProject := ref.Project
		if resolved.CanonicalIdentity != nil {
			dependencyProject = resolved.CanonicalIdentity.Project
		}
		visiting[key] = true
		for _, dep := range resolved.Dependencies {
			if reason := visit(dependencyProject, dep.String(), depth+1, federatedDepth); reason != "" {
				return reason
			}
			child := visited[dep.String()]
			if child.depth+1 > suffix.depth {
				suffix.depth = child.depth + 1
			}
			crossing := 0
			if dep.Project != dependencyProject {
				crossing = 1
			}
			if cost := resolved.redirectCrossings + crossing + child.federated; cost > suffix.federated {
				suffix.federated = cost
			}
		}
		delete(visiting, key)
		visited[key] = suffix
		return ""
	}
	return visit(project, raw, 0, 0)
}

func (r ArtifactResolver) markResolutionBudgetUnknown(project, reason string) {
	if r.Roots == nil {
		return
	}
	store, err := r.Roots.StoreFor(project)
	if err != nil {
		return
	}
	markGovernanceReadUnknownForProject(store.fsys(), store.Root, project, "readiness", reason)
}

func sameProjectRoot(files Files, a, b string) bool {
	clean := func(p string) string {
		if real, err := files.EvalSymlinks(p); err == nil {
			p = real
		}
		abs, _ := filepath.Abs(p)
		return filepath.Clean(abs)
	}
	return clean(a) == clean(b)
}

func artifactPathWithin(files Files, root, path string) bool {
	within, err := artifactPathWithinObserved(files, root, path)
	return err == nil && within
}

// artifactPathWithinObserved distinguishes unavailable containment evidence from
// a resolved path outside the root. Callers must not label a lost read an escape.
func artifactPathWithinObserved(files Files, root, path string) (bool, error) {
	base, err := files.EvalSymlinks(root)
	if err != nil {
		return false, err
	}
	real, err := files.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(base, real)
	if err != nil {
		return false, err
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

// ProjectIDFor derives the project id POSE assigns when none is declared. A
// directory or project name is free text ("MyApp", "Acme Portal"); a project id
// is a slug, so the name is folded into one: lowercased, with every character a
// slug cannot hold replaced by '-'. A name that is already a valid slug is
// returned unchanged, so existing identities stay what they were.
func ProjectIDFor(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	slug := b.String()
	for strings.Contains(slug, "..") {
		slug = strings.ReplaceAll(slug, "..", ".")
	}
	slug = strings.TrimLeft(slug, "._-")
	if slug == "" {
		slug = "project"
	}
	return "proj." + slug
}

// DefaultProjectID is the id of a project root that no environment binding
// names: the one `.pose/project.json` declares, else the directory name. A
// malformed file falls back here, which only a reader may accept; a writer
// uses ResolveDefaultProjectID or Store.WriteProjectID.
func DefaultProjectIDIn(files Files, root string) string {
	if id, ok, err := ReadProjectFileIn(files, root); ok && err == nil {
		return id
	}
	return ProjectIDFor(filepath.Base(filepath.Clean(root)))
}

// DefaultProjectID reads and writes the filesystem directly; DefaultProjectIDIn takes the
// operation's files.
func DefaultProjectID(root string) string {
	return DefaultProjectIDIn(NativeFiles(), root)
}

// ResolveDefaultProjectID is DefaultProjectID for a caller about to act on
// the identity: a malformed .pose/project.json is an error, never a fallback
// to the directory name.
func ResolveDefaultProjectIDIn(files Files, root string) (string, error) {
	if id, ok, err := ReadProjectFileIn(files, root); err != nil {
		return "", err
	} else if ok {
		return id, nil
	}
	return ProjectIDFor(filepath.Base(filepath.Clean(root))), nil
}

// ResolveDefaultProjectID reads and writes the filesystem directly; ResolveDefaultProjectIDIn takes the
// operation's files.
func ResolveDefaultProjectID(root string) (string, error) {
	return ResolveDefaultProjectIDIn(NativeFiles(), root)
}

// WriteProjectID is the project a governance write is recorded under. Unlike
// the snapshot, which reports a failed resolution as a limitation and goes on
// reading, a write refuses: a conflicting binding or a malformed
// .pose/project.json would attribute it to another project.
func (s Store) WriteProjectID() (string, error) {
	_, project, err := EnvironmentArtifactResolverIn(s.fsys(), s.Root, "")
	if err != nil {
		return "", fmt.Errorf("pose: project identity: %w", err)
	}
	if project == "" {
		return ResolveDefaultProjectIDIn(s.fsys(), s.Root)
	}
	return project, nil
}

// ProjectIdentityDeclared reports whether this root's project id was declared
// (.pose/project.json, POSE_DEFAULT_PROJECT_ID, or an explicit
// POSE_PROJECT_ROOTS binding) rather than derived from the directory name,
// which changes with the checkout.
func ProjectIdentityDeclaredIn(files Files, root string) bool {
	if _, ok, err := ReadProjectFileIn(files, root); ok && err == nil {
		return true
	}
	if os.Getenv("POSE_DEFAULT_PROJECT_ID") != "" {
		return true
	}
	explicit, err := ParseRootsJSON(os.Getenv("POSE_PROJECT_ROOTS"))
	if err != nil {
		return false
	}
	for _, path := range explicit {
		if sameProjectRoot(files, root, path) {
			return true
		}
	}
	return false
}

// ProjectIdentityDeclared reads and writes the filesystem directly; ProjectIdentityDeclaredIn takes the
// operation's files.
func ProjectIdentityDeclared(root string) bool {
	return ProjectIdentityDeclaredIn(NativeFiles(), root)
}

// EnvironmentArtifactResolver reuses the CLI's existing project configuration.
// Merely placing a checkout inside another repository never registers it.
func EnvironmentArtifactResolverIn(files Files, root, projectsDir string) (ArtifactResolver, string, error) {
	explicit, err := ParseRootsJSON(os.Getenv("POSE_PROJECT_ROOTS"))
	if err != nil {
		return ArtifactResolver{}, "", err
	}
	id := os.Getenv("POSE_DEFAULT_PROJECT_ID")
	if id != "" && ValidateSlug(id) != nil {
		// A declared identity is never rewritten: it may already name this
		// project in another repository's references. Say how to replace it.
		return ArtifactResolver{}, "", fmt.Errorf("invalid-project-id: POSE_DEFAULT_PROJECT_ID %q is not a valid project id; declare %q instead (in .mcp.json, `pose doctor --fix` rewrites it)", id, ProjectIDFor(strings.TrimPrefix(id, "proj.")))
	}
	for candidate, path := range explicit {
		if !sameProjectRoot(files, root, path) {
			continue
		}
		if id != "" && id != candidate {
			return ArtifactResolver{}, "", fmt.Errorf("conflicting-project-binding: this root is bound to both %s and %s", id, candidate)
		}
		id = candidate
	}
	declared, hasFile, fileErr := ReadProjectFileIn(files, root)
	if fileErr != nil {
		return ArtifactResolver{}, "", fileErr
	}
	switch {
	case id == "" && hasFile:
		id = declared
	case id == "":
		id = DefaultProjectIDIn(files, root)
	case hasFile && id != declared:
		// Two declarations of one project's identity that disagree: refuse,
		// naming both, instead of letting the environment win silently.
		return ArtifactResolver{}, "", fmt.Errorf("conflicting-project-binding: the environment binds this root to %s and .pose/project.json declares %s", id, declared)
	}
	if ValidateSlug(id) != nil {
		return ArtifactResolver{}, "", fmt.Errorf("invalid-project-id: %q is not a valid project id", id)
	}
	if selected, ok := explicit[id]; ok && !sameProjectRoot(files, selected, root) {
		return ArtifactResolver{}, "", fmt.Errorf("conflicting-project-binding")
	}
	if projectsDir == "" {
		projectsDir = os.Getenv("HARNE8_PROJECTS_DIR")
	}
	roots := NewRootsIn(files, RootsConfig{DefaultRoot: root, DefaultProjectID: id, ProjectsDir: projectsDir, Explicit: explicit})
	return ArtifactResolver{Roots: roots, FS: files}, id, nil
}

// EnvironmentArtifactResolver reads and writes the filesystem directly; EnvironmentArtifactResolverIn takes the
// operation's files.
func EnvironmentArtifactResolver(root, projectsDir string) (ArtifactResolver, string, error) {
	return EnvironmentArtifactResolverIn(NativeFiles(), root, projectsDir)
}
