package release

import (
	"fmt"
	"strings"
)

// Finding is one thing the audit of a project's releases says. A Gap follows
// the strictness of the check that asked; the others have a level of their own.
type Finding struct {
	Level   string
	Message string
}

// Levels of a Finding.
const (
	Gap     = "gap"
	Passed  = "passed"
	Unsound = "unsound"
)

// Audit judges every governed release of a project: the cuts of the working
// tree the way a release check does, and each tag by the cut its tree holds.
type Audit struct {
	// Legacy reports that version is older than the adoption of governed
	// releases.
	Legacy      func(version string) bool
	Assignments func() []string
	Tags        func() ([]string, error)
	// Cuts are the names in the release inventory; an inventory proven absent
	// has none, and one that cannot be read is an error.
	Cuts func() ([]string, error)
	// Check answers the gaps of a cut, and whether its manifest was read.
	Check      func(version string) (gaps []string, manifest bool)
	Withdrawal func(version string) (skip bool, issue string)
	// Untaggable reports a prepared cut, never tagged and with no event, that
	// the project's version has passed.
	Untaggable func(version string) bool
	// Snapshot answers what is wrong with the cut a tag holds.
	Snapshot func(tag string) ([]string, error)
}

// Findings are in a fixed order: assignments, tags, inventory, cuts, tags.
func (a Audit) Findings() []Finding {
	var out []Finding
	gap := func(message string) { out = append(out, Finding{Gap, "release: " + message}) }
	for _, message := range a.Assignments() {
		gap(message)
	}
	tags, err := a.Tags()
	if err != nil {
		gap("the release tags could not be listed: " + err.Error())
	}
	cuts, err := a.Cuts()
	if err != nil {
		gap("the release inventory could not be read: " + err.Error())
	}
	judged := map[string]bool{}
	for _, version := range cuts {
		if ValidateReleaseVersion(version) != nil || a.Legacy(version) {
			continue
		}
		judged[version] = true
		// A withdrawn cut will never be tagged, and its maintainer said why:
		// it is not judged as a candidate (spec pose-check-warnings-are-real
		// R5); a withdrawal that is not sound is an error.
		if skip, issue := a.Withdrawal(version); skip {
			if issue != "" {
				out = append(out, Finding{Unsound, issue})
			}
			continue
		}
		gaps, manifest := a.Check(version)
		switch {
		case manifest && len(gaps) == 0:
		case manifest && a.Untaggable(version):
			// A prepared cut the project's version has passed can no longer be tagged: it
			// is said, not failed, and its inputs are not judged against today's.
			out = append(out, Finding{Passed, "release: " + version + " is a prepared cut that the project's version has passed; it cannot be tagged: " + strings.Join(gaps, "; ")})
		default:
			gap(version + " is not a sound cut: " + strings.Join(gaps, "; "))
		}
	}
	for _, tag := range tags {
		if a.Legacy(tag) {
			continue
		}
		broken, err := a.Snapshot(tag)
		switch {
		case err != nil:
			gap("governed tag " + tag + " has no manifest in its tagged tree")
		case len(broken) > 0:
			gap("governed tag " + tag + " has a snapshot that is not intact: " + strings.Join(broken, "; "))
		case !judged[tag]:
			// The tag is the witness that the release exists: a working tree that lost its directory
			// (or the whole inventory) is judged like one that kept it, not taken for "no releases".
			if gaps, manifest := a.Check(tag); !manifest || len(gaps) > 0 {
				gap("governed tag " + tag + " is not a sound cut in the working tree: " + strings.Join(gaps, "; "))
			}
		}
	}
	return out
}

// Adoption looks for what shows that a project without a release policy once
// adopted governed releases.
type Adoption struct {
	Cuts func() ([]string, error)
	// Tags are none outside a repository.
	Tags func() ([]string, error)
	// Snapshot reports whether the tree of tag holds a manifest, and Policy
	// whether it holds an adopted policy; only a tag without the first is
	// asked for the second.
	Snapshot, Policy func(tag string) (bool, error)
}

// Witness names it. "" with a nil error is a project nothing of which says so;
// a loss, a Git failure or an unreadable tag is an error, never that answer.
func (a Adoption) Witness() (string, error) {
	cuts, err := a.Cuts()
	if err != nil {
		return "", fmt.Errorf("the release inventory could not be read: %w", err)
	}
	for _, version := range cuts {
		if ValidateReleaseVersion(version) == nil {
			return "the cut " + version + " in the working tree", nil
		}
	}
	tags, err := a.Tags()
	if err != nil {
		return "", fmt.Errorf("the release tags could not be listed: %w", err)
	}
	for _, tag := range tags {
		if ValidateReleaseVersion(tag) != nil {
			continue // not a release tag: it witnesses nothing about governed releases
		}
		held, err := a.Snapshot(tag)
		if err != nil {
			return "", fmt.Errorf("tag %s could not be read: %w", tag, err)
		}
		if held {
			return "the manifest in the tree of tag " + tag, nil
		}
		// A tag without a manifest is either older than the adoption or a cut that lost it: the
		// policy in its own tree tells which.
		adopted, err := a.Policy(tag)
		if err != nil {
			return "", fmt.Errorf("the release policy in the tree of tag %s could not be read: %w", tag, err)
		}
		if adopted {
			return "the adopted release policy in the tree of tag " + tag, nil
		}
	}
	return "", nil
}
