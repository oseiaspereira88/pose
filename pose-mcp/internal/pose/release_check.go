package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	relcap "github.com/harne8/pose-mcp/internal/release"
)

// ReleaseVerdict is what a release check says of one cut.
type ReleaseVerdict struct {
	Version   string   `json:"version"`
	Valid     bool     `json:"valid"`
	Tagged    bool     `json:"tagged"`
	TagCommit string   `json:"tag_commit"`
	Gaps      []string `json:"gaps"`
	// Limits are what the tag's snapshot could not verify again.
	Limits []string `json:"snapshot_limits"`
}

// ReleaseChecker judges the cuts of one project.
type ReleaseChecker struct {
	root    string
	files   Files
	plans   ReleasePlanner
	foreign func([]ReleaseFragment) ([]string, error)
}

func ReleaseChecks[S readInput](input S) ReleaseChecker {
	s := projectRead(input)
	return ReleaseChecker{root: s.Root, files: FilesOrNative(s.FS), plans: ReleasePlans(s), foreign: ReleaseCuts(s).ForeignFragmentClaims}
}

// Gaps judges a cut: a candidate against its inputs, a tagged one against the
// cut its tag holds. The manifest is nil when it cannot be read.
func (c ReleaseChecker) Gaps(target string) ([]string, *ReleaseManifest) {
	manifest, err := LoadReleaseManifestIn(c.files, c.root, target)
	if err != nil {
		return append([]string{"manifest missing or invalid: " + err.Error()}, c.snapshotGaps(target)...), nil
	}
	check := relcap.Check{
		PreparationGap: func() string { return c.plans.ReleasePreparationGap(target) },
		TagState:       func() ([]string, bool) { return c.tagState(target) },
		Tagged: func() []string {
			snap, err := ReadReleaseSnapshot(c.root, target)
			if err != nil {
				return nil // reported by the tag state
			}
			return TaggedReleaseWorktreeGapsIn(c.files, c.root, target, manifest, snap)
		},
		Prepared: func() []string {
			gaps, _ := ReleaseCandidateGapsIn(c.files, c.root, target, manifest)
			return gaps
		},
		Pending: func() ([]ReleaseFragment, error) {
			return LoadReleaseFragmentsIn(c.files, InstancePath(c.root, "changelogs/unreleased"), LoadChangelogPolicyIn(c.files, c.root))
		},
		Journal: func() (string, []string, error) {
			events, err := LoadReleaseEventsIn(c.files, c.root, target)
			if err != nil {
				return "", nil, err
			}
			projection := ProjectRelease(manifest, events)
			if commit, _, err := ResolveReleaseTag(c.root, target); err == nil {
				projection = ProjectReleaseAtTag(c.root, manifest, events, commit)
			}
			return projection.State, projection.Gaps, nil
		},
	}
	return check.Gaps(target, manifest.Fragments), manifest
}

// Verdict is Gaps with the claims other specs make on the archived fragments,
// which CI's structural gate rejects, and the state of the tag.
func (c ReleaseChecker) Verdict(target string) ReleaseVerdict {
	gaps, manifest := c.Gaps(target)
	if archived, err := LoadReleaseFragments(filepath.Join(InstancePath(c.root, "changelogs"), target), LoadChangelogPolicy(c.root)); err == nil {
		if foreign, err := c.foreign(archived); err == nil {
			gaps = append(gaps, foreign...)
		}
	}
	commit, _, err := ResolveReleaseTag(c.root, target)
	out := ReleaseVerdict{Version: target, Tagged: err == nil, TagCommit: commit}
	if out.Tagged {
		if manifest == nil {
			gaps = append(gaps, "tag exists without prepared manifest")
		}
		if snap, err := ReadReleaseSnapshot(c.root, target); err == nil {
			out.Limits = snap.Limits
		}
	}
	out.Gaps, out.Valid = gaps, len(gaps) == 0
	return out
}

// Notes are the prepared notes of target, only while its cut is sound.
func (c ReleaseChecker) Notes(target string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(InstancePath(c.root, "changelogs"), target+".md"))
	if err != nil {
		return nil, errors.New("immutable prepared snapshot not found")
	}
	gaps, manifest := c.Gaps(target)
	if manifest == nil || len(gaps) > 0 || ReleaseDigest(string(raw)) != manifest.NotesDigest {
		return nil, errors.New("stale or invalid snapshot")
	}
	return raw, nil
}

// tagState says whether target is a tag, and what is wrong with the snapshot it holds. A
// tag that cannot be read is neither tagged nor absent: it is a gap.
func (c ReleaseChecker) tagState(target string) (gaps []string, tagged bool) {
	if _, _, err := ResolveReleaseTag(c.root, target); err != nil {
		if errors.Is(err, ErrReleaseTagMissing) {
			return nil, false
		}
		return []string{"the tag " + target + " could not be resolved: " + err.Error()}, false
	}
	return c.snapshotGaps(target), true
}

// snapshotGaps verifies, when the release has a tag, the snapshot the tag points at: the
// manifest, the notes and the frozen fragments are read from the tagged tree, never from the working tree
// (spec pose-release-manifest-tag-integrity). A release with no tag has no snapshot to verify.
func (c ReleaseChecker) snapshotGaps(target string) []string {
	if _, _, err := ResolveReleaseTag(c.root, target); err != nil {
		return nil
	}
	snap, err := ReadReleaseSnapshot(c.root, target)
	if err != nil {
		return []string{"tag " + target + " has no release snapshot in its tree: " + err.Error()}
	}
	gaps := []string{}
	for _, issue := range snap.Issues {
		gaps = append(gaps, "tag snapshot manifest "+issue.String())
	}
	for _, gap := range snap.Gaps {
		gaps = append(gaps, "tag snapshot: "+gap)
	}
	return gaps
}

func (c ReleaseChecker) cutState(version string) relcap.CutState {
	var manifest *ReleaseManifest
	load := func() bool {
		if manifest == nil {
			manifest, _ = LoadReleaseManifestIn(c.files, c.root, version)
		}
		return manifest != nil
	}
	return relcap.CutState{
		Manifest: load,
		Tagged:   func() bool { _, tagged := c.tagState(version); return tagged },
		// Only a journal that reads and is empty shows a cut never to have
		// been tagged, published or verified.
		Events: func() bool {
			events, err := LoadReleaseEventsIn(c.files, c.root, version)
			return err != nil || len(events) > 0
		},
		Passed: func() bool { return load() && ReleaseCandidateSupersededIn(c.files, c.root, manifest) },
	}
}

func (c ReleaseChecker) withdrawalPath(version string) string {
	return filepath.Join(InstancePath(c.root, "releases"), version, relcap.WithdrawalName)
}

// Withdrawal reads a cut's withdrawal: ok is false when it has none; a record
// that does not read as one is an error.
func (c ReleaseChecker) Withdrawal(version string) (w relcap.Withdrawal, ok bool, err error) {
	path := c.withdrawalPath(version)
	raw, err := c.files.ReadFile(path)
	if err != nil {
		if absent, absentErr := ProvenAbsentIn(c.files, path); absentErr == nil && absent {
			return w, false, nil
		}
		return w, false, err
	}
	w, err = relcap.ReadWithdrawal(raw, version, DecodeStrictJSON)
	return w, true, err
}

// Withdraw records that a prepared cut the project passed will never be tagged
// (spec pose-check-warnings-are-real R5).
func (c ReleaseChecker) Withdraw(version, reason string) error {
	refuse := func(why string) error { return errors.New(version + " cannot be withdrawn: " + why) }
	if _, ok, err := c.Withdrawal(version); err != nil {
		return refuse(err.Error())
	} else if ok {
		return refuse("it is already withdrawn")
	}
	if why := c.cutState(version).WithdrawalBar(); why != "" {
		return refuse(why)
	}
	raw, err := json.MarshalIndent(relcap.NewWithdrawal(version, reason, c.files.Now()), "", "  ")
	if err != nil {
		return err
	}
	return c.files.Publish(c.withdrawalPath(version), append(raw, '\n'), 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny})
}

// WithdrawalIssue judges a cut's withdrawal: skip is true for a cut that is not
// to be judged as a candidate; issue names a withdrawal that is not sound.
func (c ReleaseChecker) WithdrawalIssue(version string) (skip bool, issue string) {
	_, ok, err := c.Withdrawal(version)
	switch {
	case !ok:
		return false, ""
	case err != nil:
		return true, "release: " + version + ": " + err.Error()
	}
	if why := c.cutState(version).WithdrawalBar(); why != "" {
		return true, "release: " + version + " is withdrawn, and " + why
	}
	return true, ""
}

// cuts are the names of the release inventory, or the proof that it is absent;
// a lost one is not "no cuts".
func (c ReleaseChecker) cuts() ([]string, error) {
	dir := InstancePath(c.root, "releases")
	entries, err := c.files.ReadDir(dir)
	if err != nil {
		absent, absentErr := ProvenAbsentIn(c.files, dir)
		if absentErr != nil {
			return nil, absentErr
		}
		if !absent {
			return nil, err
		}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

// tags lists the release tags; outside a repository there are none to list,
// while any other failure of Git, a lost gitdir among them, is a failure. A
// tag name has no whitespace.
func (c ReleaseChecker) tags() ([]string, error) {
	raw, err := ListReleaseTags(c.root)
	if err != nil && GitNotARepository(c.root) {
		err = nil
	}
	return strings.Fields(raw), err
}

// Audit judges every governed release of the project, or, without a policy,
// whether the project lost one it had adopted.
func (c ReleaseChecker) Audit() []relcap.Finding {
	gap := func(message string) []relcap.Finding {
		return []relcap.Finding{{Level: relcap.Gap, Message: "release: " + message}}
	}
	present := false
	for _, rel := range []string{InstanceRel(c.root, "policy/release.json"), InstanceRel(c.root, "release-policy.json")} {
		absent, err := ProvenAbsentIn(c.files, filepath.Join(c.root, filepath.FromSlash(rel)))
		if err != nil {
			// A policy that is there as a link whose target was lost is a policy that was lost.
			return gap(err.Error())
		}
		present = present || !absent
	}
	if !present {
		// A policy that is gone now is not a policy that never was: a cut in the working tree or
		// a tag holding a manifest still witnesses a project that adopted governed releases.
		witness, err := c.adoption().Witness()
		if err != nil {
			return gap("the release policy is missing and whether the project adopted governed releases could not be told: " + err.Error())
		} else if witness != "" {
			return gap("the release policy is missing, and " + witness + " shows the project adopted governed releases")
		}
		return nil
	}
	policy, err := LoadReleasePolicyIn(c.files, c.root)
	if err != nil {
		return gap(err.Error())
	}
	if policy.AdoptedAt == "" {
		return nil
	}
	return relcap.Audit{
		Legacy: func(version string) bool {
			return policy.LegacyCutoff != "" && CompareReleasePrecedence(policy.LegacyCutoff, version) >= 0
		},
		Assignments: func() []string { return c.plans.ReleaseAssignmentGaps(policy, "", nil) },
		Tags:        c.tags, Cuts: c.cuts, Withdrawal: c.WithdrawalIssue,
		Check: func(version string) ([]string, bool) {
			gaps, manifest := c.Gaps(version)
			return gaps, manifest != nil
		},
		Untaggable: func(version string) bool { return c.cutState(version).Untaggable() },
		Snapshot: func(tag string) ([]string, error) {
			snap, err := ReadReleaseSnapshot(c.root, tag)
			if err != nil || snap.Intact() {
				return nil, err
			}
			broken := make([]string, 0, len(snap.Issues)+len(snap.Gaps))
			for _, issue := range snap.Issues {
				broken = append(broken, issue.String())
			}
			return append(broken, snap.Gaps...), nil
		},
	}.Findings()
}

func (c ReleaseChecker) adoption() relcap.Adoption {
	return relcap.Adoption{
		Cuts: c.cuts, Tags: c.tags,
		Snapshot: func(tag string) (bool, error) {
			_, err := ReadReleaseSnapshot(c.root, tag)
			if errors.Is(err, ErrReleaseSnapshotMissing) {
				return false, nil
			}
			return err == nil, err
		},
		Policy: func(tag string) (bool, error) { return TagHoldsAdoptedReleasePolicy(c.root, tag) },
	}
}

// OpenNext answers the verified release next follows.
func (c ReleaseReader) OpenNext(next string) (string, error) {
	status, err := c.GetReleaseStatus("")
	if err != nil {
		return "", err
	}
	latest, verified := "", false
	if len(status.Recovery) == 0 && len(status.Releases) > 0 {
		latest = status.Releases[0].Version
		verified = status.Releases[0].State == "verified" && status.Releases[0].Sound()
	}
	if err := relcap.NextCycle(next, latest, verified); err != nil {
		return "", fmt.Errorf("pose release open-next: %w", err)
	}
	return latest, nil
}

// Backfill inventories what the working tree holds of each release tag.
func (c ReleaseChecker) Backfill() ([]relcap.Backfilled, error) {
	raw, err := ListReleaseTags(c.root)
	if err != nil {
		return nil, err
	}
	return relcap.Backfill(strings.Fields(raw), func(version string) bool {
		info, err := os.Stat(filepath.Join(InstancePath(c.root, "changelogs"), version))
		return err == nil && info.IsDir()
	}, func(version string) bool {
		_, err := os.Stat(filepath.Join(InstancePath(c.root, "releases"), version, "manifest.json"))
		return err == nil
	}), nil
}

// RecordBackfill writes the inventory and answers its path.
func (c ReleaseChecker) RecordBackfill(rows []relcap.Backfilled) (string, error) {
	path := InstancePath(c.root, "reports/release-backfill.json")
	return path, BackfillResult.Write(c.root, path, CanonicalJSON(rows))
}
