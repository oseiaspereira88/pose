package release

import (
	"io/fs"
	"strings"
)

// Archive reads the files a cut froze in the working tree.
type Archive struct {
	Notes    func() ([]byte, error)
	Fragment func(name string) ([]byte, error)
	// List names the archive; a release with no fragments leaves no directory,
	// and answers none.
	List func() ([]fs.DirEntry, error)
}

// Gaps checks that the files a manifest freezes are as it froze them: the
// notes, every archived fragment, and nothing archived that it does not freeze.
// It is the check of a prepared cut that has no tag, and the second half of the
// check of a tagged one.
func (a Archive) Gaps(manifest *ReleaseManifest) []string {
	gaps := []string{}
	if notes, err := a.Notes(); err != nil {
		gaps = append(gaps, "canonical notes missing")
	} else if ReleaseDigest(string(notes)) != manifest.NotesDigest {
		gaps = append(gaps, "canonical notes digest mismatch")
	}
	frozen := map[string]bool{}
	for _, f := range manifest.Fragments {
		frozen[f.Path] = true
		raw, err := a.Fragment(f.Path)
		switch {
		case err != nil:
			gaps = append(gaps, "fragment "+f.Spec+" could not be read from the working tree: "+err.Error())
		case ReleaseDigest(string(raw)) != f.Digest:
			gaps = append(gaps, "fragment digest mismatch: "+f.Spec)
		}
	}
	entries, err := a.List()
	if err != nil {
		return append(gaps, "the archive of the working tree could not be listed: "+err.Error())
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") && entry.Name() != "README.md" && !frozen[entry.Name()] {
			gaps = append(gaps, "the working tree archives fragment "+entry.Name()+" that the manifest does not freeze")
		}
	}
	return gaps
}

// Candidate judges a cut that has no tag against the working tree.
type Candidate struct {
	Archive
	Policy    func() (ReleasePolicy, error)
	Changelog func() (ChangelogPolicy, error)
	// Fragments are the archived ones, held to the changelog policy.
	Fragments func(ChangelogPolicy) ([]ReleaseFragment, error)
	Render    func([]ReleaseFragment, ChangelogPolicy) string
	// Version is the evidence of the project's own version.
	Version func(ReleasePolicy) (map[string]string, error)
}

// Gaps judges the policy the cut was made under, the fragments, the notes as
// their rendering, the input digest, the changelog policy, the version file and
// the files it froze. Nothing here reads a tag.
func (c Candidate) Gaps(manifest *ReleaseManifest) (gaps, limits []string) {
	gaps = []string{}
	policy, perr := c.Policy()
	if perr != nil {
		gaps = append(gaps, perr.Error())
	} else if manifest.PolicyDigest != ReleaseDigest(policy) {
		gaps = append(gaps, "policy digest differs from prepared manifest")
	}
	changelog, clErr := c.Changelog()
	if clErr != nil {
		gaps = append(gaps, "the changelog policy cannot be used: "+clErr.Error())
	}
	archive, aerr := c.Fragments(changelog)
	if aerr != nil {
		gaps = append(gaps, aerr.Error())
	}
	notes, nerr := c.Notes()
	switch {
	case nerr != nil:
		gaps = append(gaps, "canonical notes missing")
	case ReleaseDigest(string(notes)) != manifest.NotesDigest:
		gaps = append(gaps, "canonical notes digest mismatch")
	case clErr == nil:
		if ok, limit := SameNotes(string(notes), c.Render(manifest.Fragments, changelog)); !ok {
			gaps = append(gaps, "the canonical notes are not the rendering of the fragments the manifest froze")
		} else if limit != "" {
			limits = append(limits, limit)
		}
	}
	if len(archive) != len(manifest.Fragments) {
		gaps = append(gaps, "archived fragment count differs from manifest")
	}
	bySpec := map[string]string{}
	for _, f := range archive {
		bySpec[f.Spec] = f.Digest
	}
	for _, f := range manifest.Fragments {
		if bySpec[f.Spec] != f.Digest {
			gaps = append(gaps, "fragment digest mismatch: "+f.Spec)
		}
	}
	if aerr == nil && perr == nil && clErr == nil {
		rebuilt := NewReleaseManifest(manifest.Version, manifest.PreviousVersion, manifest.PreparedAt, archive, policy, "", manifest.VersionEvidence)
		if SelectionDigest(rebuilt.ReleaseInputDigest, manifest.Selection) != manifest.ReleaseInputDigest {
			gaps = append(gaps, "release input digest mismatch")
		}
	}
	if perr == nil {
		recorded := manifest.VersionEvidence
		if evidence, err := c.Version(policy); err != nil {
			gaps = append(gaps, "version evidence could not be read: "+err.Error())
		} else {
			if evidence["value"] != manifest.Version || evidence["value"] != recorded["value"] {
				gaps = append(gaps, "the project's version file says "+evidence["value"]+", the manifest recorded "+recorded["value"])
			}
			if evidence["source"] != recorded["source"] || evidence["kind"] != recorded["kind"] {
				gaps = append(gaps, "the version evidence of the manifest names "+recorded["source"]+" ("+recorded["kind"]+"), the release policy names "+evidence["source"]+" ("+evidence["kind"]+")")
			}
		}
	}
	return append(gaps, c.Archive.Gaps(manifest)...), limits
}

// registryCompatibilityHeading opens the one block the renderer derives from the contract registry
// of the engine that renders: it is always the first block after the title, and it always begins
// with this sentence. A fragment category that happens to be named "compatibility" renders bullets
// under the same heading, so the heading alone does not identify the registry block.
const registryCompatibilityHeading = "## Compatibility\n\nThis release introduces "

// notesWithoutRegistryBlock drops the registry-derived compatibility block that follows the title
// of release notes, and nothing else: an engine newer than the one that cut a release renders it
// differently, and it is not part of what the fragments freeze. Every other byte, including a
// fragment section with the same heading, stays.
func notesWithoutRegistryBlock(notes string) string {
	title, rest, ok := strings.Cut(notes, "\n\n")
	if !ok || !strings.HasPrefix(rest, registryCompatibilityHeading) {
		return notes
	}
	if end := strings.Index(rest, "\n## "); end >= 0 {
		return title + "\n\n" + rest[end+1:]
	}
	return title + "\n\n"
}

// SameNotes reports whether notes are rendered, and, when they differ only in the contract-registry
// section, that the difference is a limit and not a contradiction.
func SameNotes(notes, rendered string) (ok bool, limit string) {
	if notes == rendered {
		return true, ""
	}
	if notesWithoutRegistryBlock(notes) == notesWithoutRegistryBlock(rendered) {
		return true, "the compatibility section of the notes was not re-derived: it depends on the contract registry of the engine that cut the release"
	}
	return false, ""
}
