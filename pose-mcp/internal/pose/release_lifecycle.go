package pose

import (
	relcap "github.com/harne8/pose-mcp/internal/release"

	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"sort"
	"strings"
	"time"
)

type ReleasePolicy struct {
	EvidenceContract int    `json:"evidence_contract,omitempty"`
	PublisherKey     string `json:"publisher_key,omitempty"`
	VerifierKey      string `json:"verifier_key,omitempty"`
	VerifierProvider string `json:"verifier_provider,omitempty"`
	SchemaVersion    int    `json:"schema_version"`
	AdoptedAt        string `json:"adopted_at"`
	TagPattern       string `json:"tag_pattern"`
	AllowEmpty       bool   `json:"allow_empty"`
	LegacyCutoff     string `json:"legacy_cutoff"`
	Provider         string `json:"provider"`
	Repository       string `json:"repository"`
	RequireVerify    bool   `json:"require_verification"`
	// VersionSource names the project file that holds the project's own version.
	// It is a pointer with omitempty so a policy that leaves it unset serializes,
	// and therefore digests, exactly as it did before the field existed.
	VersionSource *ReleaseVersionSource `json:"version_source,omitempty"`
}

type ReleaseFragment = relcap.ReleaseFragment
type ReleaseManifest struct {
	Selection          *ReleaseSelection `json:"selection,omitempty"`
	SchemaVersion      int               `json:"schema_version"`
	Version            string            `json:"version"`
	PreviousVersion    string            `json:"previous_version,omitempty"`
	PreparedAt         string            `json:"prepared_at"`
	Specs              []string          `json:"specs"`
	Categories         map[string]int    `json:"categories"`
	Fragments          []ReleaseFragment `json:"fragments"`
	Breaking           bool              `json:"breaking"`
	NotesDigest        string            `json:"notes_digest"`
	ReleaseInputDigest string            `json:"release_input_digest"`
	PolicyDigest       string            `json:"policy_digest"`
	VersionEvidence    map[string]string `json:"version_evidence"`
}

type ReleaseEvidence struct {
	Supersedes    string            `json:"supersedes,omitempty"`
	Signature     string            `json:"signature,omitempty"`
	Methods       map[string]string `json:"methods,omitempty"`
	Platforms     map[string]string `json:"platforms,omitempty"`
	SchemaVersion int               `json:"schema_version"`
	Provider      string            `json:"provider"`
	Repository    string            `json:"repository"`
	Version       string            `json:"version"`
	Tag           string            `json:"tag"`
	Commit        string            `json:"commit"`
	PublishedAt   string            `json:"published_at"`
	URL           string            `json:"url"`
	WorkflowRun   string            `json:"workflow_run,omitempty"`
	Assets        map[string]string `json:"assets,omitempty"`
	Publication   string            `json:"publication_digest,omitempty"`
}

type ReleaseEvent struct {
	SchemaVersion  int             `json:"schema_version"`
	Version        string          `json:"version"`
	State          string          `json:"state"`
	RecordedAt     string          `json:"recorded_at"`
	Evidence       ReleaseEvidence `json:"evidence"`
	EvidenceDigest string          `json:"evidence_digest"`
}

type ReleaseProjection struct {
	Assurance ReleaseAssurance `json:"assurance"`
	Version   string           `json:"version"`
	State     string           `json:"state"`
	Manifest  *ReleaseManifest `json:"manifest,omitempty"`
	Events    []ReleaseEvent   `json:"events"`
	Gaps      []string         `json:"gaps"`
	// Snapshot is what the tree of the release's tag says, read from the tag and not from
	// the working tree. It is absent while the release has no tag.
	Snapshot *ReleaseSnapshot `json:"snapshot,omitempty"`
}

type ReleaseStatus struct {
	Recovery []OperationResult   `json:"recovery,omitempty"`
	Pending  []ReleaseFragment   `json:"pending"`
	Releases []ReleaseProjection `json:"releases"`
}

func ValidateReleaseVersion(version string) error { return relcap.ValidateReleaseVersion(version) }

func ReleaseDigest(value any) string { return relcap.ReleaseDigest(value) }

// ErrReleasePolicyMissing marks a release policy proven not to be there, as opposed to one that
// could not be read.
var ErrReleasePolicyMissing = errors.New("release policy missing")

func LoadReleasePolicy(root string) (ReleasePolicy, error) {
	return LoadReleasePolicyIn(NativeFiles(), root)
}

func LoadReleasePolicyIn(files Files, root string) (ReleasePolicy, error) {
	var policy ReleasePolicy
	primary := InstancePath(root, "policy/release.json")
	absent, absentErr := ProvenAbsentIn(files, primary)
	if absentErr != nil {
		return policy, fmt.Errorf("release policy could not be read: %w", absentErr)
	}
	path := primary
	if absent {
		// The legacy place is read only when the current one is proven not to be there.
		path = InstancePath(root, "release-policy.json")
		legacyAbsent, legacyErr := ProvenAbsentIn(files, path)
		if legacyErr != nil {
			return policy, fmt.Errorf("release policy could not be read: %w", legacyErr)
		}
		if legacyAbsent {
			return policy, fmt.Errorf("%w: create .pose/policy/release.json", ErrReleasePolicyMissing)
		}
	}
	raw, err := files.ReadFile(path)
	if err != nil {
		return policy, fmt.Errorf("release policy could not be read: %w", err)
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		return policy, fmt.Errorf("invalid release policy: %w", err)
	}
	if policy.SchemaVersion != 1 {
		return policy, fmt.Errorf("invalid release policy: schema_version must be 1")
	}
	if err := ValidateReleasePolicy(policy); err != nil {
		return policy, err
	}
	return policy, nil
}

// ValidateReleasePolicy checks a release policy without touching the file system, so the policy
// a cut was made under can be held to the contract it was written for.
func ValidateReleasePolicy(policy ReleasePolicy) error {
	if err := validateEvidencePolicy(policy); err != nil {
		return err
	}
	if policy.SchemaVersion != 1 {
		return fmt.Errorf("invalid release policy: schema_version must be 1")
	}
	if policy.AdoptedAt != "" && (policy.Provider == "" || policy.Repository == "") {
		return fmt.Errorf("invalid release policy: provider and repository are required once adopted")
	}
	if policy.VersionSource != nil {
		if err := policy.VersionSource.Validate(); err != nil {
			return fmt.Errorf("invalid release policy: version_source: %w", err)
		}
	}
	if policy.LegacyCutoff != "" {
		// A cutoff that is not a version orders after every version: it would hide every tag.
		if err := ValidateReleaseVersion(policy.LegacyCutoff); err != nil {
			return fmt.Errorf("invalid release policy: legacy_cutoff: %w", err)
		}
	}
	return nil
}

func LoadReleaseFragments(dir string, policy ChangelogPolicy) ([]ReleaseFragment, error) {
	return LoadReleaseFragmentsIn(NativeFiles(), dir, policy)
}

func LoadReleaseFragmentsIn(files Files, dir string, policy ChangelogPolicy) ([]ReleaseFragment, error) {
	return loadReleaseFragments(files, dir, policy, false)
}

// LoadArchivedFragmentIdentities reads the fragments of a release that was cut, for what they are
// (a spec each, once) and not for the categories the project allows today: the categories of a cut
// are the ones its own policy held, and a later change of the policy does not change the cut.
func LoadArchivedFragmentIdentities(dir string) ([]ReleaseFragment, error) {
	return LoadArchivedFragmentIdentitiesIn(NativeFiles(), dir)
}

func LoadArchivedFragmentIdentitiesIn(files Files, dir string) ([]ReleaseFragment, error) {
	return loadReleaseFragments(files, dir, ChangelogPolicy{}, true)
}

func loadReleaseFragments(files Files, dir string, policy ChangelogPolicy, anyCategory bool) ([]ReleaseFragment, error) {
	entries, err := files.ReadDir(dir)
	if err != nil {
		if absent, absentErr := ProvenAbsentIn(files, dir); absentErr == nil && absent {
			return []ReleaseFragment{}, nil
		} else if absentErr != nil {
			return nil, absentErr
		}
		return nil, err
	}
	fragments := []ReleaseFragment{}
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "README.md" || entry.Name() == ".gitkeep" {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("release fragment %s must not be a symlink", entry.Name())
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := files.ReadFile(path)
		if err != nil {
			return nil, err
		}
		fm, body := SplitFrontmatter(string(raw))
		body = strings.TrimSpace(stripHTMLComments(body))
		spec, category := strings.TrimSpace(fm["spec"]), strings.TrimSpace(fm["category"])
		// Name the defect and the path: "malformed" alone left an operator
		// guessing which of three fields was wrong, in a file the message did
		// not locate.
		var problems []string
		if spec == "" {
			problems = append(problems, "missing `spec:` in frontmatter")
		}
		if !anyCategory && !policy.ValidCategories()[category] {
			if category == "" {
				problems = append(problems, "missing `category:` ("+policy.CategoryList()+")")
			} else {
				problems = append(problems, fmt.Sprintf("invalid `category: %s` (want %s)", category, policy.CategoryList()))
			}
		}
		if body == "" {
			problems = append(problems, "empty body below the frontmatter")
		}
		if len(problems) > 0 {
			return nil, fmt.Errorf("malformed release fragment %s: %s", path, strings.Join(problems, "; "))
		}
		if seen[spec] {
			return nil, fmt.Errorf("duplicate release fragment for spec %s", spec)
		}
		seen[spec] = true
		fragments = append(fragments, ReleaseFragment{Spec: spec, Category: category, Breaking: fm["breaking"] == "true", Refs: fm["refs"], Body: body, Path: entry.Name(), Digest: ReleaseDigest(string(raw))})
	}
	sort.Slice(fragments, func(i, j int) bool { return fragments[i].Spec < fragments[j].Spec })
	return fragments, nil
}

func RenderReleaseNotes(version string, fragments []ReleaseFragment, policy ChangelogPolicy) string {
	var contracts []relcap.Contract
	for _, c := range ContractsIntroducedIn(version) {
		contracts = append(contracts, relcap.Contract{ID: c.ID, Summary: c.Summary, LegacyField: c.LegacyField, TopLevel: c.AdoptionAddsATopLevelKey()})
	}
	return relcap.RenderReleaseNotes(version, fragments, policy, contracts, StrictPolicyDecoderDroppedIn)

}

func LoadReleaseManifest(root, version string) (*ReleaseManifest, error) {
	return LoadReleaseManifestIn(NativeFiles(), root, version)
}

func LoadReleaseManifestIn(files Files, root, version string) (*ReleaseManifest, error) {
	if err := ValidateReleaseVersion(version); err != nil {
		return nil, err
	}
	raw, err := files.ReadFile(filepath.Join(InstancePath(root, "releases"), version, "manifest.json"))
	if err != nil {
		return nil, err
	}
	manifest, issues := ValidateReleaseManifestBytes(raw, version)
	if len(issues) > 0 {
		parts := make([]string, 0, len(issues))
		for _, issue := range issues {
			parts = append(parts, issue.String())
		}
		return nil, fmt.Errorf("pose: release manifest of %s is not valid: %s", version, strings.Join(parts, "; "))
	}
	return manifest, nil
}

func LoadReleaseEvents(root, version string) ([]ReleaseEvent, error) {
	return LoadReleaseEventsIn(NativeFiles(), root, version)
}

func LoadReleaseEventsIn(files Files, root, version string) ([]ReleaseEvent, error) {
	path := filepath.Join(InstancePath(root, "releases"), version, "events.jsonl")
	raw, err := files.ReadFile(path)
	if err != nil {
		if absent, absentErr := ProvenAbsentIn(files, path); absentErr == nil && absent {
			return []ReleaseEvent{}, nil
		} else if absentErr != nil {
			return nil, absentErr
		}
		return nil, err
	}
	return decodeReleaseJournal(path, raw)
}

// Sound reports a release whose record can be relied on as evidence: no gap in its events or in
// what the tag holds, and, once it has a tag, a snapshot that is intact. A state an event
// claimed on top of a snapshot that is not intact is a claim, not evidence.
func (p ReleaseProjection) Sound() bool {
	if len(p.Gaps) > 0 {
		return false
	}
	if p.Snapshot != nil && !p.Snapshot.Intact() {
		return false
	}
	switch p.State {
	case "tagged", "published", "verified", "yanked":
		return p.Snapshot != nil
	}
	return true
}

func (s Store) GetReleaseStatus(version string) (*ReleaseStatus, error) {
	if version != "" {
		if err := ValidateReleaseVersion(version); err != nil {
			return nil, err
		}
	}
	tags, err := captureReleaseTagBindings(s.fsys(), s.Root, "release")
	if err != nil {
		return nil, err
	}
	return getReleaseStatusWithTagBindings(s.Root, s.fsys(), s.freezeRelease, version, tags)
}

func getReleaseStatusWithTagBindings(projectRoot string, sourceFS Files, freeze releaseFreezer, version string, tags map[string]releaseTagBinding) (*ReleaseStatus, error) {
	pending, err := LoadReleaseFragmentsIn(sourceFS, InstancePath(projectRoot, "changelogs/unreleased"), LoadChangelogPolicyIn(sourceFS, projectRoot))
	if err != nil {
		return nil, err
	}
	status := &ReleaseStatus{Pending: pending, Releases: []ReleaseProjection{}}
	base := InstancePath(projectRoot, "releases")
	entries, err := sourceFS.ReadDir(base)
	if err != nil {
		// A directory that cannot be listed (a file where it belongs, no access, a link to a
		// place that was lost, a lost ancestor) is not a project with no releases: only a
		// proven absence is.
		if absent, absentErr := ProvenAbsentIn(sourceFS, base); absentErr != nil || !absent {
			if absentErr == nil {
				absentErr = err
			}
			return nil, fmt.Errorf("pose: the release directory could not be read: %w", absentErr)
		}
	}
	inWorktree := map[string]bool{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".prepare-") && strings.HasSuffix(entry.Name(), ".json") {
			v := strings.TrimSuffix(strings.TrimPrefix(entry.Name(), ".prepare-"), ".json")
			if ValidateReleaseVersion(v) == nil && (version == "" || version == v) {
				if r := releaseRecoveryStatus(projectRoot, sourceFS, freeze, v); r != nil {
					status.Recovery = append(status.Recovery, *r)
				}
			}
		}
		if ValidateReleaseVersion(entry.Name()) == nil && !entry.IsDir() && (version == "" || entry.Name() == version) {
			// A release written as a file or a link is not a release this record can read.
			return nil, fmt.Errorf("pose: the release %s is %s, not a directory", entry.Name(), entry.Type())
		}
		if !entry.IsDir() || ValidateReleaseVersion(entry.Name()) != nil || version != "" && entry.Name() != version {
			continue
		}
		inWorktree[entry.Name()] = true
		manifest, err := LoadReleaseManifestIn(sourceFS, projectRoot, entry.Name())
		if err != nil && errors.Is(err, os.ErrNotExist) {
			interrupted := false
			for _, op := range status.Recovery {
				if op.Scope == entry.Name() {
					interrupted = true
				}
			}
			if interrupted {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		events, err := LoadReleaseEventsIn(sourceFS, projectRoot, entry.Name())
		if err != nil {
			return nil, err
		}
		projection := ProjectRelease(manifest, events)
		binding, captured := tags[entry.Name()]
		tagErr := error(ErrReleaseTagMissing)
		if captured {
			tagErr = binding.Err
		}
		if tagErr != nil && errors.Is(tagErr, ErrReleaseTagMissing) {
			// No tag yet: the cut is a candidate, and the files it froze must still be there.
			gaps, _ := ReleaseCandidateGapsIn(sourceFS, projectRoot, entry.Name(), manifest)
			projection.Gaps = append(projection.Gaps, gaps...)
			if projection.State != "prepared" && projection.State != "failed" {
				// The events say a tag exists; the repository says it does not.
				projection.Gaps = append(projection.Gaps, "the events record "+projection.State+", and the tag "+entry.Name()+" does not exist")
			}
		}
		if tagErr == nil {
			projection = ProjectReleaseAtTag(projectRoot, manifest, events, binding.Commit)
			snap, snapErr := readReleaseSnapshotAtCommit(projectRoot, entry.Name(), binding.Commit, binding.Annotated)
			projection.Snapshot = &snap
			switch {
			case snapErr != nil:
				// A tag whose tree holds no snapshot is not a tagged release, whatever the working tree holds.
				projection.Gaps = append(projection.Gaps, "tag "+entry.Name()+" exists but its tree holds no release snapshot: "+snapErr.Error())
			default:
				for _, issue := range snap.Issues {
					projection.Gaps = append(projection.Gaps, "tag snapshot manifest "+issue.String())
				}
				for _, gap := range snap.Gaps {
					projection.Gaps = append(projection.Gaps, "tag snapshot: "+gap)
				}
				projection.Gaps = append(projection.Gaps, TaggedReleaseWorktreeGapsIn(sourceFS, projectRoot, entry.Name(), manifest, snap)...)
				if projection.State == "prepared" && snap.Intact() {
					projection.State = "tagged"
				}
			}
		} else if !errors.Is(tagErr, ErrReleaseTagMissing) {
			projection.Gaps = append(projection.Gaps, "the tag of "+entry.Name()+" could not be resolved: "+tagErr.Error())
		}
		for _, op := range status.Recovery {
			if op.Scope == entry.Name() {
				projection.Gaps = append(projection.Gaps, "prepare incomplete: "+op.NextAction)
			}
		}
		if projection.State == "verified" && !projection.Sound() {
			projection.State = "published"
			projection.Assurance.Complete = false
		}
		status.Releases = append(status.Releases, projection)
	}
	// A release whose directory is gone from the working tree is still a release if its tag holds
	// the snapshot: removing the files does not remove the release from the record. A tag that
	// holds none is reported, not dropped, and a listing that fails is not an empty one.
	cutoff := ""
	adopted := false
	if policy, perr := LoadReleasePolicyIn(sourceFS, projectRoot); perr == nil {
		cutoff = policy.LegacyCutoff
		adopted = policy.AdoptedAt != ""
	} else if errors.Is(perr, ErrReleasePolicyMissing) {
		// Proven gone: a cut in the working tree still says the project adopted governed releases.
		for _, entry := range entries {
			if ValidateReleaseVersion(entry.Name()) == nil {
				adopted = true
			}
		}
	} else {
		// A policy that is there and cannot be read is not "never adopted".
		adopted = true
	}
	tagNames := make([]string, 0, len(tags))
	for tag := range tags {
		tagNames = append(tagNames, tag)
	}
	sort.Strings(tagNames)
	for _, tag := range tagNames {
		if ValidateReleaseVersion(tag) != nil || inWorktree[tag] || version != "" && tag != version {
			continue
		}
		if cutoff != "" && CompareReleasePrecedence(cutoff, tag) >= 0 {
			continue // before the governed releases: not a release this record claims
		}
		binding := tags[tag]
		snap, snapErr := readReleaseSnapshotAtCommit(projectRoot, tag, binding.Commit, binding.Annotated)
		if errors.Is(snapErr, ErrReleaseSnapshotMissing) && !adopted {
			// A tag with no manifest is a release this record claims only for a project that adopted
			// governed releases: the policy of today, or the one in the tag's own tree, says so. A
			// policy that cannot be read is not "never adopted".
			if held, heldErr := tagCommitHoldsAdoptedReleasePolicy(projectRoot, binding.Commit); heldErr == nil && !held {
				continue
			}
		}
		if snapErr != nil || snap.Manifest == nil {
			cause := "no manifest"
			if snapErr != nil {
				cause = snapErr.Error()
			}
			status.Releases = append(status.Releases, ReleaseProjection{Version: tag, State: "prepared", Events: []ReleaseEvent{},
				Gaps: []string{"tag " + tag + " exists, its release directory is missing from the working tree and its tree holds no readable snapshot: " + cause}})
			continue
		}
		projection := ProjectReleaseAtTag(projectRoot, snap.Manifest, nil, binding.Commit)
		projection.Snapshot = &snap
		projection.Gaps = append(projection.Gaps, "the release directory is missing from the working tree; the release is read from its tag")
		for _, issue := range snap.Issues {
			projection.Gaps = append(projection.Gaps, "tag snapshot manifest "+issue.String())
		}
		for _, gap := range snap.Gaps {
			projection.Gaps = append(projection.Gaps, "tag snapshot: "+gap)
		}
		if snap.Intact() {
			projection.State = "tagged"
		}
		status.Releases = append(status.Releases, projection)
	}
	sort.Slice(status.Releases, func(i, j int) bool {
		return compareReleaseVersions(status.Releases[i].Version, status.Releases[j].Version) > 0
	})
	return status, nil
}

// compareReleaseVersions orders two release versions by Semantic Versioning precedence.
func compareReleaseVersions(a, b string) int { return CompareReleasePrecedence(a, b) }

// CompareReleasePrecedence orders two release versions by Semantic Versioning 2.0
// precedence: the core numbers first, then a version with a prerelease before the same core
// without one, then the prerelease identifiers one by one (numbers as numbers and before
// words, words as text, a shorter list before a longer one that starts with it). A text that is
// not a release version sorts by its text after every version that is, so the order is total.
func CompareReleasePrecedence(a, b string) int { return relcap.CompareReleasePrecedence(a, b) }

func isNumericIdentifier(s string) bool { return relcap.IsNumericIdentifier(s) }

// compareNumericString compares two decimal strings without leading zeros as numbers, however long.
func compareNumericString(a, b string) int { return relcap.CompareNumericString(a, b) }

func NewReleaseManifest(version, previous, preparedAt string, fragments []ReleaseFragment, policy ReleasePolicy, changelog ChangelogPolicy, versionEvidence map[string]string) ReleaseManifest {
	specs := []string{}
	categories := map[string]int{}
	breaking := false
	if fragments == nil {
		// An empty release freezes an empty list, never null.
		fragments = []ReleaseFragment{}
	}
	for _, f := range fragments {
		specs = append(specs, f.Spec)
		categories[f.Category]++
		breaking = breaking || f.Breaking
	}
	notes := RenderReleaseNotes(version, fragments, changelog)
	input := struct {
		Version   string            `json:"version"`
		Previous  string            `json:"previous"`
		Fragments []ReleaseFragment `json:"fragments"`
		Policy    string            `json:"policy"`
		Evidence  map[string]string `json:"evidence"`
	}{version, previous, fragments, ReleaseDigest(policy), versionEvidence}
	return ReleaseManifest{SchemaVersion: 1, Version: version, PreviousVersion: previous, PreparedAt: preparedAt, Specs: specs, Categories: categories, Fragments: fragments, Breaking: breaking, NotesDigest: ReleaseDigest(notes), ReleaseInputDigest: ReleaseDigest(input), PolicyDigest: ReleaseDigest(policy), VersionEvidence: versionEvidence}
}

func CanonicalJSON(value any) []byte {
	raw, _ := json.MarshalIndent(value, "", "  ")
	return append(raw, '\n')
}

func NewReleaseEvent(version, state string, evidence ReleaseEvidence, now time.Time) ReleaseEvent {
	return ReleaseEvent{SchemaVersion: 1, Version: version, State: state, RecordedAt: now.UTC().Format(time.RFC3339), Evidence: evidence, EvidenceDigest: ReleaseDigest(evidence)}
}

// GitNotARepository reports that root is not inside a Git repository at all, which is the only
// reason a failing git command says nothing about the releases there are. A `.git` that is there,
// whose gitdir was lost, is a repository that could not be read: Git words both the same way.
func GitNotARepository(root string) bool {
	_, err := gitOutputUntranslated(root, "rev-parse", "--git-dir")
	var failure *gitCommandError
	if !errors.As(err, &failure) || !strings.Contains(failure.Stderr, "not a git repository") {
		return false
	}
	return !hasGitMetadata(root)
}

func gitNotARepository(root string) bool { return GitNotARepository(root) }

// TaggedReleaseWorktreeGaps binds the working tree's copy of a tagged release to the cut the tag
// holds: the manifest, the notes and every archived fragment are byte for byte what the tag's
// snapshot froze, and nothing is archived that the manifest does not freeze. The tag's commit
// itself is not compared with HEAD.
func TaggedReleaseWorktreeGaps(root, target string, manifest *ReleaseManifest, snap ReleaseSnapshot) []string {
	return TaggedReleaseWorktreeGapsIn(NativeFiles(), root, target, manifest, snap)
}

func TaggedReleaseWorktreeGapsIn(files Files, root, target string, manifest *ReleaseManifest, snap ReleaseSnapshot) []string {
	if snap.Manifest == nil {
		return []string{} // reported by the snapshot
	}
	gaps := []string{}
	if rawManifest, rerr := files.ReadFile(filepath.Join(InstancePath(root, "releases"), target, "manifest.json")); rerr != nil {
		gaps = append(gaps, "the manifest of the working tree could not be read: "+rerr.Error())
	} else if ReleaseDigest(string(rawManifest)) != snap.ManifestDigest {
		gaps = append(gaps, "the working tree's manifest is not the manifest of the tag")
	}
	return append(gaps, ReleaseFilesGapsIn(files, root, target, manifest)...)
}

// ReleaseFilesGaps checks that the files a manifest freezes are in the working tree as it froze
// them: the notes, every archived fragment, and nothing archived that it does not freeze. It is
// the check of a prepared cut that has no tag, and the second half of the check of a tagged one.
func ReleaseFilesGaps(root, target string, manifest *ReleaseManifest) []string {
	return ReleaseFilesGapsIn(NativeFiles(), root, target, manifest)
}

func ReleaseFilesGapsIn(files Files, root, target string, manifest *ReleaseManifest) []string {
	gaps := []string{}
	notes, nerr := files.ReadFile(filepath.Join(InstancePath(root, "changelogs"), target+".md"))
	if nerr != nil {
		gaps = append(gaps, "canonical notes missing")
	} else if ReleaseDigest(string(notes)) != manifest.NotesDigest {
		gaps = append(gaps, "canonical notes digest mismatch")
	}
	frozen := map[string]bool{}
	for _, f := range manifest.Fragments {
		frozen[f.Path] = true
		raw, rerr := files.ReadFile(filepath.Join(InstancePath(root, "changelogs"), target, f.Path))
		switch {
		case rerr != nil:
			gaps = append(gaps, "fragment "+f.Spec+" could not be read from the working tree: "+rerr.Error())
		case ReleaseDigest(string(raw)) != f.Digest:
			gaps = append(gaps, "fragment digest mismatch: "+f.Spec)
		}
	}
	archiveDir := filepath.Join(InstancePath(root, "changelogs"), target)
	entries, derr := files.ReadDir(archiveDir)
	if derr != nil {
		if absent, absentErr := ProvenAbsentIn(files, archiveDir); absentErr == nil && absent {
			derr = nil // a release with no fragments leaves no directory
		} else if absentErr != nil {
			derr = absentErr
		}
	}
	switch {
	case derr != nil:
		gaps = append(gaps, "the archive of the working tree could not be listed: "+derr.Error())
	default:
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") && entry.Name() != "README.md" && !frozen[entry.Name()] {
				gaps = append(gaps, "the working tree archives fragment "+entry.Name()+" that the manifest does not freeze")
			}
		}
	}
	return gaps
}
