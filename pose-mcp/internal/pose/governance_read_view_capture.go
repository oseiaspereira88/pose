package pose

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	// ErrGovernanceReadViewChanged means the captured input closure changed
	// and could not be certified after a failed callback or the permitted retry.
	ErrGovernanceReadViewChanged = errors.New("pose: governance read view changed during capture")
	// ErrGovernanceReadViewUnknown means the operation could not prove the
	// completeness of its captured input closure.
	ErrGovernanceReadViewUnknown = errors.New("pose: governance read view input closure is unknown")
)

// WithGovernanceReadView runs a read-only callback against one immutable view
// and audits that view before returning. A changed view is retried once; if
// the retry changes or any required observation is unknown, the callback must
// not be used to publish a derived result. The callback must keep its outputs
// in memory; publishers write through the caller's original guarded Store only
// after this method succeeds.
func WithGovernanceReadView(s ProjectRead, producer string, run func(ProjectRead) error) error {
	if run == nil {
		return errors.New("pose: governance read view callback is required")
	}
	if producer == "" {
		return errors.New("pose: governance read view producer is required")
	}
	return captureGovernanceReads(s, producer, false, func(store ProjectRead) (bool, error) {
		return true, run(store)
	})
}

// WithGovernanceReadViewForIndexBuild allows the callback to discover whether
// the index inputs depend on a Git source revision. A missing primary HEAD is
// captured and audited as data; the callback returns true when that revision
// is semantically required by the generation it produced.
func WithGovernanceReadViewForIndexBuild(s ProjectRead, producer string, run func(ProjectRead) (requiresPrimaryRevision bool, err error)) error {
	if run == nil {
		return errors.New("pose: governance read view callback is required")
	}
	if producer == "" {
		return errors.New("pose: governance read view producer is required")
	}
	return captureGovernanceReads(s, producer, true, run)
}

// The public callbacks need a pinned reader. Keep the retry decision and
// audit independent of that reader and never reuse a failed attempt's pins.
func captureGovernanceReads(s ProjectRead, producer string, allowMissingPrimaryRevision bool, run func(ProjectRead) (bool, error)) error {
	for attempt := 0; ; attempt++ {
		s = withoutGovernanceReadView(s)
		if err := CheckInstanceLayoutVersion(s.Root); err != nil {
			return err
		}
		base, view := beginGovernanceReadView(s, allowMissingPrimaryRevision)
		captured := PinIndexes(view.bindProducer(base, producer))
		if !allowMissingPrimaryRevision {
			_, _ = captureGovernanceSourceRevision(FilesOrNative(captured.FS), captured.Root, producer)
		}
		required, callbackErr := run(captured)
		retry, err := finishGovernanceCapture(view, producer, required, callbackErr, attempt == 0)
		if !retry {
			return err
		}
		s = base
	}
}

// Failed callbacks are never retried. Audit their observations as well,
// preserving both the domain error and any independent closure failure.
func finishGovernanceCapture(view *governanceReadView, producer string, required bool, callbackErr error, mayRetry bool) (retry bool, err error) {
	if callbackErr == nil && required {
		view.operation.requirePrimaryRevision(producer)
	}
	audit := view.audit()
	changed := governanceReviewAuditChanged(audit)
	if callbackErr != nil {
		auditErr := governanceReadViewUnknownError(audit)
		if changed {
			auditErr = errors.Join(auditErr, ErrGovernanceReadViewChanged)
		}
		if auditErr == nil {
			return false, callbackErr
		}
		return false, errors.Join(callbackErr, auditErr)
	}
	if changed {
		if mayRetry {
			return true, nil
		}
		return false, ErrGovernanceReadViewChanged
	}
	return false, governanceReadViewUnknownError(audit)
}

// Summaries contain producer labels and audit reasons, excluding observed paths
// and the underlying path-bearing details of root/index resolution failures.
func governanceReadViewUnknownError(audit governanceReadViewAudit) error {
	if len(audit.UnknownProducers) > 0 {
		producers := make([]string, 0, len(audit.UnknownProducers))
		for producer := range audit.UnknownProducers {
			producers = append(producers, producer)
		}
		sort.Strings(producers)
		clip := func(value string, limit int) string {
			if len(value) <= limit {
				return value
			}
			return value[:limit-3] + "..."
		}
		var summary strings.Builder
		for i, producer := range producers {
			if i >= 8 {
				fmt.Fprintf(&summary, "; ... %d more producer(s)", len(producers)-i)
				break
			}
			if i > 0 {
				summary.WriteString("; ")
			}
			summary.WriteString(clip(producer, 128))
			summary.WriteString(": ")
			reasons := append([]string(nil), audit.UnknownProducers[producer]...)
			sort.Strings(reasons)
			for j, reason := range reasons {
				if j >= 4 {
					fmt.Fprintf(&summary, "; ... %d more reason(s)", len(reasons)-j)
					break
				}
				if j > 0 {
					summary.WriteString(" | ")
				}
				for _, prefix := range []string{"index generation could not be pinned:", "authorized roots could not be resolved:"} {
					if strings.HasPrefix(reason, prefix) {
						reason = strings.TrimSuffix(prefix, ":")
						break
					}
				}
				summary.WriteString(clip(reason, 256))
			}
		}
		detail := summary.String()
		if len(detail) > 2048 {
			detail = detail[:2045] + "..."
		}
		return fmt.Errorf("%w: %d producer(s) lack a complete observation: %s", ErrGovernanceReadViewUnknown, len(audit.UnknownProducers), detail)
	}
	return nil
}
