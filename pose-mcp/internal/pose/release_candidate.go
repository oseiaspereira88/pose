package pose

import (
	"fmt"
	"path/filepath"

	relcap "github.com/harne8/pose-mcp/internal/release"
)

// Spec pose-release-manifest-tag-integrity: a candidate (a cut that has no tag yet) is judged by
// one function, shared by `pose release check`, `pose release status` and the structural checker,
// so none of them can call sound what another refuses.

// EngineReleaseBase is the running engine's release base, set by the binary from internal/version
// (this package does not import it). It is the version evidence inside the engine repository.
var EngineReleaseBase = ""

// ReleaseVersionEvidence selects the authoritative version a cut is compared with: the file the
// policy declares, or, only inside the engine repository, the compiled engine version.
func ReleaseVersionEvidence(root string, policy ReleasePolicy) (map[string]string, error) {
	return ReleaseVersionEvidenceIn(NativeFiles(), root, policy)
}

func ReleaseVersionEvidenceIn(files Files, root string, policy ReleasePolicy) (map[string]string, error) {
	if policy.VersionSource != nil {
		value, err := ReadReleaseVersionSourceIn(files, root, *policy.VersionSource)
		if err != nil {
			return nil, err
		}
		return map[string]string{"source": filepath.ToSlash(filepath.Clean(policy.VersionSource.Path)), "kind": policy.VersionSource.Kind, "value": value}, nil
	}
	if !ProjectHasEngineVersionFileIn(files, root) {
		return nil, fmt.Errorf("release policy declares no version_source: the engine version is authoritative only inside the engine repository; set version_source in .pose/policy/release.json to the file that holds this project's version")
	}
	return map[string]string{"source": EngineVersionFile, "value": "v" + EngineReleaseBase}, nil
}

// LoadChangelogPolicyStrict reads the changelog policy for a judgment: no file is the defaults, a
// file that cannot be read or decoded, or of a schema this engine does not read, is an error.
func LoadChangelogPolicyStrict(root string) (ChangelogPolicy, error) {
	return LoadChangelogPolicyStrictIn(NativeFiles(), root)
}

func LoadChangelogPolicyStrictIn(files Files, root string) (ChangelogPolicy, error) {
	path := InstancePath(root, "policy/changelog.json")
	absent, absentErr := ProvenAbsentIn(files, path)
	if absentErr != nil {
		return ChangelogPolicy{}, absentErr
	}
	if absent {
		return LoadChangelogPolicyIn(files, root), nil
	}
	raw, err := files.ReadFile(path)
	if err != nil {
		return ChangelogPolicy{}, err
	}
	return ParseChangelogPolicy(raw)
}

func ParseChangelogPolicy(raw []byte) (ChangelogPolicy, error) {
	return relcap.ParseChangelogPolicy(raw)
}

// NotesAreTheRendering compares notes with the rendering of the fragments under the changelog policy.
func NotesAreTheRendering(notes, version string, fragments []ReleaseFragment, policy ChangelogPolicy) (ok bool, limit string) {
	return relcap.SameNotes(notes, RenderReleaseNotes(version, fragments, policy))
}

// ReleaseCandidateGaps judges a cut that has no tag against the working tree: the policy it was cut
// under, the fragments, the notes as their rendering, the input digest, the changelog policy and
// the version file, and the files it froze. Nothing here reads a tag.
func ReleaseCandidateGaps(root, target string, manifest *ReleaseManifest) (gaps, limits []string) {
	return ReleaseCandidateGapsIn(NativeFiles(), root, target, manifest)
}

func ReleaseCandidateGapsIn(files Files, root, target string, manifest *ReleaseManifest) (gaps, limits []string) {
	return relcap.Candidate{
		Archive:   releaseArchiveIn(files, root, target),
		Policy:    func() (ReleasePolicy, error) { return LoadReleasePolicyIn(files, root) },
		Changelog: func() (ChangelogPolicy, error) { return LoadChangelogPolicyStrictIn(files, root) },
		Fragments: func(policy ChangelogPolicy) ([]ReleaseFragment, error) {
			return LoadReleaseFragmentsIn(files, filepath.Join(InstancePath(root, "changelogs"), target), policy)
		},
		Render: func(fragments []ReleaseFragment, policy ChangelogPolicy) string {
			return RenderReleaseNotes(manifest.Version, fragments, policy)
		},
		Version: func(policy ReleasePolicy) (map[string]string, error) {
			return ReleaseVersionEvidenceIn(files, root, policy)
		},
	}.Gaps(manifest)
}

// ReleaseCandidateSuperseded says whether a cut that has no tag was passed by the project: the
// project's version file names a version with greater precedence than the cut's. Such a cut cannot
// be tagged any more (the version file is not the cut's version), so judging its inputs against
// today's policy and fragments says nothing about a release that can still happen.
func ReleaseCandidateSuperseded(root string, manifest *ReleaseManifest) bool {
	return ReleaseCandidateSupersededIn(NativeFiles(), root, manifest)
}

func ReleaseCandidateSupersededIn(files Files, root string, manifest *ReleaseManifest) bool {
	policy, err := LoadReleasePolicyIn(files, root)
	if err != nil {
		return false
	}
	evidence, err := ReleaseVersionEvidenceIn(files, root, policy)
	if err != nil {
		return false
	}
	return ValidateReleaseVersion(evidence["value"]) == nil && CompareReleasePrecedence(evidence["value"], manifest.Version) > 0
}
