package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Validation evidence binds to the material it validated (spec
// pose-validation-evidence-material-binding, ADR
// validation-evidence-binds-to-validated-material). A commit whose every
// changed path is a derived administrative record does not change what the
// checks exercised, so it does not move the material digest.

// engineVersion is the running engine, registered by the binaries (internal/pose
// stays importable on its own). It is part of every material digest, so a new
// engine never inherits evidence the previous one produced.
var engineVersion = "unregistered"

// SetEngineVersion registers the running engine for material digests.
func SetEngineVersion(v string) { engineVersion = v }

// administrativeDirs is the closed list of derived-record directories. It is
// owned by the engine; adding a class is a contract change that needs an ADR.
var administrativeDirs = []string{".pose/indexes/", ".pose/results/", ".pose/state/", ".pose/assessments/"}

// materialIndexes are files inside an administrative directory that still
// change what the checks demand.
var materialIndexes = map[string]bool{".pose/indexes/validation-matrix.json": true}

// IsAdministrativePath reports whether p is a derived administrative record,
// reading a layout-2 path as the layout-1 path it maps from.
func IsAdministrativePath(p string) bool {
	return isAdministrativePathIn(2, p)
}

// MayHoldAdministrativeRecord reports whether a declared dependency p can
// reach an administrative record: p is one, lies in an administrative
// directory or a review family, or encloses one. A layout-2 path is read as
// the layout-1 path it maps from, and a layout-2 directory that encloses
// the new spelling of any such record or family counts too (batch rounds 52
// and 53, cost N1).
func MayHoldAdministrativeRecord(root, p string) bool {
	p = path.Clean(filepath.ToSlash(p))
	// A material index, where this instance's layout keeps it, is read by
	// the checks themselves, and its committed content is what they ran on;
	// the same name elsewhere is no exception (batch rounds 54 and 55, cost
	// N1).
	for v1 := range materialIndexes {
		if p == InstanceRel(root, v1) {
			return false
		}
	}
	instance := path.Dir(strings.TrimSuffix(administrativeDirs[0], "/"))
	if IsAdministrativePathAt(root, p) || mayHoldAdministrativeV1(instance, LayoutV1Path(p)) {
		return true
	}
	for from, to := range layoutV2Map {
		if target := instance + "/" + to; mayHoldAdministrativeV1(instance, instance+"/"+from) && (target == p || strings.HasPrefix(target, p+"/")) {
			return true
		}
	}
	return false
}

// mayHoldAdministrativeV1 is MayHoldAdministrativeRecord for a layout-1 path.
func mayHoldAdministrativeV1(instance, p string) bool {
	if isAdministrativePathIn(1, p) || p == "." || p == instance || strings.HasPrefix(p, instance+"/review-") {
		return true
	}
	for _, dir := range administrativeDirs {
		if strings.HasPrefix(dir, p+"/") || strings.HasPrefix(p+"/", dir) {
			return true
		}
	}
	return false
}

// IsAdministrativePathAt classifies p for the instance at root, by the
// layout it declares: a layout-1 tree keeps the classification it had
// before the resolver (batch round 26, Round9MaterialIdentity).
func IsAdministrativePathAt(root, p string) bool {
	return isAdministrativePathIn(InstanceLayoutVersion(root), p)
}

// isAdministrativePathIn is IsAdministrativePath for an instance of layout:
// the lists name layout-1 paths, and only a layout-2 instance maps its paths
// back to them; a layout-1 tree is classified by its own spelling, so a
// layout-2-shaped path there keeps the class it always had (spec
// pose-instance-path-resolver R4; batch round 24, N1).
func isAdministrativePathIn(layout int, p string) bool {
	if p == "" || p != path.Clean(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../") {
		return false
	}
	if layout >= 2 {
		p = LayoutV1Path(p)
	}
	if materialIndexes[p] {
		return false
	}
	if !recordExtensions[strings.ToLower(path.Ext(p))] {
		return false
	}
	for _, dir := range administrativeDirs {
		if strings.HasPrefix(p, dir) {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(p, ".pose/"); ok {
		if i := strings.Index(rest, "/"); i > 0 && strings.HasPrefix(rest[:i], "review-") {
			return true
		}
	}
	return false
}

// recordExtensions are the data formats a derived record is written in. Code or
// a script stored in a class is material: that keeps a source file moved or
// copied into a class from hiding its later edits. A copied data file stays
// indistinguishable from a record; a check that reads data out of a derived-record
// directory is outside this contract (ADR validation-evidence-binds-to-validated-material).
var recordExtensions = map[string]bool{".json": true, ".jsonl": true, ".ndjson": true, ".md": true, ".txt": true, ".log": true, ".transcript": true}

// TreeEntry is one entry of the validated head's tree.
type TreeEntry struct{ Mode, Blob string }

func regularMode(mode string) bool { return mode == "100644" || mode == "100755" }

// MaterialInputs are what a material digest is computed from: the paths a change
// set names (both sides of a rename, and the validation matrix) and the
// destinations of renames. They are stored with the set so the digest can be
// recomputed against the current tree without the commits' own records.
type MaterialInputs struct {
	Names []string `json:"names"`
	Moved []string `json:"moved,omitempty"`
}

// MaterialInputsOf derives the inputs from per-commit path records. They must
// be unmerged: folding a create and a later rename into one creation would hide
// that the file moved into a class.
func MaterialInputsOf(paths []ObservedPath) MaterialInputs {
	names := map[string]bool{".pose/indexes/validation-matrix.json": true}
	moved := map[string]bool{}
	for _, p := range paths {
		for _, name := range []string{p.Path, p.OldPath, p.NewPath} {
			if name != "" {
				names[name] = true
			}
		}
		// A rename destination is material whatever directory it lands in:
		// otherwise moving a source file into a class would hide its later edits.
		if p.OldPath != "" && p.NewPath != "" {
			moved[p.NewPath] = true
		}
	}
	in := MaterialInputs{}
	for name := range names {
		in.Names = append(in.Names, name)
	}
	for name := range moved {
		in.Moved = append(in.Moved, name)
	}
	sort.Strings(in.Names)
	sort.Strings(in.Moved)
	return in
}

// MaterialSetDigest digests the head state of the material a change set
// touched: every path it names (both sides of a rename) with its mode and blob
// at the validated head, minus the paths that are administrative records and
// still regular files there, plus the validation matrix. A symlink, submodule
// or directory in an administrative class is material; so is a path that left
// a class. tree maps each named path (and the matrix) to its entry; a path
// absent from the head tree is "absent".
func MaterialSetDigest(in MaterialInputs, tree map[string]TreeEntry) string {
	return MaterialSetDigestIn(2, in, tree)
}

// MaterialSetDigestIn is MaterialSetDigest for an instance of layout, whose
// administrative classes are read in that layout's spelling (batch round
// 24, N1).
func MaterialSetDigestIn(layout int, in MaterialInputs, tree map[string]TreeEntry) string {
	moved := map[string]bool{}
	for _, name := range in.Moved {
		moved[name] = true
	}
	sorted := in.Names
	h := sha256.New()
	for _, name := range sorted {
		entry, present := tree[name]
		if isAdministrativePathIn(layout, name) && !moved[name] && (!present || regularMode(entry.Mode)) {
			continue
		}
		if !present {
			h.Write([]byte(name + "\x00absent\n"))
			continue
		}
		h.Write([]byte(name + "\x00" + entry.Mode + "\x00" + entry.Blob + "\n"))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// MaterialDigestUnreadable marks a change set whose head tree could not be read
// or whose checkout is not complete. It never binds evidence and never lets
// evidence recorded without it pass as current.
const MaterialDigestUnreadable = "unreadable"

// MaterialBindingUnavailable is recorded for a scope whose material cannot be
// established, so the result is stale for it instead of falling back to the
// commit-bound rules.
const MaterialBindingUnavailable = "unavailable"

// MaterialBinding returns what a validation run should record for a spec: the
// scoped digest, the unavailable marker when a change set's material could not
// be read, or nothing when the spec has no material-bound change set.
func MaterialBinding(graph DeliveryIntegrityGraph, spec string) (string, bool) {
	sets := 0
	for _, set := range graph.ChangeSets {
		if set.Spec != spec {
			continue
		}
		sets++
		// A set read back from the report history carries no material digest, and
		// one that could not be read has the unreadable marker: either way the
		// scope's material cannot be established, so the run records the binding as
		// unavailable instead of silently falling back to the commit-bound rules.
		if set.MaterialDigest == "" || set.MaterialDigest == MaterialDigestUnreadable {
			return MaterialBindingUnavailable, true
		}
	}
	if sets == 0 {
		return "", false
	}
	if digest := ScopedMaterialDigest(graph, spec); digest != "" {
		return digest, true
	}
	return "", false
}

// ScopedMaterialDigest binds evidence to the claims and material of one spec's
// change sets and to the engine. It is empty when any change set has no
// material digest, so no binding can be recorded for it.
func ScopedMaterialDigest(graph DeliveryIntegrityGraph, spec string) string {
	claims := []ArtifactClaim{}
	digests := []string{}
	for _, claim := range graph.Claims {
		if claim.Spec == spec {
			claims = append(claims, claim)
		}
	}
	for _, set := range graph.ChangeSets {
		if set.Spec != spec {
			continue
		}
		if set.MaterialDigest == "" || set.MaterialDigest == MaterialDigestUnreadable {
			return ""
		}
		digests = append(digests, set.MaterialDigest)
	}
	if len(digests) == 0 {
		return ""
	}
	sort.Slice(claims, func(i, j int) bool { return claimKey(claims[i]) < claimKey(claims[j]) })
	sort.Strings(digests)
	raw, _ := json.Marshal(struct {
		Engine string          `json:"engine"`
		Claims []ArtifactClaim `json:"claims"`
		Digest []string        `json:"material"`
	}{engineVersion, claims, digests})
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// withoutMaterialDigest copies change sets without the material digest, so the
// commit-bound digests keep the representation results were recorded against.
func withoutMaterialDigest(sets []ChangeSet) []ChangeSet {
	out := make([]ChangeSet, len(sets))
	for i, set := range sets {
		set.MaterialDigest = ""
		set.MaterialInputs = nil
		out[i] = set
	}
	return out
}

// CurrentMaterialDigests recomputes the material digest of each set from its
// stored inputs against the current tree, through the hook the binary
// registered. Evidence is judged against these, not against the digests the
// persisted index recorded when it was built: an untrailered commit after the
// index changes what the evidence describes (spec
// pose-validation-evidence-material-binding R6). A set without inputs, or a
// binary without a hook, keeps the recorded digest.
var CurrentMaterialDigests func(root string, inputs MaterialInputs) string

// SetCurrentMaterialDigests registers the recomputation.
func SetCurrentMaterialDigests(f func(root string, inputs MaterialInputs) string) {
	CurrentMaterialDigests = f
}

// currentMaterialHead resolves a repository's HEAD to its commit, and
// currentMaterialAt digests a set's inputs in that commit's tree; the binary
// registers both. A commit names its tree by content, so the digest of the
// same inputs at the same commit is kept for the process: a review bundle
// recomputes the material of every change set of the graph for every spec it
// prepares, and a governance check prepares bundles for every scope (spec
// pose-federated-proof-reads-each-input-once).
var (
	currentMaterialHead func(root string) string
	currentMaterialAt   func(root, head string, inputs MaterialInputs) string
	// currentMaterialKept bounds the kept digests of a long-running process
	// (the MCP server sees HEAD move): past the bound, they are dropped.
	currentMaterialKept = newKeptCache[string](20000)
)

// SetCurrentMaterialAt registers the commit-bound recomputation.
func SetCurrentMaterialAt(head func(root string) string, at func(root, head string, inputs MaterialInputs) string) {
	currentMaterialHead, currentMaterialAt = head, at
	currentMaterialBatch = nil
}

// SetCurrentMaterialBatch optionally supplies a graph-local reader. Like
// SetCurrentMaterialAt it is registered at startup. The reader is called
// only for cache misses bound to a full commit, never for symbolic HEAD.
func SetCurrentMaterialBatch(f func(string, string, []ChangeSet) func(MaterialInputs) string) {
	currentMaterialBatch = f
}

var currentMaterialBatch func(string, string, []ChangeSet) func(MaterialInputs) string

func withCurrentMaterial(root string, sets []ChangeSet) []ChangeSet {
	if CurrentMaterialDigests == nil && currentMaterialAt == nil {
		return sets
	}
	// HEAD is resolved once for the whole graph; a set's digest is then the
	// digest at that commit. Unresolvable HEAD falls back to reading the tree
	// of HEAD per set, uncached.
	head := ""
	if CurrentMaterialDigests == nil && currentMaterialHead != nil {
		head = currentMaterialHead(root)
	}
	var batch func(MaterialInputs) string
	if len(sets) > 1 && CurrentMaterialDigests == nil && currentMaterialBatch != nil && isGitRevision(head) {
		batch = currentMaterialBatch(root, head, sets)
	}
	out := make([]ChangeSet, len(sets))
	for i, set := range sets {
		if set.MaterialInputs != nil && set.MaterialDigest != "" && set.MaterialDigest != MaterialDigestUnreadable {
			set.MaterialDigest = currentMaterialDigest(root, head, *set.MaterialInputs, batch)
		}
		out[i] = set
	}
	return out
}

func currentMaterialDigest(root, head string, inputs MaterialInputs, batch func(MaterialInputs) string) string {
	if CurrentMaterialDigests != nil {
		return CurrentMaterialDigests(root, inputs)
	}
	if !isGitRevision(head) {
		return currentMaterialAt(root, "HEAD", inputs)
	}
	encoded, err := json.Marshal(inputs)
	if err != nil {
		return currentMaterialAt(root, head, inputs)
	}
	key := filepath.Clean(root) + "\x00" + head + "\x00" + string(encoded)
	// An unreadable tree is not the commit's answer: it is asked again
	// (review round 1, F1).
	return currentMaterialKept.get(key, func() (string, bool) {
		var digest string
		if batch != nil {
			digest = batch(inputs)
		} else {
			digest = currentMaterialAt(root, head, inputs)
		}
		return digest, digest != "" && digest != MaterialDigestUnreadable
	})
}
