package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
)

// patchRenderingConfig pins every option that changes how git show renders a
// patch to Git's default, so a patch digest depends on the commits alone and
// a digest recorded under one configuration can be reused under another
// (spec pose-index-streamed-budget-follows-history, batch review F2).
var patchRenderingConfig = []string{
	"-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false", "-c", "diff.relative=false",
	"-c", "diff.srcPrefix=a/", "-c", "diff.dstPrefix=b/", "-c", "diff.algorithm=myers",
	"-c", "diff.indentHeuristic=true", "-c", "diff.suppressBlankEmpty=false", "-c", "diff.context=3",
	"-c", "diff.interHunkContext=0", "-c", "core.quotePath=true",
	"-c", "diff.renames=true", "-c", "diff.renameLimit=1000", "-c", "color.diff=false", "-c", "diff.colorMoved=no",
	"-c", "diff.statNameWidth=0",
	// Git's defaults again, for what a configuration can still change: the
	// root commit's patch, the abbreviation of index lines, the path order
	// and how gitlinks render (batch review round 3, ISB-1).
	"-c", "log.showRoot=true", "-c", "diff.orderFile=" + os.DevNull,
	"-c", "diff.ignoreSubmodules=none", "-c", "diff.submodule=short",
	// A binary patch is deflated at the level core.compression or
	// core.loosecompression sets; Git's default is the fastest level, which
	// a command-line core.loosecompression restores over either (batch
	// round 31, Compression15).
	"-c", "core.loosecompression=1",
}

// patchRenderingVersion names patchShowArgs: a published digest is reused
// only when it was rendered a known way, and a change to the arguments takes
// a new version (batch review round 3, ISB-2). show/3 writes full object
// names in index lines (--full-index): show/2's core.abbrev=auto grows the
// abbreviation with the repository, so the same commit rendered differently
// over time (ADR patch-rendering-full-index). show/4 leaves out --binary: a
// binary change is its two full blob names, not its compressed content, whose
// bytes depend on the machine's compression library (ADR
// binary-patches-named-by-blob). A patch of text alone has the same bytes in
// show/3 and show/4.
const patchRenderingVersion = "show/4"

// patchRenderingCompressed is the rendering of digests published before
// show/4; a set recorded with it keeps it, and is never re-identified.
const patchRenderingCompressed = "show/3"

// patchRenderingLegacy is the rendering of digests published before show/3;
// they are kept as recorded, never rendered again by ordinary reuse.
const patchRenderingLegacy = "show/2"

// patchShowArgs is git show of a patch under the current rendering.
func patchShowArgs(rest ...string) []string {
	return patchShowArgsFor(patchRenderingVersion, rest...)
}

// patchShowArgsFor is git show of a patch under rendering version.
func patchShowArgsFor(version string, rest ...string) []string {
	args := append([]string{}, patchRenderingConfig...)
	show := []string{"show"}
	if version != patchRenderingVersion {
		show = append(show, "--binary")
	} else {
		show = append(show, "--patch")
	}
	show = append(show, "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--submodule=short")
	if version == patchRenderingLegacy {
		args = append(args, "-c", "core.abbrev=auto")
	} else {
		show = append(show, "--full-index")
	}
	args = append(args, show...)
	return append(args, rest...)
}

// patchShowArgsCompressed is git show of a patch under show/3.
func patchShowArgsCompressed(rest ...string) []string {
	return patchShowArgsFor(patchRenderingCompressed, rest...)
}

// patchShowArgsBeforeThePin is show/3 as it ran before the compression pin
// (batch round 31, Compression15): at the repository's own compression.
func patchShowArgsBeforeThePin(rest ...string) []string {
	args := patchShowArgsFor(patchRenderingCompressed, rest...)
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" && i+1 < len(args) && args[i+1] == "core.loosecompression=1" {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// knownPatchRendering reports a rendering this engine can reuse and verify.
func knownPatchRendering(version string) bool {
	return version == patchRenderingVersion || version == patchRenderingCompressed || version == patchRenderingLegacy
}

// diffRenderingOf is the rendering a change set's digest was computed with:
// a trailer set's digest is the patch stream of patchShowArgs.
func diffRenderingOf(trailerCommits []string) string {
	if len(trailerCommits) > 0 {
		return patchRenderingVersion
	}
	return ""
}

// trailerPatchDigests streams the patch of each attributed commit once, in
// log order, into the digest of every spec that holds it, so a commit carrying
// several specs' trailers is read once instead of once per spec (spec
// pose-index-streams-each-commit-once). Each spec's digest is the SHA-256 of
// its commits' patches concatenated in its own order, exactly as resolving
// its change set alone computes it. A spec naming the same commit twice is
// left to that per-spec path, since one stream cannot feed it twice in order.
// A failed read fails every spec that holds the commit.
func (r Repository) trailerPatchDigests(order []SpecTrailerLogEntry, wanted map[string]bool) (map[string][]byte, map[string]error) {
	repeated := map[string]bool{}
	for _, entry := range order {
		seen := map[string]bool{}
		for _, spec := range entry.Specs {
			if seen[spec] {
				repeated[spec] = true
			}
			seen[spec] = true
		}
	}
	// A spec whose ordered commit list was digested before is taken from the
	// local cache (digest_cache.go); only the others are read.
	digests := map[string][]byte{}
	// In a partial clone a historical blob can be missing while the commit
	// and tree reads still succeed; only the fresh patch read finds that
	// gap, so nothing is reused there (batch review round 7, N1).
	// Nor in a shallow repository, whose boundary changes how a commit
	// renders, nor where attributes outside the commit can change the
	// rendering (batch review round 8, N1, N2).
	reuse := r.Host.Digests != nil && r.patchReuseIsSafe()
	var cache trailerPatchDigestCache
	listOf := map[string][]string{}
	if reuse {
		cache = r.loadTrailerPatchDigestCache(trailerPatchDigestContext())
		for _, entry := range order {
			seen := map[string]bool{}
			for _, spec := range entry.Specs {
				if !seen[spec] && wanted[spec] && !repeated[spec] {
					seen[spec] = true
					listOf[spec] = append(listOf[spec], entry.SHA)
				}
			}
		}
		for spec, commits := range listOf {
			if cached, ok := cache.Digests[trailerPatchDigestKey(commits)]; ok {
				if raw, err := hex.DecodeString(cached); err == nil && len(raw) == sha256.Size {
					digests[spec] = raw
				}
			}
		}
		if len(digests) > 0 {
			narrowed := map[string]bool{}
			for spec, want := range wanted {
				narrowed[spec] = want && digests[spec] == nil
			}
			wanted = narrowed
		}
	}
	hashes, failed := map[string]hash.Hash{}, map[string]error{}
	stream := r.stream
	batchStream := r.streamBatch
	// Read the patches a chunk of commits at a time; a commit the chunk did
	// not give back is streamed on its own below, as before (spec
	// pose-index-batches-trailer-commit-reads).
	needed := []string{}
	for _, entry := range order {
		for _, spec := range entry.Specs {
			if wanted[spec] && !repeated[spec] {
				needed = append(needed, entry.SHA)
				break
			}
		}
	}
	// One chunk's patches are held at a time: the commits are read in log
	// order, each chunk is hashed as it is used and released before the
	// next is read (batch review F6).
	chunks := batchedChunks(uniqueStrings(needed))
	patches := map[string][]byte{}
	wasted := int64(0)
	specsOf := map[string][]string{}
	for _, entry := range order {
		specsOf[entry.SHA] = append(specsOf[entry.SHA], entry.Specs...)
	}
	// A commit is prefetched only while one of its specs still needs it: a
	// spec whose patch already failed is not read further (batch review
	// round 9, N1).
	live := func(sha string) bool {
		for _, spec := range specsOf[sha] {
			if wanted[spec] && !repeated[spec] && failed[spec] == nil {
				return true
			}
		}
		return false
	}
	consume := func(batch []string) {
		for _, sha := range batch {
			writers, specs := []io.Writer{}, []string{}
			seen := map[string]bool{}
			for _, spec := range specsOf[sha] {
				if seen[spec] || !wanted[spec] || repeated[spec] || failed[spec] != nil {
					continue
				}
				seen[spec] = true
				if hashes[spec] == nil {
					hashes[spec] = sha256.New()
				}
				writers, specs = append(writers, hashes[spec]), append(specs, spec)
			}
			if len(writers) == 0 {
				continue
			}
			if patch, ok := patches[sha]; ok {
				delete(patches, sha)
				if batchedPatchUsable(len(patch)) {
					_, _ = io.MultiWriter(writers...).Write(patch)
					continue
				}
				// A patch past the per-commit bound is read again on its own;
				// the batched copy was streamed for nothing.
				wasted += int64(len(patch))
			}
			if err := stream(trailerPatchStreamLimit, io.MultiWriter(writers...), patchShowArgs("--format=", sha, "--")...); err != nil {
				for _, spec := range specs {
					failed[spec] = err
				}
			}
		}

		discardBatchedPatches(patches, &wasted)
	}
	for _, chunk := range chunks {
		walkPatchBatches(batchStream, chunk, patches, &wasted, live, consume)
	}
	added := false
	for spec, h := range hashes {
		if failed[spec] == nil {
			digests[spec] = h.Sum(nil)
			if reuse && len(listOf[spec]) > 0 {
				added = true
			}
		}
	}
	if added {
		// Only the current lists are kept: an older list of a spec is never
		// asked again, so the cache holds one entry per spec (batch review
		// F4).
		kept := map[string]string{}
		for spec, commits := range listOf {
			if digest := digests[spec]; digest != nil {
				kept[trailerPatchDigestKey(commits)] = hex.EncodeToString(digest)
			}
		}
		cache.Digests = kept
		r.saveTrailerPatchDigestCache(cache)
	}
	return digests, failed
}

// sharedRenderingStreamed is a test seam called for each commit the shared
// pass streams.
var sharedRenderingStreamed func(sha string)

// Render each commit once. A repeated trailer needs another whole copy
// of the patch in the digest (ABAB, never AABB), even for multi-write patches.
func (r Repository) trailerPatchDigestsSharedWith(order []SpecTrailerLogEntry, wanted map[string]bool, args func(rest ...string) []string) (map[string][]byte, map[string]error) {
	return r.compareTrailerPatches(order, wanted, args, nil)
}

// Legacy comparisons keep the published identity even after a failed
// stream. Visit all subsequent commits so the operator sees every gap.
func (r Repository) compareTrailerPatches(order []SpecTrailerLogEntry, wanted map[string]bool, args func(rest ...string) []string, onFailure func(spec, sha string, err error)) (map[string][]byte, map[string]error) {
	stream := r.stream
	hashes, failed := map[string]hash.Hash{}, map[string]error{}
	for _, entry := range order {
		counts := map[string]int{}
		var writers []io.Writer
		var repeated bool
		for _, spec := range entry.Specs {
			if !wanted[spec] || (onFailure == nil && failed[spec] != nil) {
				continue
			}
			counts[spec]++
			if counts[spec] > 1 {
				repeated = true
				continue
			}
			if hashes[spec] == nil {
				hashes[spec] = sha256.New()
			}
			writers = append(writers, hashes[spec])
		}
		if len(writers) == 0 {
			continue
		}
		if sharedRenderingStreamed != nil {
			sharedRenderingStreamed(entry.SHA)
		}
		show := args("--format=", entry.SHA, "--")
		var err error
		if repeated {
			err = streamRepeatedPatch(stream, show, writers, counts, hashes)
		} else {
			err = stream(trailerPatchStreamLimit, io.MultiWriter(writers...), show...)
		}
		if err != nil {
			for spec := range counts {
				failed[spec] = err
				if onFailure != nil {
					onFailure(spec, entry.SHA, err)
				}
			}
		}
	}
	digests := map[string][]byte{}
	for spec, h := range hashes {
		if failed[spec] == nil {
			digests[spec] = h.Sum(nil)
		}
	}
	return digests, failed
}

// Only duplicate trailers need scratch space. Keep at most one bounded
// patch in a private temporary file and replay it without another Git read.
func streamRepeatedPatch(stream gitStream, show []string, writers []io.Writer, counts map[string]int, hashes map[string]hash.Hash) (err error) {
	f, err := os.CreateTemp("", "pose-patch-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close(), os.Remove(f.Name())) }()
	if err := stream(trailerPatchStreamLimit, io.MultiWriter(append(writers, f)...), show...); err != nil {
		return err
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	for spec, count := range counts {
		for i := 1; i < count; i++ {
			if _, err := io.CopyN(hashes[spec], io.NewSectionReader(f, 0, size), size); err != nil {
				return err
			}
		}
	}
	return nil
}

// legacyTrailerPatchDigest renders spec's trailer commits again under show/2,
// one commit at a time in log order, as the digest was first computed.
func (r Repository) legacyTrailerPatchDigest(order []SpecTrailerLogEntry, spec string) ([]byte, error) {
	return r.trailerPatchDigestWith(order, spec, func(rest ...string) []string {
		return patchShowArgsFor(patchRenderingLegacy, rest...)
	})
}

// trailerPatchDigestWith renders spec's trailer commits with args, one
// commit at a time in log order.
func (r Repository) trailerPatchDigestWith(order []SpecTrailerLogEntry, spec string, args func(rest ...string) []string) ([]byte, error) {
	stream := r.stream
	h := sha256.New()
	// A commit whose message repeats the spec's trailer is streamed once per
	// repetition, as resolving the change set alone streams each element of
	// its list (batch round 27, N11DuplicateTrailers).
	for _, entry := range order {
		for _, s := range entry.Specs {
			if s == spec {
				if err := stream(trailerPatchStreamLimit, h, args("--format=", entry.SHA, "--")...); err != nil {
					return nil, err
				}
			}
		}
	}
	return h.Sum(nil), nil
}
