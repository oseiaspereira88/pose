package pose

// Release archival as a witness (spec pose-release-archival-attested-by-the-ledger).
//
// A spec declares the changelog fragment it adds under
// .pose/changelogs/unreleased/. `pose release prepare` then moves it under
// .pose/changelogs/<version>/, in a commit no change set of the spec contains.
// After the cut, no claim the spec can hold passes both existence and action:
// the pending path is gone, and a rename was never performed by the spec.
//
// Prepare used to rewrite the claim into that rename. It failed the action
// check on every released spec, and it changed the Technical Plan — the
// semantic section a sealed review bundle digests — of any spec closed before
// the cut. The release manifest already records which fragment it archived, for
// which spec, with which digest; it is read here as a witness of its own,
// distinct from declaration and from Git observation.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"sort"
	"strings"
)

// ArchivedFragment is what one release manifest attests about one fragment it
// consumed.
type ArchivedFragment struct {
	Version string `json:"version"`
	Spec    string `json:"spec"`
	// Pending is where the spec declared the fragment; Archived is where the
	// release moved it.
	Pending  string `json:"pending"`
	Archived string `json:"archived"`
	// Intact reports whether the archived file still has the digest the
	// manifest froze. A changed fragment is not the one the release attests.
	Intact bool `json:"intact"`
	// Manifest is the manifest that attests it, and ManifestDigest the SHA-256
	// of its bytes, so the graph's input changes if the attestation does. Like
	// the archived file, the manifest must be tracked to count: an untracked
	// manifest is not part of the selected head.
	Manifest       string `json:"manifest"`
	ManifestDigest string `json:"manifest_digest"`
}

const pendingFragmentDir = ".pose/changelogs/unreleased/"

// LoadArchivedFragments reads every release manifest under root and returns
// what each attests, sorted by archived path. A manifest that cannot be read
// attests nothing; `pose release check` is where it is reported.
func LoadArchivedFragments(root string) []ArchivedFragment {
	return LoadArchivedFragmentsIn(NativeFiles(), root)
}

func LoadArchivedFragmentsIn(files Files, root string) []ArchivedFragment {
	entries, err := files.ReadDir(InstancePath(root, "releases"))
	if err != nil {
		return nil
	}
	archived := []ArchivedFragment{}
	refs, listed := releaseTagRefs(root)
	for _, entry := range entries {
		if !entry.IsDir() || ValidateReleaseVersion(entry.Name()) != nil {
			continue
		}
		manifest, err := LoadReleaseManifestIn(files, root, entry.Name())
		if err != nil {
			continue
		}
		manifestPath := LayoutV1Path(InstanceRel(root, "releases/")) + entry.Name() + "/manifest.json"
		manifestRaw, err := files.ReadFile(filepath.Join(root, filepath.FromSlash(manifestPath)))
		if err != nil {
			continue
		}
		manifestSum := sha256.Sum256(manifestRaw)
		// A release that has a tag is the cut the tag holds: a manifest of the working tree that is
		// not that cut attests nothing.
		boundToTag := true
		// The tags' refs are listed once for all releases, and the snapshot is
		// read at the commit the tag was resolved to (spec
		// pose-federated-proof-reads-each-input-once).
		var commit string
		var annotated bool
		var tagErr error
		if listed {
			commit, annotated, tagErr = resolveListedReleaseTag(root, entry.Name(), refs)
		} else {
			commit, annotated, tagErr = ResolveReleaseTag(root, entry.Name())
		}
		if tagErr == nil {
			if snap, snapErr := readReleaseSnapshotAtCommit(root, entry.Name(), commit, annotated); snapErr != nil || ReleaseDigest(string(manifestRaw)) != snap.ManifestDigest {
				boundToTag = false
			}
		} else if !errors.Is(tagErr, ErrReleaseTagMissing) {
			boundToTag = false
		}
		for _, fragment := range manifest.Fragments {
			if fragment.Spec == "" || fragment.Path == "" || strings.ContainsAny(fragment.Path, `/\`) {
				continue
			}
			if _, err := validateArtifactPathSyntax(fragment.Path); err != nil {
				continue
			}
			at := LayoutV1Path(InstanceRel(root, "changelogs/")) + entry.Name() + "/" + fragment.Path
			raw, err := files.ReadFile(filepath.Join(root, filepath.FromSlash(at)))
			// The digest proves the bytes; the spec they say they belong to must be the one the
			// manifest attributes them to, or a manifest could hand one spec's fragment to another.
			named := false
			if err == nil {
				fm, _ := SplitFrontmatter(string(raw))
				named = strings.TrimSpace(fm["spec"]) == fragment.Spec
			}
			archived = append(archived, ArchivedFragment{
				Version:        entry.Name(),
				Spec:           fragment.Spec,
				Pending:        pendingFragmentDir + fragment.Path,
				Archived:       at,
				Intact:         boundToTag && err == nil && named && ReleaseDigest(string(raw)) == fragment.Digest,
				Manifest:       manifestPath,
				ManifestDigest: "sha256:" + hex.EncodeToString(manifestSum[:]),
			})
		}
	}
	sort.Slice(archived, func(i, j int) bool { return archived[i].Archived < archived[j].Archived })
	return archived
}

// archivalLedger answers, for one claim, whether a release attests the
// archival that claim depends on — and, when it does not, what the manifests
// showed instead.
type archivalLedger struct {
	byPending map[string][]ArchivedFragment
	tracked   func(string) bool
}

func newArchivalLedger(archived []ArchivedFragment, tracked func(string) bool) archivalLedger {
	ledger := archivalLedger{byPending: map[string][]ArchivedFragment{}, tracked: tracked}
	for _, a := range archived {
		ledger.byPending[a.Pending] = append(ledger.byPending[a.Pending], a)
	}
	return ledger
}

// resolve returns the archival attesting that spec's fragment at pending went
// to archivedAt (any version when archivedAt is ""), or a note on why none
// does. ok is false with an empty note when pending is not a fragment path at
// all, so the caller reports exactly what it reported before.
func (l archivalLedger) resolve(spec, pending, archivedAt string) (ArchivedFragment, string, bool) {
	if !strings.HasPrefix(pending, pendingFragmentDir) {
		return ArchivedFragment{}, "", false
	}
	candidates := l.byPending[pending]
	if len(candidates) == 0 {
		return ArchivedFragment{}, "no release manifest archives " + pending, false
	}
	// A fragment lives in exactly one lifecycle location
	// (pose-release-lifecycle-closure R7). Two manifests archiving it for the
	// same spec is that contract broken, and picking either would hide it.
	versions := []string{}
	for _, a := range candidates {
		if a.Spec == spec {
			versions = append(versions, a.Version)
		}
	}
	if len(versions) > 1 {
		return ArchivedFragment{}, "releases " + strings.Join(versions, ", ") + " each archive it for spec " + spec + ", and a fragment belongs to exactly one release", false
	}
	notes := []string{}
	for _, a := range candidates {
		switch {
		case archivedAt != "" && a.Archived != archivedAt:
			continue
		case a.Spec != spec:
			notes = append(notes, "release "+a.Version+" archived it for spec "+a.Spec)
		case !a.Intact:
			notes = append(notes, "release "+a.Version+" archived it at "+a.Archived+", which no longer has the digest the manifest froze")
		case !l.tracked(a.Archived):
			notes = append(notes, "release "+a.Version+" archived it at "+a.Archived+", which is not tracked")
		case !l.tracked(a.Manifest):
			notes = append(notes, "release "+a.Version+" attests it in "+a.Manifest+", which is not tracked")
		default:
			return a, "", true
		}
	}
	if len(notes) == 0 {
		return ArchivedFragment{}, "no release manifest archives " + pending + " at " + archivedAt, false
	}
	return ArchivedFragment{}, strings.Join(notes, "; "), false
}

// explainsCreation reports whether an observed creation of a pending fragment
// is the first half of a rename an earlier release wrote into the spec and
// attested: the spec created the fragment, the release moved it. Without it, a
// repository governing .pose/changelogs sees the spec's own creation as
// undeclared, because its claim now names the rename instead.
func (l archivalLedger) explainsCreation(spec string, declared []ArtifactClaim, observed ObservedPath) bool {
	if observed.Action != "created" && observed.Action != "modified" {
		return false
	}
	for _, claim := range declared {
		if claim.Action == "renamed" && claim.OldPath == observed.Path {
			if _, _, ok := l.resolve(spec, claim.OldPath, claim.NewPath); ok {
				return true
			}
		}
	}
	return false
}
