package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ResultProducer identifies the operation, never a file extension. Its
// contract selects the writer. No descriptor is added to a sealed document.
type ResultProducer string

const (
	DiscoveryResult        ResultProducer = "assess-discover"
	IntegrationResult      ResultProducer = "assess-integration"
	DebtResult             ResultProducer = "assess-techdebt"
	CapabilityInit         ResultProducer = "assess-init"
	CapabilityEdit         ResultProducer = "assess-update"
	CapabilityHistoryEntry ResultProducer = "assess-snapshot"
	ReportMarkdown         ResultProducer = "report"
	ReportHistory          ResultProducer = "report-history"
	HarnessEvidence        ResultProducer = "reconcile-evidence"
	SemanticFeedback       ResultProducer = "suggest-feedback"
	RecurrenceIntervention ResultProducer = "recurrence-effect"
	PortfolioResult        ResultProducer = "portfolio-projection"
	BackfillResult         ResultProducer = "release-backfill"
	StatsResult            ResultProducer = "stats"
	GateExport             ResultProducer = "gate-json"
	DocsReviewHistory      ResultProducer = "docs-review"
	ReviewRecord           ResultProducer = "review-record"
	FeedbackReport         ResultProducer = "report-limitation"
	draftContext           ResultProducer = "review-draft-context"
)

func describeOutput(class, owner, recovery string, payload []byte) ProducerOutput {
	return ProducerOutput{Class: class, Owner: owner, Recovery: recovery, Size: int64(len(payload)), Digest: sha256Prefixed(payload)}
}

// Produce returns the intended size (one line including LF for a history),
// even when creation fails. Completion concerns this write only, never the
// command verdict, validity of a claim or permission to delete the file.
func (p ResultProducer) Produce(root, target string, data []byte) (ProducerOutput, error) {
	class, recovery := "diagnostic", "regenerate-export"
	var history, exclusive bool
	perm := os.FileMode(0644)
	switch p {
	case DiscoveryResult, IntegrationResult, DebtResult, ReportMarkdown, PortfolioResult, BackfillResult, StatsResult, GateExport:
	case CapabilityInit, CapabilityEdit, ReviewRecord, FeedbackReport:
		class, recovery = "proof", "inspect-before-retry"
		exclusive = p == CapabilityInit || p == ReviewRecord
	case DocsReviewHistory, CapabilityHistoryEntry, ReportHistory, HarnessEvidence, SemanticFeedback, RecurrenceIntervention:
		class, recovery, history = "proof", "inspect-history-before-retry", true
		data = append(bytes.Clone(data), '\n')
	case draftContext:
		class, recovery, exclusive, perm = "ephemeral", "rerun-review", true, 0600
	default:
		return ProducerOutput{}, fmt.Errorf("unclassified result producer %q", p)
	}
	out := describeOutput(class, string(p), recovery, data)
	if history && (!json.Valid(data) || bytes.ContainsAny(data[:len(data)-1], "\r\n")) {
		return out, errors.New("expected one JSON history record")
	}
	var dir *os.Root
	var err error
	if p == draftContext {
		if filepath.Dir(target) != filepath.Clean(root) {
			return out, os.ErrInvalid
		}
		dir, err = os.OpenRoot(root)
	} else {
		dir, err = resultDirectory(root, target)
	}
	if err != nil {
		return out, err
	}
	defer dir.Close()
	name := filepath.Base(target)
	if history {
		err = appendHistoryLine(dir, name, data)
	} else {
		expect := PublishExpectation{}
		if exclusive {
			expect.Mode = ExpectAbsent
		}
		err = replaceResult(dir, name, data, perm, expect)
	}
	out.Complete = err == nil
	return out, err
}

func (p ResultProducer) Write(root, target string, data []byte) error {
	_, err := p.Produce(root, target, data)
	return err
}

func replaceResult(dir *os.Root, name string, data []byte, perm os.FileMode, expect PublishExpectation) error {
	prior, err := dir.Lstat(name)
	if err == nil {
		if !prior.Mode().IsRegular() {
			return ErrInstanceFileChanged
		}
		// An export must never make a private file public.
		perm &= prior.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return err
	}
	return PublishInExpecting(dir, name, data, perm, expect)
}

// Keep existing history in place. A failed close or partial append is
// uncertain. Never truncate, retry automatically, or stage on that path.
func appendHistoryLine(dir *os.Root, name string, line []byte) error {
	prior, err := dir.Lstat(name)
	flags := os.O_WRONLY | os.O_APPEND | openNonBlockFlag
	if os.IsNotExist(err) {
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil {
		return err
	} else if !prior.Mode().IsRegular() {
		return ErrInstanceFileChanged
	}
	f, err := dir.OpenFile(name, flags, 0644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !ExclusiveResidueFile(f) || (prior != nil && !os.SameFile(prior, info)) {
		return errors.Join(ErrInstanceFileChanged, err, f.Close())
	}
	n, err := f.Write(line)
	if n != len(line) {
		err = errors.Join(err, io.ErrShortWrite)
	}
	err = errors.Join(err, f.Close())
	current, statErr := dir.Lstat(name)
	if statErr != nil || !os.SameFile(info, current) {
		return errors.Join(err, statErr, ErrInstanceFileChanged)
	}
	return err
}

// All project exports, including CLI and MCP diagnostics, resolve under
// the same root. Delivery policy also follows journal relocations.
func resultDirectory(root, target string) (*os.Root, error) {
	rel, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return nil, fmt.Errorf("invalid result destination %q", target)
	}
	policy, err := LoadDeliveryPolicy(root)
	if err != nil {
		return nil, err
	}
	if policy.ResultsPath != "" {
		canonical := filepath.Clean(filepath.FromSlash(policy.ResultsPath))
		if strings.EqualFold(canonical, rel) {
			return nil, errors.New("result would overwrite results_path")
		}
		if info, err := os.Stat(filepath.Join(root, canonical)); err == nil {
			if other, err := os.Stat(target); err == nil && os.SameFile(info, other) {
				return nil, errors.New("result aliases results_path")
			}
		}
	}
	return OpenInstanceDir(root, filepath.Dir(rel), true)
}
