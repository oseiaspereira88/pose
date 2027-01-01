package delivery

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// A single graph read owns its warnings. Concurrent commands, including
// those reading the same worktree, never share or drain another read's list.
type Collector struct {
	Repository
	// VerifySources fails once an attribute source outside the commits has
	// changed since the read. Nil before one was consulted.
	VerifySources func() error
	drift         []string
}

func (c *Collector) Warnings() []string {
	out := uniqueStrings(c.drift)
	sort.Strings(out)
	return out
}

// unverifiedBinaryEntry is the warning entry of a show/3 set kept without
// being verified; PatchDriftMessage words it.
func unverifiedBinaryEntry(spec string, paths []string) string {
	const shown = 5
	list := strings.Join(paths[:min(shown, len(paths))], ", ")
	if more := len(paths) - shown; more > 0 {
		list += fmt.Sprintf(", +%d", more)
	}
	return spec + "\x00\x00" + list
}

// PatchDriftMessage is the warning for one collected entry, in
// English and Portuguese: a show/2 set that renders differently now, or one
// that could not be rendered again, or a show/3 set that stands unverified
// because it changes binary files (unverifiedBinaryEntry).
func PatchDriftMessage(entry string) (string, string) {
	spec, reason, unreadable := strings.Cut(entry, "\x00")
	if paths, binary := strings.CutPrefix(reason, "\x00"); binary {
		return "spec " + spec + ": its show/3 change set changes binary files (" + paths + ") and its recorded digest was not reproduced here: it depends on the compression library of the machine that published it; its recorded digest and identity stand, unverified",
			"spec " + spec + ": o change set show/3 dela altera arquivos binários (" + paths + ") e o digest gravado não foi reproduzido aqui: ele depende da biblioteca de compressão da máquina que o publicou; o digest e a identidade gravados ficam, sem verificação"
	}
	if unreadable {
		return "spec " + spec + ": its show/2 change set could not be rendered again (" + reason + "); its recorded digest and identity stand, unverified",
			"spec " + spec + ": o change set show/2 dela não pôde ser renderizado de novo (" + reason + "); o digest e a identidade gravados ficam, sem verificação"
	}
	return "spec " + spec + ": its show/2 change set renders differently now (Git's abbreviation grew with the repository); its recorded digest and identity stand",
		"spec " + spec + ": o change set show/2 dela renderiza diferente agora (a abreviação do Git cresceu com o repositório); o digest e a identidade gravados ficam"
}

// Collection is what the delivery graph is built from.
type Collection struct {
	Specs      []SpecNode
	Claims     []ArtifactClaim
	ChangeSets []ChangeSet
	Tracked    []string
	Policy     ArtifactPolicy
	// Gaps says, by spec, why a part of its history could not be read; the
	// empty key is every spec. A later removal, which must judge every change
	// of a spec, reads them (review round 2 LR-R2-03).
	Gaps map[string]string
}

// Collect reads the declared and observed changes of the repository. It stops
// where a published identity could be lost, and records as a gap the history it
// could not read.
func (c *Collector) Collect() (Collection, error) {
	r := c.Repository
	catalogue, err := r.Host.Catalogue()
	policy, specs, claims := catalogue.Policy, catalogue.Specs, catalogue.Claims
	if err != nil {
		return Collection{}, err
	}
	// No object is read where this Git would fetch it into a partial clone
	// (batch review round 5, partial-origin-guard-coverage).
	if err := r.Host.RequireObjects(claims); err != nil {
		return Collection{}, err
	}
	gaps := map[string]string{}
	refsBefore, refsErr := r.output(8*1024*1024, "show-ref", "--head", "--dereference")
	tracked, err := r.TrackedPaths()
	if err != nil {
		tracked = []string{}
		gaps[""] = "the tracked paths could not be read: " + err.Error()
	}
	changeSetsMap := map[string]ChangeSet{}
	recordedSets, recordedGap := r.Host.RecordedChangeSets()
	if recordedGap != "" && gaps[""] == "" {
		gaps[""] = recordedGap
	}
	for _, recorded := range recordedSets {
		changeSetsMap[recorded.ID] = recorded
	}
	specTrailers, trailerOrder, err := r.TrailerCommits()
	if err != nil && gaps[""] == "" {
		gaps[""] = "the commits carrying POSE-Spec trailers could not be read: " + err.Error()
	}
	// A shallow repository may hide commits carrying a trailer, and nothing
	// read from it can show which (LR-R3-02).
	if out, err := r.output(4096, "rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(string(out)) != "false" {
		if gaps[""] == "" {
			gaps[""] = "the repository's history is shallow or its depth could not be read"
		}
	}
	wanted := map[string]bool{}
	for _, spec := range specs {
		wanted[spec.Slug] = len(specTrailers[spec.Slug]) > 0
	}
	// A spec whose ordered trailer commits are those of its change set in the
	// published index keeps that set's patch digest: commits are immutable, so
	// nothing of it is streamed again. Only specs with new commits are read
	// (spec pose-index-streamed-budget-follows-history; pose index and pose
	// check --no-reuse read every patch).
	// The reuse bypass is read once: a holder that starts or ends during
	// this collection cannot separate a digest from its rendering (batch
	// review round 10, N4).
	bypass := r.noReuse()
	published, publishedErr := r.publishedChangeSets()
	if publishedErr != nil {
		return Collection{}, fmt.Errorf("pose: %w", publishedErr)
	}
	recorded := recordedTrailerPatches(r.boundTrailerRecords(published, specTrailers), specTrailers)
	// The guard is read wherever a trailer set is published: a recorded
	// digest is reused only where it is safe, and a fresh digest read where
	// it is not is published without a rendering, so no later run reuses
	// bytes a local configuration shaped (batch round 30, Origin14).
	var guardState string
	safe := false
	if len(recorded) > 0 || len(trailerOrder) > 0 {
		c.VerifySources = r.capturePatchWitness()
		guardState, safe = r.patchReuseState()
	}
	// A published set keeps its digest and the rendering it was recorded
	// with; a show/2 set is never re-identified under a later one (ADR
	// patch-rendering-full-index). Where a fresh read could differ — a
	// promisor, attributes outside the commit — nothing is reused.
	recordedDigests, renderingOf, pendingSets := c.recordedPatchDecisions(trailerOrder, recorded, wanted, safe, bypass)
	// The path lists come first, as the sequential resolver reads them: a
	// spec whose list cannot be read fails before any of its patches is
	// streamed, so its patches never spend the allowance a later spec needs
	// (batch round 28, Round9PathFailurePatchCharge).
	trailerCommits := []string{}
	for _, spec := range specs {
		if wanted[spec.Slug] {
			trailerCommits = append(trailerCommits, specTrailers[spec.Slug]...)
		}
	}
	nameStatusOf := batchedCommitNameStatus(r.batchOutput, trailerCommits)
	pathFailures := map[string]error{}
	for _, spec := range specs {
		if !wanted[spec.Slug] {
			continue
		}
		for _, sha := range specTrailers[spec.Slug] {
			if err := r.pathListViable(sha, nameStatusOf); err != nil {
				pathFailures[spec.Slug] = err
				break
			}
		}
	}
	toRead := map[string]bool{}
	for spec, want := range wanted {
		toRead[spec] = want && recordedDigests[spec] == nil && pathFailures[spec] == nil
	}
	trailerPatchesRequested(toRead)
	patchDigests, patchFailures := r.trailerPatchDigests(trailerOrder, toRead)
	for spec, err := range pathFailures {
		patchFailures[spec] = err
	}
	// A pending set the shared pass leaves to the per-spec path, one
	// whose trailer a commit repeats, is rendered here on its own so its
	// origin is still settled before it resolves (batch round 35,
	// Identity19).
	for spec := range pendingSets {
		if !toRead[spec] || patchDigests[spec] != nil || patchFailures[spec] != nil {
			continue
		}
		if digest, err := r.trailerPatchDigestWith(trailerOrder, spec, patchShowArgs); err != nil {
			patchFailures[spec] = err
		} else {
			patchDigests[spec] = digest
		}
	}
	for spec := range pendingSets {
		if err := patchFailures[spec]; err != nil && pathFailures[spec] == nil {
			return Collection{}, fmt.Errorf("spec %s: %s patch stream failed: %w", spec, patchRenderingVersion, err)
		}
	}
	settled, unverified, mismatched := r.settlePendingSets(trailerOrder, pendingSets, patchDigests)
	for spec, record := range settled {
		recordedDigests[spec], renderingOf[spec] = record.digest, record.rendering
	}
	for spec, paths := range unverified {
		c.drift = append(c.drift, unverifiedBinaryEntry(spec, paths))
	}
	// A set no rendering verifies, and that holds no binary file to explain
	// it, stops the collection: it is never published under a fresh
	// identity, dropped as a gap, nor kept unverified, and the published
	// index is left as it was (batch round 34, Proof18).
	if len(mismatched) > 0 {
		var lines []string
		for spec, why := range mismatched {
			lines = append(lines, "spec "+spec+": "+why)
		}
		sort.Strings(lines)
		return Collection{}, fmt.Errorf("a published change set cannot be verified: %s; remove the attribute or configuration outside the commit that changes how Git renders it, then run again", strings.Join(lines, "; "))
	}
	for spec, digest := range recordedDigests {
		if wanted[spec] {
			patchDigests[spec] = digest
		}
	}
	revisionBatch := readIndexRevisions(r.batchOutput, specTrailers)
	for _, spec := range specs {
		if len(specTrailers[spec.Slug]) > 0 {
			if err := patchFailures[spec.Slug]; err != nil {
				gaps[spec.Slug] = "its trailer change set could not be read: " + err.Error()
				continue
			}
			if set, err := r.resolveChangeSet(spec.Slug, "", "", specTrailers[spec.Slug], patchDigests[spec.Slug], nameStatusOf, revisionBatch); err == nil {
				if version, ok := renderingOf[spec.Slug]; ok && recordedDigests[spec.Slug] != nil {
					set.DiffRendering = version
				} else if !safe {
					set.DiffRendering = ""
				}
				// A set kept unverified is never marked as read under a
				// safe guard, so every later run compares and warns again.
				if safe && knownPatchRendering(set.DiffRendering) && set.DiffRendering != patchRenderingLegacy && unverified[spec.Slug] == nil {
					set.DiffOrigin = guardedPatchOrigin
				}
				changeSetsMap[set.ID] = set
			} else {
				gaps[spec.Slug] = "its trailer change set could not be read: " + err.Error()
			}
		}
	}
	// The engine never fetches a missing object (GIT_NO_LAZY_FETCH): in a
	// partial clone, history the clone left out makes change sets unreadable,
	// and that is a stop with its remedy, not a silent gap (batch review
	// round 3 of pose-review-dispatch-materializes-sealed-gitlinks, F2).
	unread := 0
	for slug := range gaps {
		if slug != "" {
			unread++
		}
	}
	if unread > 0 && r.Host.PartialClone() {
		return Collection{}, fmt.Errorf("the repository is a partial clone and POSE never fetches a missing object: %d spec change set(s) could not be read; fetch the full history without the clone's filter (for example `git -c remote.origin.partialclonefilter= fetch --refetch origin`), or use a clone made without --filter, and run again", unread)
	}
	// Only root-bound sources can authorize a hit. Recheck their
	// fingerprint before publishing, including directory changes.
	if c.VerifySources != nil {
		if e := c.VerifySources(); e != nil {
			return Collection{}, e
		}
	}
	if safe {
		if after, afterSafe := r.patchReuseState(); !afterSafe || after != guardState {
			return Collection{}, fmt.Errorf("Git inputs changed during artifact collection: the attribute sources the patch reuse relied on changed; retry the operation")
		}
	}
	refsAfter, afterErr := r.output(8*1024*1024, "show-ref", "--head", "--dereference")
	if refsErr == nil && afterErr == nil && !bytes.Equal(refsBefore, refsAfter) {
		return Collection{}, fmt.Errorf("Git inputs changed during artifact collection: refs or HEAD moved; retry the operation")
	}
	if (refsErr != nil || afterErr != nil) && gaps[""] == "" {
		gaps[""] = "the repository refs or HEAD could not be bound to this artifact collection"
	}
	changeSets := make([]ChangeSet, 0, len(changeSetsMap))
	for _, set := range changeSetsMap {
		changeSets = append(changeSets, set)
	}
	sort.Slice(changeSets, func(i, j int) bool { return changeSets[i].ID < changeSets[j].ID })
	return Collection{Specs: specs, Claims: claims, ChangeSets: changeSets, Tracked: tracked, Policy: policy, Gaps: gaps}, nil
}
