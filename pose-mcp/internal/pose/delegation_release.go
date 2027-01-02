package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// Releasing an abandoned attempt (spec
// pose-review-run-reaps-lingering-reviewer-processes R5): a dispatch that
// ends after reserving its attempt but before recording its run leaves a
// reservation without a receipt. Every later dispatch of the bundle refuses
// on it, and cancellation refused it because nothing runs. Once it is proven
// abandoned, the attempt is closed by the same records a failed run writes:
// a failed run naming the abandonment and its receipt. Nothing is deleted
// from the ledger.
//
// Proof of abandonment: a marker that is stalled with its owner proven dead.
// A reservation an earlier engine left without any marker (it reserved
// before marking) records no owner, so nothing proves it abandoned: it is
// listed once it is older than reviewOrphanReservationAge and has no
// receipt or run, and released only on the operator's explicit confirmation,
// which the recorded run states (review round 3, N2). One release runs at a
// time per attempt under a lock the operating system releases when its
// holder ends, so an interrupted release leaves nothing to take over (review
// round 5, N1). A release is idempotent: it completes with a run the
// attempt already recorded, whatever wrote it (N3), and with a receipt
// already published it only removes the stalled marker (N2).

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrAttemptNotAbandoned means the attempt is running, finished, or not
// proven abandoned.
var ErrAttemptNotAbandoned = errors.New("pose: the attempt is not an abandoned reservation")

// reviewOrphanReservationAge is how old a reservation without any marker
// must be to count as abandoned.
const reviewOrphanReservationAge = 10 * time.Minute

// ReleaseAbandonedAttempt records the failed run of an attempt whose
// dispatch ended before recording it, and removes its stalled marker. A
// stalled marker whose reservation was never published is only removed; the
// returned run is then empty.
func (op AttemptService) ReleaseAbandonedAttempt(attemptID string, now time.Time, operatorConfirmed bool) (ReviewRun, error) {
	if !validAttemptFileName(attemptID) {
		return ReviewRun{}, fmt.Errorf("%w: %q names no attempt", ErrAttemptNotAbandoned, attemptID)
	}
	// The release is one operation: every read it makes, the orphan scan's
	// included, draws from one allowance (batch round 26, inventory N703).
	s := op.begin()
	markers, _, err := (DelegationActivity{Root: s.root}).ListDelegationActive()
	if err != nil {
		return ReviewRun{}, err
	}
	var marker *DelegationActiveRun
	for i := range markers {
		if markers[i].AttemptID == attemptID {
			marker = &markers[i]
		}
	}
	if marker != nil && (marker.StalledAt == "" || marker.Liveness != LockOwnerDead) {
		return ReviewRun{}, fmt.Errorf("%w: its owner is not proven gone", ErrAttemptNotAbandoned)
	}
	dir, err := resolveDelegationActiveDir(s.root, true)
	if err != nil {
		return ReviewRun{}, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, attemptID+".release.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return ReviewRun{}, err
	}
	defer lock.Close()
	unlock, err := lockSpecTransferFile(lock)
	if err != nil {
		return ReviewRun{}, fmt.Errorf("%w: another release of it is in progress", ErrAttemptNotAbandoned)
	}
	defer unlock()
	return s.releaseAbandonedAttemptClaimed(attemptID, marker, now, operatorConfirmed)
}

func (s attemptRecoveryView) releaseAbandonedAttemptClaimed(attemptID string, marker *DelegationActiveRun, now time.Time, operatorConfirmed bool) (ReviewRun, error) {
	var reserved *DelegatedReviewAttempt
	if marker != nil {
		attempts, err := readDelegatedReviewAttempts(s.root, s.files, s.inventory, marker.BundleID)
		if err != nil {
			return ReviewRun{}, err
		}
		for i := range attempts {
			if attempts[i].AttemptID == attemptID {
				reserved = &attempts[i]
			}
		}
		if reserved == nil {
			// The dispatch ended between its marker and its reservation:
			// nothing blocks the bundle, and the marker alone is removed.
			return ReviewRun{}, removeDelegationMarker(s.root, *marker)
		}
	} else {
		if !operatorConfirmed {
			return ReviewRun{}, fmt.Errorf("%w: it has no marker, so nothing proves its dispatch ended; if no dispatch of it is running, confirm with --confirm-abandoned", ErrAttemptNotAbandoned)
		}
		orphans, _, err := s.orphans(now)
		if err != nil {
			return ReviewRun{}, err
		}
		for i := range orphans {
			if orphans[i].AttemptID == attemptID {
				reserved = &orphans[i]
			}
		}
		if reserved == nil {
			return ReviewRun{}, fmt.Errorf("%w: no stalled marker and no reservation older than %s without a receipt", ErrAttemptNotAbandoned, reviewOrphanReservationAge)
		}
	}
	if _, err := os.Lstat(attemptReceiptPath(s.root, *reserved)); err == nil {
		// A release that stopped after the receipt completes by removing
		// the stalled marker; with no marker there is nothing to release.
		if marker != nil {
			receipt, err := s.runs.readAttemptReceipt(*reserved)
			if err != nil {
				return ReviewRun{}, err
			}
			run, err := s.runs.LoadProvenanceReviewRun(receipt.RunID)
			if err != nil {
				return ReviewRun{}, err
			}
			return run, removeDelegationMarker(s.root, *marker)
		}
		return ReviewRun{}, fmt.Errorf("%w: it already has a receipt", ErrAttemptNotAbandoned)
	} else if !errors.Is(err, os.ErrNotExist) {
		return ReviewRun{}, fmt.Errorf("the receipt of %s cannot be inspected: %w", attemptID, err)
	}
	run := abandonmentRun(*reserved, marker)
	candidate, _ := identifiedReviewRun(run, nil)
	// A run the attempt already recorded, by its dispatch or by a release
	// interrupted before the receipt, completes the attempt; no second run
	// is written for it.
	recorded, found, err := recordedAttemptRun(s.runs.ReadReviewRuns, *reserved, candidate.RunID)
	if err != nil {
		return ReviewRun{}, err
	}
	if !found {
		if recorded, err = s.record(run, nil); err != nil {
			return ReviewRun{}, err
		}
	}
	if err := finishDelegatedReviewAttempt(s.root, *reserved, recorded); err != nil {
		return recorded, err
	}
	if marker != nil {
		return recorded, removeDelegationMarker(s.root, *marker)
	}
	return recorded, nil
}

// abandonmentRun is the failed run a release records for reserved. Its
// content is deterministic (no reading of the clock), so a release
// interrupted between the run's witness and its record records the same run
// again and completes it (review round 14, N5).
func abandonmentRun(reserved DelegatedReviewAttempt, marker *DelegationActiveRun) ReviewRun {
	run := ReviewRun{SchemaVersion: 1, Scope: reserved.Scope, BundleID: reserved.BundleID, BundleDigest: reserved.BundleDigest,
		Kind: ReviewBriefKindReview, Adapter: reserved.Adapter, Reason: reserved.Reason, AttemptID: reserved.AttemptID,
		StartedAt: reserved.ReservedAt, EndedAt: reserved.ReservedAt, ExitCode: -1, Purpose: DelegationPurposeReview, Status: ReviewRunFailed}
	if marker != nil {
		run.Kind, run.Purpose, run.Label, run.Round, run.StartedAt, run.EndedAt = delegation.DelegationKindForPurpose(marker.Purpose), marker.Purpose, marker.Label, marker.Round, marker.StartedAt, marker.StalledAt
		run.Failure = DelegationAbandonedCause + " (stalled at " + marker.StalledAt + "); released by pose delegate cancel"
		run.Group = marker.Group
		if marker.ContinuesFrom != "" {
			round := marker.Round
			if round < 1 {
				round = 1
			}
			run.Thread = &ReviewThread{Round: round, Mode: ReviewThreadContinued, From: marker.ContinuesFrom}
		}
	} else {
		run.Failure = DelegationAbandonedCause + " (reservation of " + reserved.ReservedAt + " with no marker, left by an earlier engine); released by pose delegate cancel on the operator's confirmation"
	}
	return run
}

// withoutOwnWitness drops the loss of the release's own run, a witness whose
// record an interrupted release did not publish yet: recording it again
// completes it.
func withoutOwnWitness(lost []string, runID string) []string {
	var out []string
	for _, l := range lost {
		if runID != "" && strings.HasPrefix(l, "witnessed run "+runID+":") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// recordedAttemptRun finds the latest run recorded for attempt a. own is the
// run the release would record, whose own missing record is not an unknown.
func recordedAttemptRun(readRuns reviewRunsReader, a DelegatedReviewAttempt, own string) (ReviewRun, bool, error) {
	runs, lost, err := readRuns(a.BundleID)
	if err != nil {
		return ReviewRun{}, false, err
	}
	if lost = withoutOwnWitness(lost, own); len(lost) > 0 {
		// An unreadable run may be this release's: the history is unknown,
		// and the release does not write another (review round 4, N3).
		return ReviewRun{}, false, fmt.Errorf("the run history of %s is incomplete, so an earlier release cannot be ruled out: %s", a.BundleID, strings.Join(lost, "; "))
	}
	var latest *ReviewRun
	for i := range runs {
		if runs[i].AttemptID == a.AttemptID && (latest == nil || runs[i].EndedAt > latest.EndedAt) {
			latest = &runs[i]
		}
	}
	if latest == nil {
		return ReviewRun{}, false, nil
	}
	return *latest, true, nil
}

// orphanReservations lists the reservations left without a receipt or a
// marker, older than reviewOrphanReservationAge, and
// says which reservations or receipts it could not read (review round 3, N3).
func (s reservationHistory) orphanReservations(now time.Time) ([]DelegatedReviewAttempt, []string, error) {
	base := filepath.Join(InstancePath(s.root, reviewAttemptDir))
	dirs, dirsTruncated, err := readDirBounded(base, reviewOrphanScanMaxEntries)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	markers, markerLost, err := s.listDelegationActive()
	if err != nil {
		return nil, nil, err
	}
	if len(markerLost) > 0 {
		// An unreadable marker may be a live attempt's: nothing is known to
		// have no marker (review round 6, N1).
		return nil, append([]string{"abandoned reservations cannot be determined while an active marker is unreadable"}, markerLost...), nil
	}
	marked := map[string]bool{}
	for _, m := range markers {
		marked[m.AttemptID] = true
	}
	runs, runLost, err := s.readReviewRuns("")
	if err != nil {
		return nil, nil, err
	}

	// A recorded run does not finish an attempt, its receipt does: a
	// reservation whose run was recorded without a receipt still blocks and
	// is released with that run (review round 5, N3).
	_ = runs
	var out []DelegatedReviewAttempt
	var lost []string
	budget := reviewInventory(s.files, s.inventory)
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		entries, truncated, err := readDirBounded(filepath.Join(base, d.Name()), reviewOrphanScanMaxEntries)
		if err != nil {
			lost = append(lost, "the reservations in "+d.Name()+" could not be listed: "+err.Error())
			continue
		}
		if truncated {
			lost = append(lost, fmt.Sprintf("the reservations in %s exceed %d entries; the rest were not read", d.Name(), reviewOrphanScanMaxEntries))
		}
		for _, e := range entries {
			if IsPublisherStaging(e.Name()) || !strings.HasSuffix(e.Name(), ".json") || strings.HasSuffix(e.Name(), ".result.json") {
				continue
			}
			var a DelegatedReviewAttempt
			if err := readLedgerJSONBudgetIn(s.files, filepath.Join(base, d.Name(), e.Name()), &a, budget); err != nil {
				lost = append(lost, "the reservation "+d.Name()+"/"+e.Name()+" could not be read: "+err.Error())
				continue
			}
			if a.AttemptID != attemptIdentity(a) {
				lost = append(lost, "the reservation "+d.Name()+"/"+e.Name()+" does not match its identity")
				continue
			}
			if marked[a.AttemptID] {
				continue
			}
			if _, err := os.Lstat(attemptReceiptPath(s.root, a)); err == nil {
				continue
			} else if !errors.Is(err, os.ErrNotExist) {
				lost = append(lost, "the receipt of "+a.AttemptID+" could not be inspected: "+err.Error())
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, a.ReservedAt)
			if err != nil || now.Sub(at) < reviewOrphanReservationAge {
				continue
			}
			out = append(out, a)
		}
	}
	if dirsTruncated {
		lost = append(lost, fmt.Sprintf("the attempt directories exceed %d entries; the rest were not read", reviewOrphanScanMaxEntries))
	}
	// Without the whole run history nothing is known to have no run, except
	// the loss of an orphan's own abandonment run an interrupted release left
	// before its record (review round 14, N5).
	for _, a := range out {
		own, _ := identifiedReviewRun(abandonmentRun(a, nil), nil)
		runLost = withoutOwnWitness(runLost, own.RunID)
	}
	if len(runLost) > 0 {
		return nil, append([]string{"abandoned reservations cannot be determined while the run history is incomplete"}, runLost...), nil
	}
	return out, lost, nil
}

// reviewOrphanScanMaxEntries bounds each directory the orphan scan lists
// (review round 10, N2).
const reviewOrphanScanMaxEntries = 10000

// readDirBounded lists at most max entries of dir and says whether more exist.
func readDirBounded(dir string, max int) ([]os.DirEntry, bool, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	entries, err := f.ReadDir(max + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if len(entries) > max {
		return entries[:max], true, nil
	}
	return entries, false, nil
}

func removeDelegationMarker(projectRoot string, marker DelegationActiveRun) error {
	dir, err := resolveDelegationActiveDir(projectRoot, false)
	if err != nil {
		return err
	}
	for _, p := range []string{filepath.Join(dir, marker.AttemptID+".json"), stallClaimPath(dir, marker), cancelRequestPath(dir, marker)} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

type reservationHistory struct {
	listDelegationActive func() ([]DelegationActiveRun, []string, error)
	readReviewRuns       func(bundleID string) ([]ReviewRun, []string, error)
	root                 string
	files                Files
	inventory            *reviewInventoryBudget
}

func reservationHistoryFor(s ProjectRead) reservationHistory { return historySource(s).reservations() }

func (s runHistorySource) reservations() reservationHistory {
	runs := reviewRunsForScan(s, nil)
	return reservationHistory{
		listDelegationActive: (DelegationActivity{Root: s.ledger.root}).ListDelegationActive,
		readReviewRuns:       runs.ReadReviewRuns,
		root:                 s.ledger.root,
		files:                s.ledger.files,
		inventory:            s.inventory,
	}
}
