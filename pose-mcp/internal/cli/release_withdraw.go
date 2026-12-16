package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// releaseWithdrawal is the record of a prepared cut that will never be
// tagged: the project's version passed it, and the maintainer withdrew it
// with a reason (spec pose-check-warnings-are-real R5). The cut's manifest,
// notes and frozen fragments stay as they were.
type releaseWithdrawal struct {
	SchemaVersion int    `json:"schema_version"`
	Version       string `json:"version"`
	WithdrawnAt   string `json:"withdrawn_at"`
	Reason        string `json:"reason"`
}

const releaseWithdrawalName = "withdrawn.json"

func releaseWithdrawalPath(root, version string) string {
	return filepath.Join(posemodel.InstancePath(root, "releases"), version, releaseWithdrawalName)
}

// loadReleaseWithdrawal reads a cut's withdrawal: ok is false when it has
// none; a record that does not read as one is an error.
func loadReleaseWithdrawal(files posemodel.Files, root, version string) (releaseWithdrawal, bool, error) {
	path := releaseWithdrawalPath(root, version)
	raw, err := files.ReadFile(path)
	if err != nil {
		if absent, absentErr := posemodel.ProvenAbsentIn(files, path); absentErr == nil && absent {
			return releaseWithdrawal{}, false, nil
		}
		return releaseWithdrawal{}, false, err
	}
	var w releaseWithdrawal
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return releaseWithdrawal{}, true, fmt.Errorf("%s is not a withdrawal record: %w", releaseWithdrawalName, err)
	}
	if w.SchemaVersion != 1 || w.Version != version || strings.TrimSpace(w.Reason) == "" || w.WithdrawnAt == "" {
		return releaseWithdrawal{}, true, fmt.Errorf("%s does not withdraw %s with a reason and a date", releaseWithdrawalName, version)
	}
	return w, true, nil
}

// releaseWithdrawable says why a cut cannot be withdrawn, or "": only a
// prepared cut with no tag and no event, which the project's version passed.
func releaseWithdrawable(files posemodel.Files, root, version string) string {
	manifest, err := posemodel.LoadReleaseManifestIn(files, root, version)
	if err != nil || manifest == nil {
		return "it has no readable manifest"
	}
	if _, tagged := releaseTagState(root, version); tagged {
		return "it is tagged"
	}
	if !neverHadAnEvent(root, version, files) {
		return "it has release events"
	}
	if !posemodel.ReleaseCandidateSupersededIn(files, root, manifest) {
		return "the project's version has not passed it; it can still be tagged"
	}
	return ""
}

// cmdReleaseWithdraw records that a prepared cut the project passed will
// never be tagged (spec pose-check-warnings-are-real R5).
func cmdReleaseWithdraw(root string, args []string, stdout, stderr io.Writer) int {
	usage := "Usage: pose release withdraw --version vX.Y.Z --reason <text>"
	version, found, err := releaseArg(args, "--version")
	if err != nil || !found {
		return usageError(stderr, usage)
	}
	reason, found, err := releaseArg(args, "--reason")
	if err != nil || !found || strings.TrimSpace(reason) == "" || len(args) != 4 {
		return usageError(stderr, usage)
	}
	r := render(stdout, stderr)
	if posemodel.ValidateReleaseVersion(version) != nil {
		r.Failure("pose release withdraw: " + version + " is not a release version")
		return 2
	}
	files := posemodel.NativeFiles()
	if _, ok, err := loadReleaseWithdrawal(files, root, version); ok || err != nil {
		why := "it is already withdrawn"
		if err != nil {
			why = err.Error()
		}
		r.Failure("pose release withdraw: " + version + " cannot be withdrawn: " + why)
		return 1
	}
	if why := releaseWithdrawable(files, root, version); why != "" {
		r.Failure("pose release withdraw: " + version + " cannot be withdrawn: " + why)
		return 1
	}
	raw, _ := json.MarshalIndent(releaseWithdrawal{SchemaVersion: 1, Version: version, WithdrawnAt: files.Now().UTC().Format(time.RFC3339), Reason: strings.TrimSpace(reason)}, "", "  ")
	if err := writeAtomicIn(files, releaseWithdrawalPath(root, version), append(raw, '\n'), 0o644); err != nil {
		r.Failure("pose release withdraw: " + err.Error())
		return 1
	}
	r.ContractLine("release.withdrawn=" + version)
	return 0
}

// withdrawnReleaseIssue judges a cut's withdrawal for pose check: skip is
// true for a sound withdrawal, which the check no longer warns about; issue
// names a withdrawal that is not sound.
func withdrawnReleaseIssue(files posemodel.Files, root, version string) (skip bool, issue string) {
	_, ok, err := loadReleaseWithdrawal(files, root, version)
	switch {
	case err != nil && !ok:
		return false, ""
	case err != nil:
		return true, "release: " + version + ": " + err.Error()
	case !ok:
		return false, ""
	}
	if why := releaseWithdrawable(files, root, version); why != "" {
		return true, "release: " + version + " is withdrawn, and " + why
	}
	return true, ""
}
