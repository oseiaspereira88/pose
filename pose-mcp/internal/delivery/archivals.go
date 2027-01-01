package delivery

import (
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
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

const PendingFragmentDir = core.InstanceDirectory + "/changelogs/unreleased/"

// ArchivalLedger answers, for one claim, whether a release attests the
// archival that claim depends on — and, when it does not, what the manifests
// showed instead.
type ArchivalLedger struct {
	byPending map[string][]ArchivedFragment
	tracked   func(string) bool
}

func NewArchivalLedger(archived []ArchivedFragment, tracked func(string) bool) ArchivalLedger {
	ledger := ArchivalLedger{byPending: map[string][]ArchivedFragment{}, tracked: tracked}
	for _, a := range archived {
		ledger.byPending[a.Pending] = append(ledger.byPending[a.Pending], a)
	}
	return ledger
}

// resolve returns the archival attesting that spec's fragment at pending went
// to archivedAt (any version when archivedAt is ""), or a note on why none
// does. ok is false with an empty note when pending is not a fragment path at
// all, so the caller reports exactly what it reported before.
func (l ArchivalLedger) Resolve(spec, pending, archivedAt string) (ArchivedFragment, string, bool) {
	if !strings.HasPrefix(pending, PendingFragmentDir) {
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

// ExplainsCreation reports whether an observed creation of a pending fragment
// is the first half of a rename an earlier release wrote into the spec and
// attested: the spec created the fragment, the release moved it. Without it, a
// repository governing .pose/changelogs sees the spec's own creation as
// undeclared, because its claim now names the rename instead.
func (l ArchivalLedger) ExplainsCreation(spec string, declared []ArtifactClaim, observed ObservedPath) bool {
	if observed.Action != "created" && observed.Action != "modified" {
		return false
	}
	for _, claim := range declared {
		if claim.Action == "renamed" && claim.OldPath == observed.Path {
			if _, _, ok := l.Resolve(spec, claim.OldPath, claim.NewPath); ok {
				return true
			}
		}
	}
	return false
}
