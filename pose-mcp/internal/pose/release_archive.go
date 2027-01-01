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
	"github.com/harne8/pose-mcp/internal/delivery"
	"path/filepath"
	"sort"
	"strings"
)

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
				Pending:        delivery.PendingFragmentDir + fragment.Path,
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
