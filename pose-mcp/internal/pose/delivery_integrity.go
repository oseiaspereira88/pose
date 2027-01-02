package pose

import (
	delivery "github.com/harne8/pose-mcp/internal/delivery"

	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type ArtifactPolicy = delivery.ArtifactPolicy
type ArtifactClaim = delivery.ArtifactClaim
type ObservedPath = delivery.ObservedPath

type DeliveryIntegrityFinding = delivery.DeliveryIntegrityFinding
type DeliveryIntegrityNode = delivery.DeliveryIntegrityNode
type DeliveryIntegrityEdge = delivery.DeliveryIntegrityEdge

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
	entries, err := Evidence(Store{Root: root, FS: files}).ReadRelocations()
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
	prefix, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, fmt.Errorf("pose: which relocation records are committed cannot be read: %w", err)
	}
	base := strings.TrimSpace(string(prefix)) + dir + "/"
	inHead, err := engineEffects().Output(RawHistoryGit(root, "ls-tree", "-r", "-z", "--name-only", "--full-name", "HEAD", "--", dir))
	if err != nil {
		return nil, fmt.Errorf("pose: which relocation records are committed cannot be read: %w", err)
	}
	changed, err := engineEffects().Output(RawHistoryGit(root, "diff", "--name-only", "-z", "--no-renames", "HEAD", "--", dir))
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
		size, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "-s", "HEAD:"+p))
		if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationEntryMaxBytes {
			return nil, fmt.Errorf("pose: the committed relocation record %s cannot be read", p)
		}
		raw, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "blob", "HEAD:"+p))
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
	size, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "-s", fields[2]))
	if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationContentMaxBytes {
		return "its committed destination cannot be read"
	}
	raw, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "blob", fields[2]))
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
	listed, err := engineEffects().Output(RawHistoryGit(root, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", path))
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
	size, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "-s", fields[2]))
	if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > relocationContentMaxBytes {
		return "", false
	}
	raw, err := engineEffects().Output(RawHistoryGit(root, "cat-file", "blob", fields[2]))
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), true
}

// newRelocationIndex gives the graph the journal's records, in the vocabulary
// of its claims, and the readers that check where a move ended.
func newRelocationIndex(relocations []RelocationEntry, normalize func(string) string) delivery.Relocations {
	var read delivery.RelocationReader
	moves := make([]delivery.Relocation, 0, len(relocations))
	for _, e := range relocations {
		if e.SchemaVersion == relocationJournalUnreadable {
			continue
		}
		keyed := e.Kind == RelocationKeyedKind
		moves = append(moves, delivery.Relocation{
			From: normalize(e.From), To: normalize(e.To), Digest: e.Digest,
			Directory: e.Kind == "directory", Keyed: keyed, Untrusted: e.untrusted, Why: e.untrustedWhy,
		})
		if e.origin == nil {
			continue
		}
		origin := e.origin
		if keyed {
			if read.Keyed == nil {
				store := ProjectRead{Root: origin.root, FS: origin.files}
				read.Keyed = func(path string) (string, bool) {
					to, ok, err := Evidence(store).resolveByKeyedRule(path)
					return to, err == nil && ok
				}
			}
		} else if read.Verify == nil {
			read.Verify = func(path, digest string) bool {
				got, err := digestConfined(origin.files, origin.root, ResolveInstanceRef(origin.root, path))
				return err == nil && got == digest
			}
			read.Committed = func(path string) (string, bool) {
				return committedBlobDigest(origin.root, ResolveInstanceRef(origin.root, path))
			}
		}
	}
	return delivery.NewRelocations(moves, read)
}

// BuildDeliveryIntegrityWithJournalIn is BuildDeliveryIntegrityWithHistoryIn
// with the relocation journal: a declared artifact the engine moved (a
// knowledge archive, a layout move) exists where the journal says it went
// (spec pose-instance-relocation-journal R4).
func BuildDeliveryIntegrityWithJournalIn(_ Files, specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment, removals []ArtifactRemoval, relocations []RelocationEntry) DeliveryIntegrityGraph {
	nodes := make([]delivery.SpecNode, 0, len(specs))
	for _, spec := range specs {
		nodes = append(nodes, delivery.SpecNode{Slug: spec.Slug, Status: spec.Status})
	}
	return delivery.BuildIntegrity(DeliveryGraphInput(nodes, claims, changeSets, tracked, policy, archived, removals, relocations))
}

// DeliveryGraphInput is what the delivery graph is built from, with the
// layout's vocabulary and the relocation journal read for it.
func DeliveryGraphInput(specs []delivery.SpecNode, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment, removals []ArtifactRemoval, relocations []RelocationEntry) delivery.GraphInput {
	in := delivery.GraphInput{Specs: specs, Claims: claims, ChangeSets: changeSets, Tracked: tracked, Policy: policy, Archived: archived, Removals: removals}
	// The journal's endpoints are read in the same vocabulary as the claims
	// and the tracked paths (batch round 28, GraphLayoutAndRename).
	journalPath := func(p string) string { return filepath.ToSlash(filepath.Clean(p)) }
	if policy.LayoutVersion >= LayoutVersion2 {
		in.LayoutV1 = LayoutV1Path
		journalPath = func(p string) string { return LayoutV1Path(filepath.ToSlash(filepath.Clean(p))) }
	}
	in.Relocations = newRelocationIndex(relocations, journalPath)
	for _, e := range relocations {
		if e.SchemaVersion == relocationJournalUnreadable {
			in.JournalUnreadable = e.From
		}
	}
	return in
}

// BuildDeliveryIntegrityWithReleases reads and writes the filesystem directly; BuildDeliveryIntegrityWithReleasesIn takes the
// operation's files.
func BuildDeliveryIntegrityWithReleases(specs []Spec, claims []ArtifactClaim, changeSets []ChangeSet, tracked []string, policy ArtifactPolicy, archived []ArchivedFragment) DeliveryIntegrityGraph {
	return BuildDeliveryIntegrityWithReleasesIn(NativeFiles(), specs, claims, changeSets, tracked, policy, archived)
}

type deliveryIntegrityReader func(string) (DeliveryIntegrityGraph, error)

// viewDeliveryIntegrity hands fn the index's retained graph without copying
// it, for callers that only read it: fn must neither modify nor keep the graph
// or anything it reaches (spec pose-review-guard-reads-the-integrity-graph-in-place).
func viewDeliveryIntegrity(projectRoot string, readIndex indexFileReader, fn func(DeliveryIntegrityGraph)) error {
	raw, _, err := readIndex("delivery-integrity.json")
	if errors.Is(err, ErrIndexGenerationUnavailable) {
		return err
	}
	if err != nil {
		return fmt.Errorf("pose: delivery-integrity index not found; run `pose index`")
	}
	if err := viewDeliveryIntegrityGraphErr(projectRoot, raw, fn); err != nil {
		return deliveryIndexError(err)
	}
	return nil
}

func (s DeliveryReader) GetDeliveryIntegrity(path string) (DeliveryIntegrityGraph, error) {
	raw, _, err := s.readIndex("delivery-integrity.json")
	if errors.Is(err, ErrIndexGenerationUnavailable) {
		return DeliveryIntegrityGraph{}, err
	}
	if err != nil {
		return DeliveryIntegrityGraph{}, fmt.Errorf("pose: delivery-integrity index not found; run `pose index`")
	}
	graph, perr := parseDeliveryIntegrityGraphErr(s.root, raw)
	if perr != nil {
		return DeliveryIntegrityGraph{}, deliveryIndexError(perr)
	}
	if path != "" {
		if err := ValidateArtifactPathIn(s.files, s.root, path, false); err != nil {
			return DeliveryIntegrityGraph{}, err
		}
		graph.Reverse, graph.Findings = delivery.SelectPath(graph.Reverse, graph.Findings, path)
	}
	return graph, nil
}

var datePrefixRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

func normalizeSpecPath(p string) string { return delivery.NormalizeSpecPath(p) }

func claimKey(c ArtifactClaim) string         { return delivery.ClaimKey(c) }
func claimKeyNoSpec(c ArtifactClaim) string   { return delivery.ClaimKeyNoSpec(c) }
func observedKey(p ObservedPath) string       { return delivery.ObservedKey(p) }
func observedPaths(p ObservedPath) []string   { return delivery.ObservedPaths(p) }
func firstObservedPath(p ObservedPath) string { return delivery.FirstObservedPath(p) }
func claimMatchesObserved(claims []ArtifactClaim, observed ObservedPath) bool {
	return delivery.ClaimMatchesObserved(claims, observed)
}
func appendUnique(values []string, value string) []string {
	return delivery.AppendUnique(values, value)
}
func appendNode(nodes []DeliveryIntegrityNode, node DeliveryIntegrityNode) []DeliveryIntegrityNode {
	return delivery.AppendNode(nodes, node)
}
func severity(policy ArtifactPolicy, code string) string { return delivery.Severity(policy, code) }
func NewDeliveryIntegrityFinding(code, severity, spec, path, set, message, remediation string) DeliveryIntegrityFinding {
	return delivery.NewDeliveryIntegrityFinding(code, severity, spec, path, set, message, remediation)
}
func governedPath(path string, policy ArtifactPolicy) bool {
	return delivery.GovernedPath(path, policy)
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
