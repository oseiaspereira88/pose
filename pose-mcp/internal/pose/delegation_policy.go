package pose

// Delegation policy schema 2 (spec pose-delegation-surface R6, R7; ADR
// 2026-10-26-delegation-is-a-first-class-execution-surface).
//
// .pose/policy/delegation.json replaces reviewers.json. It declares agents,
// routing and per-purpose budgets. The delivered dispatch, ledger, continuity,
// provenance and containment paths keep reading a ReviewerAdapter: each agent
// is projected for a purpose into exactly the adapter those paths verify, so a
// schema 1 policy migrated to schema 2 projects byte-identical adapters and the
// runs recorded under it keep verifying.

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"bytes"

	"errors"

	"os"

	"path/filepath"

	"time"
)

const DelegationPreferAny = delegation.DelegationPreferAny

const (
	delegationProbeDefaultBound = 10 * time.Second

	delegationHookDefaultBound = 30 * time.Second
)

// ErrDelegationPolicyConflict means both policy files exist.
var ErrDelegationPolicyConflict = errors.New("pose: both .pose/policy/delegation.json and .pose/policy/reviewers.json exist; keep delegation.json and remove reviewers.json (pose update converts one into the other)")

// DelegationSettings resolves project policy and implementation routing.
type DelegationSettings struct{ Root string }

// LoadDelegationPolicy reads the schema 2 policy. With only reviewers.json it
// returns that policy converted, so every reader sees schema 2; with both it
// refuses. found is false when neither exists.
func (s DelegationSettings) LoadDelegationPolicy() (DelegationPolicy, string, bool, error) {
	raw2, err2 := ReadReviewAdapterFile(filepath.Join(InstancePath(s.Root, delegation.DelegationPolicyPath)), 1<<20)
	raw1, err1 := ReadReviewAdapterFile(filepath.Join(InstancePath(s.Root, delegation.ReviewersPolicyPath)), 1<<20)
	if err2 != nil && !errors.Is(err2, os.ErrNotExist) {
		return DelegationPolicy{}, "", false, err2
	}
	if err1 != nil && !errors.Is(err1, os.ErrNotExist) {
		return DelegationPolicy{}, "", false, err1
	}
	switch {
	case err2 == nil && err1 == nil:
		return DelegationPolicy{}, "", false, ErrDelegationPolicyConflict
	case err2 == nil:
		policy, err := delegation.ParseDelegationPolicy(raw2, ReviewHost())
		return policy, delegation.DelegationPolicyPath, err == nil, err
	case err1 == nil:
		legacy, err := delegation.ParseReviewersPolicy(raw1, ReviewHost())
		if err != nil {
			return DelegationPolicy{}, "", false, err
		}
		policy, err := delegation.MigrateReviewersPolicy(legacy)
		return policy, delegation.ReviewersPolicyPath, err == nil, err
	}
	return DelegationPolicy{}, "", false, nil
}

// MigrateReviewersPolicyFile converts root's reviewers.json into
// delegation.json bytes; ok is false when there is nothing to convert.
func MigrateReviewersPolicyFile(files Files, root string) (out []byte, ok bool, err error) {
	if _, statErr := files.Stat(filepath.Join(InstancePath(root, delegation.DelegationPolicyPath))); statErr == nil {
		return nil, false, nil
	}
	raw, readErr := files.ReadFile(filepath.Join(InstancePath(root, delegation.ReviewersPolicyPath)))
	if errors.Is(readErr, os.ErrNotExist) {
		return nil, false, nil
	}
	if readErr != nil {
		return nil, false, readErr
	}
	legacy, err := delegation.ParseReviewersPolicy(raw, ReviewHost())
	if err != nil {
		return nil, false, err
	}
	policy, err := delegation.MigrateReviewersPolicy(legacy)
	if err != nil {
		return nil, false, err
	}
	policy.MigratedFrom = &DelegationMigration{Path: delegation.ReviewersPolicyPath, Archive: delegation.DelegationArchivePath, Digest: digestBytes(raw)}
	out, err = delegation.CanonicalDelegationPolicy(policy)
	if err != nil {
		return nil, false, err
	}
	if _, err := delegation.ParseDelegationPolicy(out, ReviewHost()); err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// DelegationArchivePath is where pose update keeps the converted schema 1 file.
func DelegationArchivePath() string { return delegation.DelegationArchivePath }

// migratedPolicyBaseline is the digest .pose/policy had before pose update
// converted reviewers.json: the directory as it is, with delegation.json in
// the place of the archived reviewers.json. It is known only while
// delegation.json is exactly the conversion of that archive, so an edited
// policy never inherits the baseline of the one it replaced.
func migratedPolicyBaseline(projectRoot string, sourceFS Files) (string, bool) {
	files := sourceFS
	dir := InstancePath(projectRoot, "policy")
	current, err := files.ReadFile(filepath.Join(InstancePath(projectRoot, delegation.DelegationPolicyPath)))
	if err != nil {
		return "", false
	}
	policy, err := delegation.ParseDelegationPolicy(current, ReviewHost())
	if err != nil || policy.MigratedFrom == nil {
		return "", false
	}
	archived, err := files.ReadFile(filepath.Join(InstancePath(projectRoot, delegation.DelegationArchivePath)))
	if err != nil || digestBytes(archived) != policy.MigratedFrom.Digest {
		return "", false
	}
	legacy, err := delegation.ParseReviewersPolicy(archived, ReviewHost())
	if err != nil {
		return "", false
	}
	again, err := delegation.MigrateReviewersPolicy(legacy)
	if err != nil {
		return "", false
	}
	again.MigratedFrom = policy.MigratedFrom
	expected, err := delegation.CanonicalDelegationPolicy(again)
	if err != nil || !bytes.Equal(expected, current) {
		return "", false
	}
	return directoryDigestReplacing(files, dir, "delegation.json", "reviewers.json", archived), true
}
