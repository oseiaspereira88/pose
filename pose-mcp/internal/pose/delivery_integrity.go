package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const DeliveryIntegritySchemaVersion = 1

type ArtifactPolicy struct {
	SchemaVersion int               `json:"schema_version"`
	Enabled       bool              `json:"enabled"`
	AdoptedAt     string            `json:"adopted_at,omitempty"`
	GovernedRoots []string          `json:"governed_roots"`
	Exclusions    []string          `json:"exclusions,omitempty"`
	NoneReasons   []string          `json:"none_reasons,omitempty"`
	Severities    map[string]string `json:"severities,omitempty"`
	// HistoryBaseline is the commit up to which history is not judged for
	// attribution, and HistoryBaselineApproval the answered action request
	// that let it move forward (ADR history-attribution-baseline).
	HistoryBaseline         string `json:"history_baseline,omitempty"`
	HistoryBaselineApproval string `json:"history_baseline_approval,omitempty"`
	// LayoutVersion is the instance's declared layout, set by the loader and
	// never written: the graph maps layout-2 paths back only for a layout-2
	// instance (batch round 23, Resolver6Identity).
	LayoutVersion int `json:"-"`
}

type ArtifactClaim struct {
	Spec    string `json:"spec"`
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type ObservedPath struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
}

type ChangeSet struct {
	ID           string         `json:"id"`
	Spec         string         `json:"spec,omitempty"`
	Selector     string         `json:"selector"`
	Base         string         `json:"base"`
	Head         string         `json:"head"`
	ResolvedBase string         `json:"resolved_base"`
	ResolvedHead string         `json:"resolved_head"`
	Commits      []string       `json:"commits,omitempty"`
	Paths        []ObservedPath `json:"paths"`
	DiffDigest   string         `json:"diff_digest"`
	// DiffRendering names how DiffDigest's patch was rendered; a published
	// digest is reused only under the same rendering.
	DiffRendering string `json:"diff_rendering,omitempty"`
	DiffOrigin    string `json:"diff_origin,omitempty"`
	// PreBaselinePaths are observed paths that only commits at or before the
	// history baseline changed: they are not judged for attribution.
	PreBaselinePaths []string `json:"pre_baseline_paths,omitempty"`
	// MaterialDigest digests the diffs of the commits that are not purely
	// administrative records (material_binding.go); empty when not computed.
	MaterialDigest string `json:"material_digest,omitempty"`
	// MaterialInputs are the names and rename destinations the digest was computed from.
	MaterialInputs *MaterialInputs `json:"material_inputs,omitempty"`
}

type DeliveryIntegrityFinding struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Spec        string `json:"spec,omitempty"`
	Path        string `json:"path,omitempty"`
	ChangeSet   string `json:"change_set,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation"`
}

type DeliveryIntegrityNode struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type DeliveryIntegrityEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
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

func LoadArtifactPolicyIn(files Files, root string) (ArtifactPolicy, error) {
	path := InstancePath(root, "policy/artifacts.json")
	raw, err := files.ReadFile(path)
	if os.IsNotExist(err) {
		return ArtifactPolicy{LayoutVersion: InstanceLayoutVersion(root)}, nil
	}
	if err != nil {
		return ArtifactPolicy{}, err
	}
	var policy ArtifactPolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return ArtifactPolicy{}, fmt.Errorf("pose: invalid artifact policy: %w", err)
	}
	if policy.SchemaVersion != DeliveryIntegritySchemaVersion {
		return ArtifactPolicy{}, fmt.Errorf("pose: unsupported artifact policy schema %d", policy.SchemaVersion)
	}
	for _, path := range append(append([]string{}, policy.GovernedRoots...), policy.Exclusions...) {
		if err := ValidateArtifactPathIn(files, root, path, true); err != nil {
			return ArtifactPolicy{}, fmt.Errorf("pose: invalid artifact policy path %q: %w", path, err)
		}
	}
	policy.LayoutVersion = InstanceLayoutVersion(root)
	return policy, nil
}

// LoadArtifactPolicy reads and writes the filesystem directly; LoadArtifactPolicyIn takes the
// operation's files.
func LoadArtifactPolicy(root string) (ArtifactPolicy, error) {
	return LoadArtifactPolicyIn(NativeFiles(), root)
}

func ValidateArtifactPathIn(files Files, root, value string, allowDirectory bool) error {
	if allowDirectory && (value == "." || value == "") {
		info, err := files.Stat(root)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("project root directory unavailable")
		}
		return nil
	}
	clean, err := validateArtifactPathSyntax(value)
	if err != nil {
		return err
	}
	if !filepath.IsLocal(clean) {
		return fmt.Errorf("path escapes project root")
	}
	if err := validateProjectPathIn(files, root, clean); err != nil {
		return err
	}
	joined := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("path escapes project root")
	}
	if info, err := files.Stat(joined); err == nil {
		if info.IsDir() && !allowDirectory {
			return fmt.Errorf("directories are not valid artifact claims")
		}
	}
	return nil
}

// validateProjectPathIn checks each existing ancestor, including links, before
// inspecting its children. Missing local claims remain valid. This is a
// preflight check, not protection against concurrent filesystem replacement.
func validateProjectPathIn(files Files, root, relative string) error {
	relative = ResolveInstanceRef(root, relative) // spec pose-instance-path-resolver
	if !filepath.IsLocal(relative) {
		return fmt.Errorf("path escapes project root")
	}
	base, err := files.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("cannot resolve project root: %w", err)
	}
	current := base
	for _, part := range strings.Split(filepath.Clean(relative), string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		_, err := files.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		resolved, err := files.EvalSymlinks(current)
		if err != nil {
			return fmt.Errorf("cannot resolve project path: %w", err)
		}
		rel, err := filepath.Rel(base, resolved)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("symlink escapes project root")
		}
		current = resolved
	}
	return nil
}

// ValidateArtifactPath reads and writes the filesystem directly; ValidateArtifactPathIn takes the
// operation's files.
func ValidateArtifactPath(root, value string, allowDirectory bool) error {
	return ValidateArtifactPathIn(NativeFiles(), root, value, allowDirectory)
}

// ValidateArtifactPathSyntax is the path syntax the relocation resolver
// accepts: an exact project-relative path, with no glob character.
func ValidateArtifactPathSyntax(value string) error {
	_, err := validateArtifactPathSyntax(value)
	return err
}

func validateArtifactPathSyntax(value string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(value)) || strings.ContainsAny(value, "*?[]{}") {
		return "", fmt.Errorf("path must be an exact project-relative path")
	}
	clean := filepath.Clean(filepath.FromSlash(value))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes project root")
	}
	return clean, nil
}

// isArtifactSectionBoundary ends the `### Artifacts` section at a heading of any
// level.
//
// It used to end only at another `### `, so a spec whose artifact list was
// followed by `## 4. Tasks` — the shape `pose new-spec` scaffolds — had its task
// checklist parsed as artifact claims. The failure was not local: one spec's
// layout took `roadmap-check` and `artifact-check` down for the whole repository
// with `malformed artifact claim "- [ ] <task text>"`, because a claim list that
// does not know where it ends reads the next list it finds.
func isArtifactSectionBoundary(line string) bool {
	rest := strings.TrimLeft(line, "#")
	if rest == line {
		return false
	}
	return rest == "" || strings.HasPrefix(rest, " ")
}

func ParseArtifactClaims(spec Spec, policy ArtifactPolicy) ([]ArtifactClaim, bool, error) {
	lines := strings.Split(strings.ReplaceAll(spec.Body, "\r\n", "\n"), "\n")
	inSection, found := false, false
	claims := []ArtifactClaim{}
	allowedReasons := map[string]bool{"analysis": true, "decision": true, "documentation": true, "governance": true, "spike": true}
	for _, reason := range policy.NoneReasons {
		allowedReasons[reason] = true
	}
	seen := map[string]string{}
	hasNone := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "### Artifacts" {
			inSection, found = true, true
			continue
		}
		if inSection && isArtifactSectionBoundary(line) {
			break
		}
		// A list item written another way (*, +, a tab, a number) is no
		// claim: the reader skips it, and lint warns about it, so a spec
		// that held one before still reads (batch round 31, Grammar).
		if !inSection || !strings.HasPrefix(line, "- ") {
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(line, "- ")), ":", 2)
		if len(parts) != 2 {
			return nil, found, fmt.Errorf("pose: spec %s has malformed artifact claim %q", spec.Slug, line)
		}
		action, value := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		claim := ArtifactClaim{Spec: spec.Slug, Action: action}
		switch action {
		case "created", "modified", "removed":
			if hasNone {
				return nil, found, fmt.Errorf("pose: spec %s mixes none with artifact actions", spec.Slug)
			}
			if _, err := validateArtifactPathSyntax(value); err != nil {
				return nil, found, fmt.Errorf("pose: spec %s artifact %q: %w", spec.Slug, value, err)
			}
			claim.Path = filepath.ToSlash(filepath.Clean(value))
		case "renamed":
			if hasNone {
				return nil, found, fmt.Errorf("pose: spec %s mixes none with artifact actions", spec.Slug)
			}
			pair := strings.Split(value, "->")
			if len(pair) != 2 {
				return nil, found, fmt.Errorf("pose: spec %s rename requires old/path -> new/path", spec.Slug)
			}
			claim.OldPath, claim.NewPath = filepath.ToSlash(filepath.Clean(strings.TrimSpace(pair[0]))), filepath.ToSlash(filepath.Clean(strings.TrimSpace(pair[1])))
			_, oldErr := validateArtifactPathSyntax(claim.OldPath)
			_, newErr := validateArtifactPathSyntax(claim.NewPath)
			if oldErr != nil || newErr != nil || claim.OldPath == claim.NewPath {
				return nil, found, fmt.Errorf("pose: spec %s has invalid rename paths", spec.Slug)
			}
		case "none":
			if len(claims) > 0 || hasNone || !allowedReasons[value] {
				return nil, found, fmt.Errorf("pose: spec %s has invalid none artifact reason %q", spec.Slug, value)
			}
			hasNone = true
			claim.Reason = value
		default:
			return nil, found, fmt.Errorf("pose: spec %s has unknown artifact action %q", spec.Slug, action)
		}
		key := claim.Path
		if action == "renamed" {
			key = claim.OldPath + "->" + claim.NewPath
		}
		if previous, duplicate := seen[key]; duplicate {
			return nil, found, fmt.Errorf("pose: spec %s has duplicate or contradictory artifact actions %s/%s for %s", spec.Slug, previous, action, key)
		}
		seen[key] = action
		claims = append(claims, claim)
	}
	return claims, found, nil
}

func BuildDeliveryIntegrity(specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy) DeliveryIntegrityGraph {
	return BuildDeliveryIntegrityWithReleases(specs, claims, changeSets, tracked, policy, nil)
}

// BuildDeliveryIntegrityWithReleases builds the graph with what the release
// manifests attest (LoadArchivedFragments) as a witness for claims on changelog
// fragments a release archived.
func BuildDeliveryIntegrityWithReleasesIn(files Files, specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment) DeliveryIntegrityGraph {
	return BuildDeliveryIntegrityWithHistoryIn(files, specs, claims, changeSets, tracked, policy, archived, nil)
}

// BuildDeliveryIntegrityWithHistoryIn builds the graph with the release
// archivals and the later removals (spec pose-delivery-later-removal) that
// can satisfy the existence of a declared artifact.
func BuildDeliveryIntegrityWithHistoryIn(files Files, specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment, removals []ArtifactRemoval) DeliveryIntegrityGraph {
	return BuildDeliveryIntegrityWithJournalIn(files, specs, claims, changeSets, tracked, policy, archived, removals, nil)
}

// relocationJournalUnreadable marks the single entry LoadRelocationsIn
// returns for a journal it cannot read: the graph reports the journal
// instead of taking it as empty (batch round 28, JournalGraphDiagnostics).
const relocationJournalUnreadable = -1

// LoadRelocationsIn reads the relocation journal at root through files. A
// journal that cannot be read resolves nothing, so a moved artifact is then
// reported missing, never assumed present; the read error comes back as one
// entry whose schema is relocationJournalUnreadable and whose From says why.
func LoadRelocationsIn(files Files, root string) []RelocationEntry {
	entries, err := Store{Root: root, FS: files}.ReadRelocations()
	if err == nil {
		entries, err = authoritativeRelocations(files, root, entries)
	}
	if err != nil {
		return []RelocationEntry{{SchemaVersion: relocationJournalUnreadable, From: err.Error()}}
	}
	return entries
}

// authoritativeRelocations keeps the journal records the graph may resolve
// through. Authority is the selected commit: a record counts only at its
// exact path in HEAD and with no change against it, staged or not, so an
// untracked, staged or nested namesake authorizes nothing (batch round 30,
// J12Authority). Among those records, a destination two of them give
// divergent digests or kinds, or a file move whose destination is present
// and is not a bounded regular file with the digest the move recorded, is
// not resolved through, yet the record still counts for a source moved to
// two places, so a committed fork is never hidden (batch round 28,
// GraphJournalAuthority and GraphMoveIntegrity; batch round 30,
// J12Conflict and J12Target).
func authoritativeRelocations(files Files, root string, entries []RelocationEntry) ([]RelocationEntry, error) {
	if len(entries) == 0 {
		return entries, nil
	}
	dir, err := filepath.Rel(root, InstancePath(root, "relocations"))
	if err != nil {
		return nil, err
	}
	dir = filepath.ToSlash(dir)
	prefix, err := RawHistoryGit(root, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, fmt.Errorf("pose: which relocation records are committed cannot be read: %w", err)
	}
	base := strings.TrimSpace(string(prefix)) + dir + "/"
	inHead, err := RawHistoryGit(root, "ls-tree", "-r", "-z", "--name-only", "--full-name", "HEAD", "--", dir).Output()
	if err != nil {
		return nil, fmt.Errorf("pose: which relocation records are committed cannot be read: %w", err)
	}
	changed, err := RawHistoryGit(root, "diff", "--name-only", "-z", "--no-renames", "HEAD", "--", dir).Output()
	if err != nil {
		return nil, fmt.Errorf("pose: which relocation records are committed cannot be read: %w", err)
	}
	clean := map[string]bool{}
	for _, p := range strings.Split(string(inHead), "\x00") {
		if p != "" {
			clean[p] = true
		}
	}
	for _, p := range strings.Split(string(changed), "\x00") {
		delete(clean, p)
	}
	kept := []RelocationEntry{}
	origin := &relocationOrigin{files: files, root: root}
	for _, e := range entries {
		if clean[base+relocationEntryName(e)] || clean[base+legacyRelocationEntryName(e)] {
			e.origin = origin
			kept = append(kept, e)
		}
	}
	// A committed record changed or removed in the worktree still counts
	// for a source moved to two places, read as HEAD holds it: deleting one
	// side of a committed fork locally never clears the other (batch round
	// 31, J13Fork). It resolves nothing itself.
	changedSet := map[string]bool{}
	for _, p := range strings.Split(string(changed), "\x00") {
		changedSet[p] = true
	}
	for _, p := range strings.Split(string(inHead), "\x00") {
		// Only a direct record of the journal is recovered: a nested file
		// is no relocation record and cannot poison the journal (batch
		// round 32, N1405).
		if p == "" || !changedSet[p] || !strings.HasSuffix(p, ".json") || !strings.HasPrefix(p, base) || strings.Contains(strings.TrimPrefix(p, base), "/") {
			continue
		}
		// Its size is read before its bytes: a large blob is refused
		// without being buffered.
		size, err := RawHistoryGit(root, "cat-file", "-s", "HEAD:"+p).Output()
		if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationEntryMaxBytes {
			return nil, fmt.Errorf("pose: the committed relocation record %s cannot be read", p)
		}
		raw, err := RawHistoryGit(root, "cat-file", "blob", "HEAD:"+p).Output()
		if err != nil || int64(len(raw)) > relocationEntryMaxBytes {
			return nil, fmt.Errorf("pose: the committed relocation record %s cannot be read", p)
		}
		var e RelocationEntry
		if json.Unmarshal(raw, &e) != nil || validateRelocationEntry(e) != nil {
			return nil, fmt.Errorf("pose: the committed relocation record %s does not read", p)
		}
		e.untrusted = true
		kept = append(kept, e)
	}
	byDestination := map[string][]RelocationEntry{}
	sources := map[string]bool{}
	for _, e := range kept {
		byDestination[e.To] = append(byDestination[e.To], e)
		sources[e.From] = true
	}
	// The end of a chain is held to the commit the records are: a file move
	// ends at a regular blob of HEAD with the digest it carried, a directory
	// move at a tree of HEAD. A destination only staged or only in the
	// worktree is not the move's end, and a chain of directory moves no
	// longer ends unverified (batch round 32, N1401).
	for i, e := range kept {
		if kept[i].untrusted || sources[e.To] {
			continue
		}
		// A destination a later directory move carried on is not the
		// chain's end: its inherited hops are resolved first, and the
		// final path is held to HEAD (batch round 33, N1502).
		// The chain ends at its first live stop: the destination itself
		// when HEAD holds what the move carried there, else each hop of a
		// later directory move in turn, by the nearest ancestor moved; a
		// directory moved before the file arrived never claims it (batch
		// round 34, relocation N163).
		end := e
		why := committedDestinationProblem(root, end)
		// The hops are walked one at a time, stopping at the first live
		// one: a later hop is never computed, and none is kept (batch round
		// 35, relocation Space17).
		path := e.To
		for step := 0; why != "" && step < min(len(kept), relocationMaxHops); step++ {
			next, ok := nextInheritedStop(kept, e, path)
			if !ok || len(next) > relocationStopMaxBytes {
				break
			}
			path, end.To = next, next
			why = committedDestinationProblem(root, end)
		}
		if why != "" {
			kept[i].untrusted, kept[i].untrustedWhy = true, why
		}
	}
	for i, e := range kept {
		for _, other := range byDestination[e.To] {
			if other.Digest != e.Digest || other.Kind != e.Kind {
				kept[i].untrusted = true
			}
		}
		if e.Kind == "" && !kept[i].untrusted {
			digest, err := digestConfined(files, root, e.To)
			switch {
			case err == nil && digest != e.Digest:
				kept[i].untrusted = true
				kept[i].untrustedWhy = "holds other content than the move carried"
			case err != nil && !errors.Is(err, fs.ErrNotExist):
				// A destination that cannot be read as a bounded regular
				// file (a link, a device, one past the bound) is not the
				// file the move carried.
				kept[i].untrusted = true
				kept[i].untrustedWhy = "cannot be read as a bounded regular file: " + err.Error()
			}
		}
	}
	return kept, nil
}

// inheritedStops are the paths e's destination reaches through the
// directory moves of entries that carried it on, in order: at each stop the
// directory move whose source is the nearest parent of the path moves it
// under its destination, a bounded number of times so a cycle of records
// ends.
func inheritedStops(entries []RelocationEntry, e RelocationEntry) []string {
	var stops []string
	path := e.To
	for step := 0; step < min(len(entries), relocationMaxHops); step++ {
		next, ok := nextInheritedStop(entries, e, path)
		if !ok || len(next) > relocationStopMaxBytes {
			break
		}
		path = next
		stops = append(stops, path)
	}
	return stops
}

// relocationStopMaxBytes bounds the path an inherited hop may reach: a
// directory moved into its own subdirectory grows the path at every hop.
const relocationStopMaxBytes = 4096

// nextInheritedStop is the hop after path: where the nearest ancestor of
// path that a trusted directory move other than e carried puts it.
func nextInheritedStop(entries []RelocationEntry, e RelocationEntry, path string) (string, bool) {
	next, best := "", -1
	for _, d := range entries {
		if d.Kind != "directory" || d.untrusted || d.From == e.From && d.To == e.To {
			continue
		}
		if rest, ok := strings.CutPrefix(path, d.From+"/"); ok && len(d.From) > best {
			next, best = d.To+"/"+rest, len(d.From)
		}
	}
	return next, best >= 0
}

// committedDestinationProblem says why the end of e's chain is not what HEAD
// holds, or "" when HEAD holds it: a regular blob with the move's digest for
// a file move, a tree for a directory move.
func committedDestinationProblem(root string, e RelocationEntry) string {
	fields, found, err := committedEntry(root, e.To)
	if err != nil {
		return "its destination cannot be read in HEAD"
	}
	if !found {
		return "its destination is not committed in HEAD"
	}
	if e.Kind == "directory" {
		if fields[1] != "tree" {
			return "its destination is not a committed directory"
		}
		return ""
	}
	if fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
		return "its destination is not a committed regular file"
	}
	size, err := RawHistoryGit(root, "cat-file", "-s", fields[2]).Output()
	if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationContentMaxBytes {
		return "its committed destination cannot be read"
	}
	raw, err := RawHistoryGit(root, "cat-file", "blob", fields[2]).Output()
	if err != nil {
		return "its committed destination cannot be read"
	}
	sum := sha256.Sum256(raw)
	if "sha256:"+hex.EncodeToString(sum[:]) != e.Digest {
		return "its committed destination holds other content than the move carried"
	}
	return ""
}

// committedEntry is HEAD's entry at path: its mode, type and object. The
// path is a literal pathspec, and the entry listed must be named path
// itself: ":README.md" is never README.md (batch round 44, relocation
// Literal23).
func committedEntry(root, path string) ([]string, bool, error) {
	listed, err := RawHistoryGit(root, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", path).Output()
	if err != nil {
		return nil, false, err
	}
	record := strings.TrimSuffix(string(listed), "\x00")
	meta, name, found := strings.Cut(record, "\t")
	fields := strings.Fields(meta)
	if !found || strings.Contains(record, "\x00") || len(fields) != 3 || name != path {
		return nil, false, nil
	}
	return fields, true, nil
}

// committedBlobDigest is the digest of path as HEAD holds it, when it is a
// regular blob within the content bound.
func committedBlobDigest(root, path string) (string, bool) {
	fields, found, err := committedEntry(root, path)
	if err != nil || !found || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
		return "", false
	}
	size, err := RawHistoryGit(root, "cat-file", "-s", fields[2]).Output()
	if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationContentMaxBytes {
		return "", false
	}
	raw, err := RawHistoryGit(root, "cat-file", "blob", fields[2]).Output()
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), true
}

// relocationIndex is the journal read once for a graph: each source's
// destination and the digest its move carried, the sources moved to two
// places, and the directory moves (batch round 28, GraphRepeatedScan).
type relocationIndex struct {
	bySource  map[string]string
	digest    map[string]string
	ambiguous map[string]bool
	dirs      []RelocationEntry
	// blocked are sources whose own file record is not resolved through:
	// a directory move containing them never stands in for it (batch
	// round 31, J13Fallback).
	blocked map[string]bool
	// verify checks a chain's final destination in the worktree against
	// the digest its first file move carried.
	verify func(path, digest string) bool
	// committed reads the stopping file of a chain in the commit the
	// records are pinned to: its digest when HEAD holds it as a regular
	// blob (batch round 33, N1501).
	committed func(path string) (string, bool)
	// destinationProblem says, for a source whose own move is not resolved
	// through because of its destination's content, where it went and why
	// (batch round 31, J13Reason).
	destinationProblem map[string]string
	// keyed are the ledger directories whose records the keyed migration
	// moved, each by its id into its bundle's directory, and keyedResolve
	// is that rule (spec pose-evidence-ledgers-keyed-by-scope R5).
	keyed        map[string]bool
	keyedResolve func(path string) (string, bool)
}

func newRelocationIndex(relocations []RelocationEntry, normalize func(string) string) relocationIndex {
	idx := relocationIndex{bySource: map[string]string{}, digest: map[string]string{}, ambiguous: map[string]bool{}, blocked: map[string]bool{}, destinationProblem: map[string]string{}, keyed: map[string]bool{}}
	every := map[string]string{}
	for _, e := range relocations {
		if e.SchemaVersion == relocationJournalUnreadable {
			continue
		}
		// A keyed entry moves no one path: each record of its ledger went
		// where the rule finds it by its id.
		if e.Kind == RelocationKeyedKind {
			idx.keyed[normalize(e.From)] = true
			if e.origin != nil && idx.keyedResolve == nil {
				store := Store{Root: e.origin.root, FS: e.origin.files}
				idx.keyedResolve = func(path string) (string, bool) {
					to, ok, err := store.resolveByKeyedRule(path)
					return to, err == nil && ok
				}
			}
			continue
		}
		from, to := normalize(e.From), normalize(e.To)
		if have, seen := every[from]; seen && have != to {
			idx.ambiguous[from] = true
		}
		every[from] = to
		if e.origin != nil && idx.verify == nil {
			origin := e.origin
			idx.verify = func(path, digest string) bool {
				got, err := digestConfined(origin.files, origin.root, ResolveInstanceRef(origin.root, path))
				return err == nil && got == digest
			}
			idx.committed = func(path string) (string, bool) {
				return committedBlobDigest(origin.root, ResolveInstanceRef(origin.root, path))
			}
		}
		if e.untrusted {
			if e.Kind != "directory" {
				idx.blocked[from] = true
				if e.untrustedWhy != "" {
					idx.destinationProblem[from] = "the relocation journal moved it to " + to + ", which " + e.untrustedWhy
				}
			}
			continue
		}
		if e.Kind == "directory" {
			idx.dirs = append(idx.dirs, RelocationEntry{From: strings.TrimSuffix(from, "/"), To: strings.TrimSuffix(to, "/")})
		} else {
			idx.digest[from] = e.Digest
		}
		idx.bySource[from] = to
	}
	return idx
}

// next is where the journal moved path: its own entry, or the entry of the
// nearest directory move that contains it.
func (idx relocationIndex) next(path string) (string, bool) {
	if idx.ambiguous[path] || idx.blocked[path] {
		return "", false
	}
	if to, ok := idx.bySource[path]; ok {
		return to, true
	}
	if idx.keyedResolve != nil {
		dir := pathpkg.Dir(path)
		if idx.keyed[dir] || idx.keyed[pathpkg.Dir(dir)] {
			return idx.keyedResolve(path)
		}
	}
	best := RelocationEntry{}
	for _, d := range idx.dirs {
		if strings.HasPrefix(path, d.From+"/") && len(d.From) > len(best.From) {
			best = d
		}
	}
	if best.From == "" || idx.ambiguous[best.From] {
		return "", false
	}
	return best.To + strings.TrimPrefix(path, best.From), true
}

// relocatedDestination follows path's chain in the journal to a tracked
// destination. A source the journal moves to two places, a chain longer
// than the journal, or a file hop that carried other bytes than the first
// file move of the chain resolves nothing (batch round 30, J12Chain).
func (idx relocationIndex) relocatedDestination(path string, tracked func(string) bool) (string, bool) {
	limit := len(idx.bySource) + len(idx.dirs)
	carried := ""
	for hops := 0; hops <= limit; hops++ {
		if d, ok := idx.digest[path]; ok {
			if carried == "" {
				carried = d
			} else if d != carried {
				return "", false
			}
		}
		to, ok := idx.next(path)
		if !ok {
			return "", false
		}
		if tracked(to) {
			// The tracked destination must be in the worktree, a regular
			// file with the bytes the chain's first file move carried: an
			// index name over a deleted file, or a directory hop to other
			// bytes, is no destination (batch round 31, J13Inherited and
			// J13Snapshot).
			if carried != "" && idx.verify != nil && !idx.verify(to, carried) {
				return "", false
			}
			// The stopping file itself is read in the pinned commit, with or
			// without a digest carried: a file only staged at the end of a
			// directory move, or an intermediate staged name, is no
			// destination (batch round 33, N1501).
			if idx.committed != nil {
				got, ok := idx.committed(to)
				if !ok || (carried != "" && got != carried) {
					return "", false
				}
			}
			return to, true
		}
		path = to
	}
	return "", false
}

// BuildDeliveryIntegrityWithJournalIn is BuildDeliveryIntegrityWithHistoryIn
// with the relocation journal: a declared artifact the engine moved (a
// knowledge archive, a layout move) exists where the journal says it went
// (spec pose-instance-relocation-journal R4).
func BuildDeliveryIntegrityWithJournalIn(files Files, specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment, removals []ArtifactRemoval, relocations []RelocationEntry) DeliveryIntegrityGraph {
	// The graph speaks the layout-1 vocabulary claims are written in: tracked
	// and observed paths of a layout-2 instance are mapped back, so a claim
	// matches in both layouts and the published graph does not depend on
	// the layout (spec pose-instance-path-resolver).
	// A layout-1 instance keeps every path as recorded: a file whose name has
	// the shape of a layout-2 path is its own file there, and the published
	// graph stays byte for byte what it was (R4; batch round 23,
	// Resolver6Identity).
	if policy.LayoutVersion >= LayoutVersion2 {
		tracked, changeSets = layoutV1Tracked(tracked), layoutV1ChangeSets(changeSets)
		// Claims are read in the same vocabulary, so a claim spelled with a
		// layout-2 path matches the file it names (batch review F14).
		claims = layoutV1Claims(claims)
	}
	// The journal's endpoints are read in the same vocabulary as the claims
	// and the tracked paths (batch round 28, GraphLayoutAndRename).
	journalPath := func(p string) string { return filepath.ToSlash(filepath.Clean(p)) }
	if policy.LayoutVersion >= LayoutVersion2 {
		journalPath = func(p string) string { return LayoutV1Path(filepath.ToSlash(filepath.Clean(p))) }
	}
	relocated := newRelocationIndex(relocations, journalPath)
	journalUnreadable := ""
	for _, e := range relocations {
		if e.SchemaVersion == relocationJournalUnreadable {
			journalUnreadable = e.From
		}
	}
	graph := DeliveryIntegrityGraph{SchemaVersion: DeliveryIntegritySchemaVersion, Claims: append([]ArtifactClaim{}, claims...), ChangeSets: append([]ChangeSet{}, changeSets...), Reverse: map[string][]string{}, Nodes: []DeliveryIntegrityNode{}, Edges: []DeliveryIntegrityEdge{}, Findings: []DeliveryIntegrityFinding{}}
	sort.Slice(graph.Claims, func(i, j int) bool { return claimKey(graph.Claims[i]) < claimKey(graph.Claims[j]) })
	sort.Slice(graph.ChangeSets, func(i, j int) bool { return graph.ChangeSets[i].ID < graph.ChangeSets[j].ID })
	claimBySpec := map[string][]ArtifactClaim{}
	claimedPaths := map[string]bool{}
	trackedSet := map[string]bool{}
	normalizedTrackedSet := map[string]bool{}
	for _, path := range tracked {
		p := filepath.ToSlash(path)
		trackedSet[p] = true
		normalizedTrackedSet[normalizeSpecPath(p)] = true
	}
	isTracked := func(path string) bool {
		return len(tracked) == 0 || trackedSet[path] || normalizedTrackedSet[normalizeSpecPath(path)]
	}
	ledger := newArchivalLedger(archived, isTracked)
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
		graph.Reverse[a.Archived] = appendUnique(graph.Reverse[a.Archived], a.Spec)
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "release:" + a.Version, Type: "release", Attributes: map[string]string{"version": a.Version}})
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + a.Archived, Type: "artifact", Attributes: map[string]string{"path": a.Archived}})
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
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "spec:" + r.Spec, Type: "spec"})
		graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "artifact:" + claim.Path, To: "spec:" + r.Spec, Type: "removed-by"})
	}
	// recordRelocation resolves a missing path through the journal and
	// records the move with a destination node a client can traverse and
	// look up (batch round 28, GraphDanglingEdge).
	recordRelocation := func(path string) bool {
		to, ok := relocated.relocatedDestination(path, func(p string) bool { return trackedSet[p] || normalizedTrackedSet[normalizeSpecPath(p)] })
		if !ok {
			return false
		}
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + to, Type: "artifact", Attributes: map[string]string{"path": to}})
		for _, owner := range graph.Reverse[path] {
			graph.Reverse[to] = appendUnique(graph.Reverse[to], owner)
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
			claimedPaths[normalizeSpecPath(path)] = true
			graph.Reverse[path] = appendUnique(graph.Reverse[path], claim.Spec)
			graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + path, Type: "artifact", Attributes: map[string]string{"path": path}})
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + claim.Spec, To: "artifact:" + path, Type: "declares"})
		}
		existencePath := claim.Path
		if claim.Action == "renamed" {
			existencePath = claim.NewPath
		}
		if len(tracked) > 0 && (claim.Action == "created" || claim.Action == "modified" || claim.Action == "renamed") && !trackedSet[existencePath] && !normalizedTrackedSet[normalizeSpecPath(existencePath)] {
			message := "declared current artifact is not tracked at the selected head"
			// A renamed artifact the engine moved afterwards is where the
			// journal says its new path went (GraphLayoutAndRename).
			// A renamed claim whose new path is a pending fragment goes
			// through the release ledger like any other claim of one: a
			// move does not stand in for the manifest's owner and digest
			// checks (batch round 30, J12Ledger).
			if claim.Action == "renamed" {
				a, note, ok := ledger.resolve(claim.Spec, existencePath, "")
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
				a, note, ok := ledger.resolve(claim.Spec, claim.Path, "")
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
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("existence", severity(policy, "existence"), claim.Spec, existencePath, "", message, hint))
		}
	}
	if journalUnreadable != "" {
		graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("existence", severity(policy, "existence"), "", "", "", "the relocation journal cannot be read, so no moved artifact resolves through it: "+journalUnreadable, "repair or restore the relocation journal, then check again"))
	}
	for _, spec := range specs {
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "spec:" + spec.Slug, Type: "spec", Attributes: map[string]string{"status": spec.Status}})
		if _, ok := claimBySpec[spec.Slug]; !ok {
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("legacy-narrative", severity(policy, "legacy-narrative"), spec.Slug, "", "", "spec has no structured Artifacts section", "add a machine-parseable ### Artifacts section"))
		}
	}
	observedBySpec := map[string]map[string]bool{}
	for _, set := range graph.ChangeSets {
		if observedBySpec[set.Spec] == nil {
			observedBySpec[set.Spec] = map[string]bool{}
		}
		for _, path := range set.Paths {
			observedBySpec[set.Spec][observedKey(path)] = true
		}
	}
	for spec, declared := range claimBySpec {
		for _, claim := range declared {
			if claim.Action == "none" || observedBySpec[spec][claimKeyNoSpec(claim)] {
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
				a, note, ok := ledger.resolve(spec, claim.OldPath, claim.NewPath)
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
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("action-mismatch", severity(policy, "action-mismatch"), spec, path, "", message, details))
		}
	}
	for _, set := range graph.ChangeSets {
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "change-set:" + set.ID, Type: "change-set", Attributes: map[string]string{"selector": set.Selector, "diff_digest": set.DiffDigest}})
		if set.Spec != "" {
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + set.Spec, To: "change-set:" + set.ID, Type: "observed-by"})
		}
		observed := map[string]ObservedPath{}
		for _, path := range set.Paths {
			key := observedKey(path)
			observed[key] = path
			for _, value := range observedPaths(path) {
				graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "artifact:" + value, Type: "artifact", Attributes: map[string]string{"path": value}})
				graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "change-set:" + set.ID, To: "artifact:" + value, Type: "changes"})
			}
		}
		declared := claimBySpec[set.Spec]
		preBaseline := map[string]bool{}
		for _, p := range set.PreBaselinePaths {
			preBaseline[p] = true
		}
		for _, path := range set.Paths {
			if !claimMatchesObserved(declared, path) && !ledger.explainsCreation(set.Spec, declared, path) && governedPath(firstObservedPath(path), policy) {
				if preBaseline[firstObservedPath(path)] {
					graph.PreBaseline++
					continue
				}
				graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("undeclared", severity(policy, "undeclared"), set.Spec, firstObservedPath(path), set.ID, "Git observed a governed path not declared by the spec", "declare the exact action or narrow the attributed change set"))
			}
		}
	}
	for _, path := range tracked {
		path = filepath.ToSlash(path)
		if governedPath(path, policy) && !claimedPaths[path] && !claimedPaths[normalizeSpecPath(path)] {
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("orphan", severity(policy, "orphan"), "", path, "", "governed tracked path has no spec provenance claim", "backfill an explicit claim or add an exact reviewed exclusion"))
		}
	}
	sort.Slice(graph.Nodes, func(i, j int) bool { return graph.Nodes[i].ID < graph.Nodes[j].ID })
	sort.Slice(graph.Edges, func(i, j int) bool { return edgeLess(graph.Edges[i], graph.Edges[j]) })
	graph.Edges = dedupeSortedEdges(graph.Edges)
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
	}{graph.Claims, withoutMaterialDigest(graph.ChangeSets)})
	provenanceSum := sha256.Sum256(provenanceRaw)
	graph.ProvenanceDigest = "sha256:" + hex.EncodeToString(provenanceSum[:])
	return graph
}

// BuildDeliveryIntegrityWithReleases reads and writes the filesystem directly; BuildDeliveryIntegrityWithReleasesIn takes the
// operation's files.
func BuildDeliveryIntegrityWithReleases(specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment) DeliveryIntegrityGraph {
	return BuildDeliveryIntegrityWithReleasesIn(NativeFiles(), specs, claims, changeSets, tracked, policy, archived)
}

// viewDeliveryIntegrity hands fn the index's retained graph without copying
// it, for callers that only read it: fn must neither modify nor keep the graph
// or anything it reaches (spec pose-review-guard-reads-the-integrity-graph-in-place).
func (s Store) viewDeliveryIntegrity(fn func(DeliveryIntegrityGraph)) error {
	raw, _, err := s.ReadIndex("delivery-integrity.json")
	if errors.Is(err, ErrIndexGenerationUnavailable) {
		return err
	}
	if err != nil {
		return fmt.Errorf("pose: delivery-integrity index not found; run `pose index`")
	}
	if err := viewDeliveryIntegrityGraphErr(s.Root, raw, fn); err != nil {
		return deliveryIndexError(err)
	}
	return nil
}

func (s Store) GetDeliveryIntegrity(path string) (DeliveryIntegrityGraph, error) {
	raw, _, err := s.ReadIndex("delivery-integrity.json")
	if errors.Is(err, ErrIndexGenerationUnavailable) {
		return DeliveryIntegrityGraph{}, err
	}
	if err != nil {
		return DeliveryIntegrityGraph{}, fmt.Errorf("pose: delivery-integrity index not found; run `pose index`")
	}
	graph, perr := parseDeliveryIntegrityGraphErr(s.Root, raw)
	if perr != nil {
		return DeliveryIntegrityGraph{}, deliveryIndexError(perr)
	}
	if path != "" {
		if err := ValidateArtifactPathIn(s.fsys(), s.Root, path, false); err != nil {
			return DeliveryIntegrityGraph{}, err
		}
		wanted := filepath.ToSlash(filepath.Clean(path))
		graph.Reverse = map[string][]string{wanted: graph.Reverse[wanted]}
		// Allocates rather than filtering through the backing array: the graph
		// may come from the parse cache, and writing through it would narrow
		// every later caller's findings to this one path.
		filtered := []DeliveryIntegrityFinding{}
		for _, finding := range graph.Findings {
			if finding.Path == wanted {
				filtered = append(filtered, finding)
			}
		}
		graph.Findings = filtered
	}
	return graph, nil
}

var datePrefixRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

func normalizeSpecPath(p string) string {
	p = filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(p, ".pose/specs/") {
		return p
	}
	rel := strings.TrimPrefix(p, ".pose/specs/")
	if strings.HasSuffix(rel, "/spec.md") {
		slug := strings.TrimSuffix(rel, "/spec.md")
		slug = datePrefixRE.ReplaceAllString(slug, "")
		return ".pose/specs/" + slug
	}
	if strings.HasSuffix(rel, ".md") && !strings.Contains(rel, "/") {
		slug := strings.TrimSuffix(rel, ".md")
		slug = datePrefixRE.ReplaceAllString(slug, "")
		return ".pose/specs/" + slug
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = datePrefixRE.ReplaceAllString(part, "")
	}
	return ".pose/specs/" + strings.Join(parts, "/")
}

func claimKey(c ArtifactClaim) string { return c.Spec + "\x00" + claimKeyNoSpec(c) }
func claimKeyNoSpec(c ArtifactClaim) string {
	if c.Action == "renamed" {
		return c.Action + "\x00" + normalizeSpecPath(c.OldPath) + "\x00" + normalizeSpecPath(c.NewPath)
	}
	return c.Action + "\x00" + normalizeSpecPath(c.Path)
}
func observedKey(p ObservedPath) string {
	if p.Action == "renamed" {
		return p.Action + "\x00" + normalizeSpecPath(p.OldPath) + "\x00" + normalizeSpecPath(p.NewPath)
	}
	return p.Action + "\x00" + normalizeSpecPath(p.Path)
}
func observedPaths(p ObservedPath) []string {
	if p.Action == "renamed" {
		return []string{p.OldPath, p.NewPath}
	}
	return []string{p.Path}
}
func firstObservedPath(p ObservedPath) string {
	if p.Action == "renamed" {
		return p.NewPath
	}
	return p.Path
}
func claimMatchesObserved(claims []ArtifactClaim, observed ObservedPath) bool {
	for _, claim := range claims {
		if claimKeyNoSpec(claim) == observedKey(observed) {
			return true
		}
		if claim.Action == "created" && observed.Action == "modified" && normalizeSpecPath(claim.Path) == normalizeSpecPath(observed.Path) {
			return true
		}
	}
	return false
}
func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
func appendNode(nodes []DeliveryIntegrityNode, node DeliveryIntegrityNode) []DeliveryIntegrityNode {
	for _, existing := range nodes {
		if existing.ID == node.ID {
			return nodes
		}
	}
	return append(nodes, node)
}
func severity(policy ArtifactPolicy, code string) string {
	if value := policy.Severities[code]; value != "" {
		return value
	}
	return "warning"
}
func NewDeliveryIntegrityFinding(code, severity, spec, path, set, message, remediation string) DeliveryIntegrityFinding {
	sum := sha256.Sum256([]byte(code + "\x00" + spec + "\x00" + path + "\x00" + set))
	return DeliveryIntegrityFinding{ID: "dif-" + hex.EncodeToString(sum[:6]), Code: code, Severity: severity, Spec: spec, Path: path, ChangeSet: set, Message: message, Remediation: remediation}
}
func governedPath(path string, policy ArtifactPolicy) bool {
	path = filepath.ToSlash(filepath.Clean(path))
	for _, exclusion := range policy.Exclusions {
		exclusion = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(exclusion)), "/")
		if path == exclusion || strings.HasPrefix(path, exclusion+"/") {
			return false
		}
	}
	if len(policy.GovernedRoots) == 0 {
		return false
	}
	for _, root := range policy.GovernedRoots {
		root = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(root)), "/")
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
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

func layoutV1Claims(claims []ArtifactClaim) []ArtifactClaim {
	out := make([]ArtifactClaim, len(claims))
	for i, c := range claims {
		c.Path, c.OldPath, c.NewPath = layoutV1Optional(c.Path), layoutV1Optional(c.OldPath), layoutV1Optional(c.NewPath)
		out[i] = c
	}
	return out
}

func layoutV1Tracked(tracked []string) []string {
	out := make([]string, len(tracked))
	for i, p := range tracked {
		out[i] = LayoutV1Path(p)
	}
	return out
}

func layoutV1ChangeSets(sets []ChangeSet) []ChangeSet {
	out := make([]ChangeSet, len(sets))
	for i, set := range sets {
		paths := make([]ObservedPath, len(set.Paths))
		for j, p := range set.Paths {
			p.Path, p.OldPath, p.NewPath = layoutV1Optional(p.Path), layoutV1Optional(p.OldPath), layoutV1Optional(p.NewPath)
			paths[j] = p
		}
		set.Paths = paths
		out[i] = set
	}
	return out
}

func layoutV1Optional(p string) string {
	if p == "" {
		return ""
	}
	return LayoutV1Path(p)
}

// isOtherMarkdownListItem is a Markdown bullet list item written with * or
// +, which the claim and target sections do not take.
func isOtherMarkdownListItem(line string) bool {
	return otherMarkdownListItemRE.MatchString(line)
}

// otherMarkdownListItemRE is a Markdown list item that is not a "- " one: a
// * or + bullet, any bullet followed by a tab, or an ordered item (batch
// round 31, Lists).
var otherMarkdownListItemRE = regexp.MustCompile(`^([*+][ \t]|-\t|[0-9]{1,9}[.)][ \t])`)

// UnreadListItems are the list lines under ### Artifacts and ### Delivery
// targets of body that the readers skip: written with another marker than
// "- ", they declare nothing (spec pose-engine-diagnoses-operating-pitfalls
// R8; batch round 31, Grammar and Lists). Each is "<section>\x00<line>".
func UnreadListItems(body string) []string {
	var out []string
	section, inFence := "", false
	for _, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		switch {
		case line == "### Artifacts" || line == "### Delivery targets":
			section = line
			continue
		case section == "### Artifacts" && isArtifactSectionBoundary(line), section == "### Delivery targets" && strings.HasPrefix(line, "##"):
			section = ""
		}
		if section != "" && isOtherMarkdownListItem(line) {
			out = append(out, section+"\x00"+line)
		}
	}
	return out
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
