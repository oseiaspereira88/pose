package delivery

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// recordedPatch is a published trailer set's digest and its rendering.
type recordedPatch struct {
	unproven  bool
	digest    []byte
	rendering string
}

// recordedTrailerPatches returns, per spec, the digest and rendering of its
// trailer change set in the published index when that set names exactly the
// spec's current ordered trailer commits and was rendered a known way,
// whatever the reuse bypass says.
func recordedTrailerPatches(recorded []ChangeSet, specTrailers map[string][]string) map[string]recordedPatch {
	out := map[string]recordedPatch{}
	for _, set := range recorded {
		commits := specTrailers[set.Spec]
		if set.Selector != "trailers:"+set.Spec || len(commits) == 0 || len(set.Commits) != len(commits) {
			continue
		}
		same := true
		for i := range commits {
			if commits[i] != set.Commits[i] {
				same = false
				break
			}
		}
		// A digest rendered an unknown way, or by an engine that did not say
		// how, is computed again (ISB-2).
		if !knownPatchRendering(set.DiffRendering) {
			continue
		}
		// Both this and adoptPublishedIdentity take the same record:
		// the first valid show/2 one, else the first valid one (batch round
		// 27, N11RecordSelection; round 28, N1201).
		raw, ok := recordedDiffDigest(set)
		if !same || !ok || !changeSetIdentityHolds(set, raw) {
			continue
		}
		if prior, taken := out[set.Spec]; taken && !(prior.rendering != patchRenderingLegacy && set.DiffRendering == patchRenderingLegacy) {
			continue
		}
		out[set.Spec] = recordedPatch{digest: raw, rendering: set.DiffRendering, unproven: set.DiffRendering != patchRenderingLegacy && set.DiffOrigin != guardedPatchOrigin}
	}
	return out
}

// publishedChangeSets reads the published change sets, and tells a
// legacy index without a descriptor (no publication: nothing to keep) from a
// publication that exists and cannot be read. The second is an error: taken
// for an empty publication, it re-identified every show/2 set under show/3
// (batch round 14 of pose-patch-rendering-full-index, N1).
func (r Repository) publishedChangeSets() ([]ChangeSet, error) {
	// Read through the generation-checked index API: an edited alias or one
	// an interrupted publication left is never a source of digests (batch
	// review F1).
	raw, err := r.Host.PublishedIndex()
	var none *NotPublished
	if errors.As(err, &none) {
		// A descriptor HEAD tracks was published: missing from the worktree,
		// it is a publication that cannot be read, not none (batch round 15
		// of pose-patch-rendering-full-index, N2).
		// Named in root's layout, not the working directory's.
		descriptor := r.Host.InstanceRel("indexes/generation.json")
		// Absence is established, not inferred from a failed probe: a read
		// budget or Git I/O failure is not evidence that nothing was
		// published (batch round 24, N3).
		tracked, perr := r.descriptorTrackedAtHead(descriptor)
		if perr != nil {
			return nil, fmt.Errorf("whether the index descriptor %s was published cannot be established (%v), so the identity of the change sets is unknown; run again", descriptor, perr)
		}
		if tracked {
			return nil, fmt.Errorf("the published index descriptor %s is tracked at HEAD and cannot be read (%v); restore it from Git (git restore -- %s) and run again", descriptor, err, r.Host.InstanceRel("indexes"))
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the published index cannot be read, so the identity of its change sets is unknown (%v); restore the published index from Git (git restore -- %s) and run again", err, r.Host.InstanceRel("indexes"))
	}
	var graph DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		return nil, fmt.Errorf("the published delivery index is not valid JSON (%v); restore the published index from Git and run again", err)
	}
	return graph.ChangeSets, nil
}

// descriptorTrackedAtHead reports whether HEAD tracks path. It answers false
// only on confirmed absence: ls-tree listed nothing, the root is in no
// repository, or HEAD is unborn (its branch names no commit); any other
// failure is returned.
func (r Repository) descriptorTrackedAtHead(path string) (bool, error) {
	out, err := r.output(64*1024, "ls-tree", "--name-only", "HEAD", "--", path)
	if err == nil {
		return strings.TrimSpace(string(out)) != "", nil
	}
	// Outside a repository nothing was published through Git.
	if strings.Contains(err.Error(), "not a git repository") {
		return false, nil
	}
	ref, rerr := r.output(4096, "symbolic-ref", "-q", "HEAD")
	if rerr != nil {
		return false, err
	}
	name := strings.TrimSpace(string(ref))
	refs, ferr := r.output(4096, "for-each-ref", "--format=%(objectname)", name)
	if ferr == nil && name != "" && strings.TrimSpace(string(refs)) == "" {
		return false, nil // unborn HEAD: nothing was published
	}
	return false, err
}

// adoptPublishedIdentity gives set the identity of the published trailer set
// of the same spec, selector and commits, as the index decides it
// (recordedPatchDecisions): a show/2 set keeps its identity even where the
// guard refuses reuse, a show/3 set only where reuse is safe (batch round
// 23, R7Parity). The identity comes with the patch digest it was made of,
// never with the digest rendered now (R7Tuple).
func adoptPublishedIdentity(set *ChangeSet, published []ChangeSet, spec string, safe bool) bool {
	// The record taken is the one recordedTrailerPatches takes: the first
	// valid show/2 record, which a show/3 record before it never hides
	// (ADR patch-rendering-full-index: a show/2 set is never re-identified),
	// else the first valid one (batch round 27, N11RecordSelection; round
	// 28, N1201).
	var chosen *ChangeSet
	for i := range published {
		p := &published[i]
		if p.Spec != spec || p.Selector != set.Selector || p.ResolvedBase != set.ResolvedBase || p.ResolvedHead != set.ResolvedHead || !knownPatchRendering(p.DiffRendering) || !slices.Equal(p.Commits, set.Commits) {
			continue
		}
		if raw, ok := recordedDiffDigest(*p); !ok || !changeSetIdentityHolds(*p, raw) {
			continue
		}
		if chosen == nil || (chosen.DiffRendering != patchRenderingLegacy && p.DiffRendering == patchRenderingLegacy) {
			chosen = p
		}
	}
	if chosen == nil || (!safe && chosen.DiffRendering != patchRenderingLegacy) {
		return false
	}
	set.ID, set.DiffRendering, set.DiffDigest = chosen.ID, chosen.DiffRendering, chosen.DiffDigest
	return true
}

// changeSetIdentityHolds reports whether a recorded set's ID is the one its
// own spec, resolved range and patch digest derive: a set whose digest was
// changed without its ID, or the reverse, is not reused, so the index and
// artifact-check never copy an identity that no longer names its digest
// (batch round 29, Tuple13).
func changeSetIdentityHolds(set ChangeSet, digest []byte) bool {
	sum := sha256.Sum256([]byte(set.Spec + "\x00" + set.ResolvedBase + "\x00" + set.ResolvedHead + "\x00" + hex.EncodeToString(digest)))
	return set.ID == "cs-"+hex.EncodeToString(sum[:6])
}

// recordedDiffDigest is a recorded set's patch digest, when it is a
// well-formed sha256 digest.
func recordedDiffDigest(set ChangeSet) ([]byte, bool) {
	if !strings.HasPrefix(set.DiffDigest, "sha256:") {
		return nil, false
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(set.DiffDigest, "sha256:"))
	return raw, err == nil && len(raw) == sha256.Size
}

// This marker only allows the fast path under a currently safe guard.
// Old show/3 labels predate the unsafe-rendering fix and need verification.
const guardedPatchOrigin = "guarded-v1"

// Derive the endpoints from the actual ordered trailer list. A self-consistent
// ID and recorded range alone cannot identify the set the index would build.
func (r Repository) boundTrailerRecords(sets []ChangeSet, lists map[string][]string) []ChangeSet {
	var bound []ChangeSet
	parents := map[string]string{}
	for _, set := range sets {
		list := lists[set.Spec]
		if len(list) == 0 || set.Selector != "trailers:"+set.Spec || !slices.Equal(list, set.Commits) || set.ResolvedHead != list[len(list)-1] {
			continue
		}
		first := list[0]
		parent, known := parents[first]
		if !known {
			var err error
			parent, err = r.resolveRevision(first + "^")
			if err != nil {
				isRoot, e := r.commitHasNoParent(first)
				if e != nil || !isRoot {
					continue
				}
				parent = GitEmptyTree(first)
			}
			parents[first] = parent
		}
		if set.ResolvedBase == parent {
			bound = append(bound, set)
		}
	}
	return bound
}

// recordedPatchDecisions chooses the published digests a collection keeps.
// Where reuse is safe and not bypassed, every recorded digest is kept with its
// rendering. A show/2 set is never re-identified under show/3 (ADR
// patch-rendering-full-index): under --no-reuse, and also where the guard
// refuses reuse, it is rendered again as show/2 — equal, it is confirmed;
// different or unreadable, its digest and identity stand and the drift is
// reported (batch round 15 of pose-patch-rendering-full-index, N3). Any other
// set the guard refuses, or --no-reuse bypasses, is pending: it is read
// fresh with the other specs, through the shared collector and after the
// path checks, and settlePendingSets decides with that fresh digest (batch
// round 33, Repeat17).
func (c *Collector) recordedPatchDecisions(trailerOrder []SpecTrailerLogEntry, recorded map[string]recordedPatch, wanted map[string]bool, safe, bypass bool) (map[string][]byte, map[string]string, map[string]recordedPatch) {
	digests, renderingOf, pending := map[string][]byte{}, map[string]string{}, map[string]recordedPatch{}
	legacy := map[string]bool{}
	if !safe || bypass {
		for spec, r := range recorded {
			if r.rendering == patchRenderingLegacy && wanted[spec] {
				legacy[spec] = true
			}
		}
	}
	var freshLegacy map[string][]byte
	var failedLegacy map[string]error
	if len(legacy) > 0 {
		freshLegacy, failedLegacy = c.compareTrailerPatches(trailerOrder, legacy, func(rest ...string) []string {
			return patchShowArgsFor(patchRenderingLegacy, rest...)
		}, func(spec, sha string, err error) {
			c.drift = append(c.drift, spec+"\x00"+sha+": "+err.Error())
		})
	}
	for spec, r := range recorded {
		switch {
		case safe && !bypass && !r.unproven:
			digests[spec], renderingOf[spec] = r.digest, r.rendering
		case legacy[spec]:
			fresh, err := freshLegacy[spec], failedLegacy[spec]
			if err == nil && !bytes.Equal(fresh, r.digest) {
				c.drift = append(c.drift, spec)
			}
			digests[spec], renderingOf[spec] = r.digest, patchRenderingLegacy
		case r.rendering != patchRenderingLegacy && wanted[spec]:
			pending[spec] = r
		}
	}
	return digests, renderingOf, pending
}

// settlePendingSets decides each pending set with the digest just read fresh
// under the current rendering, which is kept, never read again. A match keeps
// the recorded digest, rendering and identity; a show/3 set of text alone
// matches here too, since both renderings write it the same way.
//
// A show/3 set that misses holds a binary file, or is not what was published.
// It is rendered as show/3, and then as show/3 ran before the compression
// pin, at the repository's own compression, which no setting records. Each
// rendering is one pass shared by all such sets, so a commit several of them
// share is streamed once (batch round 34, Repeat18). Where neither derives
// the digest, a set that changes a binary file stands unverified, with those
// files returned for the warning: its compressed bytes depend on the library
// of the machine that published it (ADR binary-patches-named-by-blob).
//
// Every other set is a mismatch, returned with the renderings tried: its
// caller fails the verification and the published identity is left as it was
// (batch round 34, Proof18, Label18 and Silent18). A spec whose fresh read
// failed is left to that failure.
func (r Repository) settlePendingSets(order []SpecTrailerLogEntry, pending map[string]recordedPatch, fresh map[string][]byte) (kept map[string]recordedPatch, unverified map[string][]string, mismatched map[string]string) {
	kept, unverified, mismatched = map[string]recordedPatch{}, map[string][]string{}, map[string]string{}
	retry := map[string]bool{}
	for spec, record := range pending {
		now := fresh[spec]
		switch {
		case now == nil:
		case bytes.Equal(now, record.digest):
			kept[spec] = record
		case record.rendering == patchRenderingCompressed:
			retry[spec] = true
		default:
			mismatched[spec] = "its " + record.rendering + " change set renders to another digest; its recorded digest cannot be verified"
		}
	}
	for _, args := range []func(...string) []string{patchShowArgsCompressed, patchShowArgsBeforeThePin} {
		if len(retry) == 0 {
			break
		}
		digests, failed := r.trailerPatchDigestsSharedWith(order, retry, args)
		for spec := range retry {
			if err := failed[spec]; err != nil {
				mismatched[spec] = "its show/3 change set renders to another digest, and could not be rendered again as it was published (" + err.Error() + "); its recorded digest cannot be verified"
				delete(retry, spec)
			} else if bytes.Equal(digests[spec], pending[spec].digest) {
				kept[spec] = pending[spec]
				delete(retry, spec)
			}
		}
	}
	for spec := range retry {
		paths, err := r.binaryFilesOfTrailerSet(order, spec)
		switch {
		case err != nil:
			mismatched[spec] = "its show/3 change set renders to another digest, and its binary files could not be read (" + err.Error() + "); its recorded digest cannot be verified"
		case len(paths) > 0:
			kept[spec], unverified[spec] = pending[spec], paths
		default:
			mismatched[spec] = "its show/3 change set renders to another digest under the pinned compression and under the repository's own, and changes no binary file; its recorded digest cannot be verified"
		}
	}
	return kept, unverified, mismatched
}

// SourceChanged is the error of an attribute source outside the repository's
// commits that changed while the change sets were read.
type SourceChanged struct{ Err error }

func (e *SourceChanged) Error() string { return e.Err.Error() }
func (e *SourceChanged) Unwrap() error { return e.Err }

// SpecChangeSets are the change sets one spec is judged on: those the report
// history recorded and that of its trailer commits, with the identity index and
// check give it.
func (c *Collector) SpecChangeSets(spec string) ([]ChangeSet, error) {
	r := c.Repository
	var sets []ChangeSet
	history, _ := r.Host.RecordedChangeSets()
	for _, recorded := range history {
		if recorded.Spec == spec {
			sets = append(sets, recorded)
		}
	}
	// The published digest of the same ordered commits is resolved
	// before any patch is streamed, as the index resolves it: a set
	// whose patch cannot be read now keeps its published identity, and
	// a read that fails for any other set is reported, not skipped
	// (batch round 24 of pose-patch-rendering-full-index, N2).
	specTrailers, trailerOrder, err := r.TrailerCommits()
	if err != nil {
		return nil, fmt.Errorf("the commits carrying POSE-Spec trailers could not be read: %w", err)
	}
	var recordedDigest []byte
	recordedRendering := ""
	// The guard is read once, and again before the report: a reuse its
	// state no longer backs is not reported (batch round 24, N1).
	verifySources := r.capturePatchWitness()
	guardState, guardSafe := r.patchReuseState()
	// The publication is read once: the digest, its rendering and the
	// identity adopted below come from the same capture, so a
	// publication that changes between reads cannot pair a show/2
	// digest with a show/3 label (batch round 26,
	// Patch10PublicationReadParity).
	published, err := r.publishedChangeSets()
	if err != nil {
		return nil, err
	}
	if len(specTrailers[spec]) > 0 {
		own := map[string][]string{spec: specTrailers[spec]}
		published = r.boundTrailerRecords(published, own)
		recorded := recordedTrailerPatches(published, own)
		reuse := len(recorded) > 0 && guardSafe
		// A show/2 set that renders differently is the index's warning.
		decisions := Collector{Repository: r}
		digests, renderingOf, pending := decisions.recordedPatchDecisions(trailerOrder, recorded, map[string]bool{spec: true}, reuse, r.noReuse())
		if len(pending) > 0 {
			digest, err := r.trailerPatchDigestWith(trailerOrder, spec, patchShowArgs)
			if err != nil {
				return nil, fmt.Errorf("spec %s: its change set could not be read to verify its recorded digest: %w", spec, err)
			}
			settled, unverified, mismatched := r.settlePendingSets(trailerOrder, pending, map[string][]byte{spec: digest})
			for s, record := range settled {
				digests[s], renderingOf[s] = record.digest, record.rendering
			}
			if paths := unverified[spec]; paths != nil {
				c.drift = append(c.drift, unverifiedBinaryEntry(spec, paths))
			}
			// The mismatch is the command's failure, not a warning no
			// one drains (batch round 34, Silent18).
			if why := mismatched[spec]; why != "" {
				return nil, fmt.Errorf("the trailer change set of %s: %s", spec, why)
			}
		}
		recordedDigest, recordedRendering = digests[spec], renderingOf[spec]
	}
	set, err := r.resolveChangeSet(spec, "", "", specTrailers[spec], recordedDigest, nil, nil)
	if err == nil && recordedDigest != nil && recordedRendering != "" {
		set.DiffRendering = recordedRendering
	}
	if err != nil && len(specTrailers[spec]) > 0 {
		return nil, fmt.Errorf("the trailer change set of %s could not be read: %w", spec, err)
	}
	if err == nil {
		// The same decision as the index's (recordedPatchDecisions): a
		// show/2 set keeps its identity and digest even where the guard
		// refuses reuse; a show/3 set the guard refuses is read fresh once and
		// settled against its recorded digest (batch round 33, Origin17;
		// batch round 23, R7Parity). Only the identity is taken: the material
		// digest and the rest stay the ones read now from HEAD (batch round
		// 14, N3).
		adopted := adoptPublishedIdentity(&set, published, spec, guardSafe)
		sets = withTrailerSet(sets, set, adopted, guardSafe)
	}
	if err := verifySources(); err != nil {
		return nil, &SourceChanged{Err: err}
	}
	if after, afterSafe := r.patchReuseState(); guardSafe && (!afterSafe || after != guardState) {
		return nil, fmt.Errorf("Git inputs changed during artifact collection: the attribute sources the patch reuse relied on changed; retry the operation")
	}
	return sets, nil
}

// withTrailerSet adds a spec's trailer set to its recorded ones. A recorded set
// with the same ordered commits, in a rendering this engine knows, is that
// change set: its recorded identity stands, as it does for index and check
// (batch review round 10, patch-rendering N2). The published index's set of the
// same commits is the same change set too: it is the one reported, ahead of a
// report-history entry of the same commits (batch round 14, N2).
func withTrailerSet(sets []ChangeSet, set ChangeSet, published, safe bool) []ChangeSet {
	same := func(existing ChangeSet) bool {
		return knownPatchRendering(existing.DiffRendering) && slices.Equal(existing.Commits, set.Commits)
	}
	if published {
		kept := []ChangeSet{set}
		for _, existing := range sets {
			if existing.ID != set.ID && !same(existing) {
				kept = append(kept, existing)
			}
		}
		return kept
	}
	for _, existing := range sets {
		if existing.ID == set.ID || safe && same(existing) {
			return sets
		}
	}
	return append(sets, set)
}
