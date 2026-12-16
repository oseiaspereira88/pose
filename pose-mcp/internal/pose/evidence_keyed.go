package pose

// Review evidence keyed by scope and bundle (spec
// pose-evidence-ledgers-keyed-by-scope; ADR instance-layout-by-purpose,
// section 3). In a layout-2 instance a bundle and the records about it live
// in one directory:
//
//	.pose/evidence/<kind>/<slug>/<bundle-id>/
//	  bundle.json
//	  attestations/<attestation-id>.json
//
// A milestone scope takes two segments, roadmap then milestone, each a
// validated slug. A scope read lists its own directory; a read by bundle id
// finds the directory through an index built per operation from directory
// listings alone. The ledger directories of before stay readable while they
// exist.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// keyedEvidenceWrites places new bundles in their keyed directory. It stays
// off until every reader of an evidence path knows the keyed layout; the
// records about a bundle always go where the bundle is.
var keyedEvidenceWrites = false

const (
	evidenceRel             = KeyedEvidenceRoot
	keyedBundleFile         = "bundle.json"
	keyedAttestationsSubdir = "attestations"
)

// keyedEvidenceKinds are the scope kinds a keyed directory is named by, with
// the number of path segments their slug takes.
var keyedEvidenceKinds = map[string]int{"spec": 1, "roadmap": 1, "milestone": 2}

// EvidenceScopeRel is the keyed directory of scope's evidence.
func EvidenceScopeRel(scope string) (string, error) {
	ref, err := ParseScopeRef(scope)
	if err != nil {
		return "", err
	}
	if ref.Kind == "milestone" {
		return path.Join(evidenceRel, "milestone", ref.Roadmap, ref.Milestone), nil
	}
	return path.Join(evidenceRel, ref.Kind, ref.Slug), nil
}

// EvidenceBundleRel is the keyed directory of a bundle of scope.
func EvidenceBundleRel(scope, bundleID string) (string, error) {
	if !validReviewBundleID(bundleID) {
		return "", fmt.Errorf("pose: invalid review bundle id %q", bundleID)
	}
	dir, err := EvidenceScopeRel(scope)
	if err != nil {
		return "", err
	}
	return path.Join(dir, bundleID), nil
}

func validReviewBundleID(id string) bool {
	return strings.HasPrefix(id, "rvb-") && len(id) == 20 && isLowerHex(id[4:])
}

func validReviewAttestationID(id string) bool {
	return strings.HasPrefix(id, "rva-") && len(id) == 20 && isLowerHex(id[4:])
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return s != ""
}

// writesKeyedEvidence: a new bundle goes to its keyed directory.
func (s Store) writesKeyedEvidence() bool {
	return keyedEvidenceWrites && InstanceLayoutVersion(s.Root) == 2
}

// keyedBundle is one keyed bundle directory.
type keyedBundle struct {
	ID    string
	Scope string
	Rel   string
}

// keyedEvidenceIndex is every keyed bundle directory of the instance, and
// what under the keyed tree is not one.
type keyedEvidenceIndex struct {
	Bundles map[string]keyedBundle
	Losses  []SourceLoss
}

// keyedEvidence lists the keyed tree once per operation. The index is shared
// by the operation's readers: none of them changes it.
func (s Store) keyedEvidence() (keyedEvidenceIndex, error) {
	index, _, err := memoizedLedgerRead(s.fsys(), "keyed-evidence\x00"+filepath.Clean(s.Root), s.listKeyedEvidence)
	return index, err
}

func (s Store) listKeyedEvidence() (keyedEvidenceIndex, error) {
	index := keyedEvidenceIndex{Bundles: map[string]keyedBundle{}, Losses: []SourceLoss{}}
	seen := map[string][]keyedBundle{}
	kinds := make([]string, 0, len(keyedEvidenceKinds))
	for kind := range keyedEvidenceKinds {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		scopes, losses, err := s.keyedScopeDirs(kind)
		if err != nil {
			return keyedEvidenceIndex{}, err
		}
		index.Losses = append(index.Losses, losses...)
		for _, scope := range scopes {
			bundles, losses, err := s.keyedBundlesOf(scope)
			if err != nil {
				return keyedEvidenceIndex{}, err
			}
			index.Losses = append(index.Losses, losses...)
			for _, b := range bundles {
				seen[b.ID] = append(seen[b.ID], b)
			}
		}
	}
	for id, places := range seen {
		if len(places) == 1 {
			index.Bundles[id] = places[0]
			continue
		}
		// One bundle in two scopes is neither's until the copies are
		// resolved by hand.
		for _, b := range places {
			index.Losses = append(index.Losses, SourceLoss{Producer: "review-bundles", Artifact: b.Rel, Kind: LossInvalid, Detail: "the bundle has a keyed directory under more than one scope"})
		}
	}
	return index, nil
}

// keyedScopeDirs lists the scopes of kind that have a keyed directory.
func (s Store) keyedScopeDirs(kind string) ([]string, []SourceLoss, error) {
	base := path.Join(evidenceRel, kind)
	first, losses, err := s.keyedSubdirs(base, func(name string) bool { return ValidateSlug(name) == nil })
	if err != nil {
		return nil, nil, err
	}
	scopes := []string{}
	for _, name := range first {
		if keyedEvidenceKinds[kind] == 1 {
			scopes = append(scopes, kind+":"+name)
			continue
		}
		second, more, err := s.keyedSubdirs(path.Join(base, name), func(name string) bool { return ValidateSlug(name) == nil })
		if err != nil {
			return nil, nil, err
		}
		losses = append(losses, more...)
		for _, milestone := range second {
			scopes = append(scopes, kind+":"+name+"/"+milestone)
		}
	}
	return scopes, losses, nil
}

// keyedBundlesOf lists the bundle directories of scope.
func (s Store) keyedBundlesOf(scope string) ([]keyedBundle, []SourceLoss, error) {
	dir, err := EvidenceScopeRel(scope)
	if err != nil {
		return nil, nil, err
	}
	names, losses, err := s.keyedSubdirs(dir, validReviewBundleID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]keyedBundle, 0, len(names))
	for _, id := range names {
		out = append(out, keyedBundle{ID: id, Scope: scope, Rel: path.Join(dir, id)})
	}
	return out, losses, nil
}

// keyedSubdirs lists the directories under rel whose names valid accepts;
// any other entry is a loss, never skipped in silence. A missing rel is
// empty. A link is refused, as for every review artifact directory.
func (s Store) keyedSubdirs(rel string, valid func(string) bool) ([]string, []SourceLoss, error) {
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, rel, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.fsys().ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	names := []string{}
	losses := []SourceLoss{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !valid(name) || entry.Type()&fs.ModeSymlink != 0 || !entry.IsDir() {
			losses = append(losses, SourceLoss{Producer: "review-bundles", Artifact: path.Join(rel, name), Kind: LossInvalid, Detail: "the entry is not a keyed evidence directory"})
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, losses, nil
}

// keyedBundleRel is where bundle id is kept in the keyed tree, if it is.
func (s Store) keyedBundleRel(id string) (keyedBundle, bool, error) {
	index, err := s.keyedEvidence()
	if err != nil {
		return keyedBundle{}, false, err
	}
	b, ok := index.Bundles[id]
	return b, ok, nil
}
