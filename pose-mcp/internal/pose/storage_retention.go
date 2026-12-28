package pose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrRetentionProfile = errors.New("storage: profile must be essential, balanced or audit")

type RetentionOptions struct {
	Profile string
	Scope   string
}

// Reached counts elapsed calendar windows, never disposable files.
// A nil window means the scenario has no time-based expiry.
type RetentionWindow struct {
	Days    *int       `json:"minimum_days"`
	Reached int        `json:"minimum_reached"`
	Waiting int        `json:"waiting"`
	Next    *time.Time `json:"next_utc,omitempty"`
}

type RetentionForecast struct {
	Profile  string          `json:"profile"`
	Evidence RetentionWindow `json:"evidence_scopes"`
	Logs     RetentionWindow `json:"verified_logs"`
}

type RetentionReport struct {
	CountBasis      string              `json:"count_basis"`
	ScopeClosed     *time.Time          `json:"closed_at_utc,omitempty"`
	Schema          int                 `json:"schema_version"`
	Project         string              `json:"project_id"`
	Revision        string              `json:"revision"`
	AsOf            time.Time           `json:"as_of_utc"`
	Scope           string              `json:"scope,omitempty"`
	Source          string              `json:"policy_source"`
	PolicyDigest    string              `json:"policy_digest"`
	ReferenceDigest string              `json:"reference_digest"`
	Simulation      bool                `json:"simulation_only"`
	Complete        bool                `json:"complete"`
	Losses          map[string]int      `json:"losses"`
	Protected       *StorageBytes       `json:"project_protected_unique"`
	Eligible        int                 `json:"eligible_files"`
	Guarantees      []string            `json:"guarantees"`
	Exceptions      []string            `json:"exceptions"`
	Events          []string            `json:"calendar_inputs"`
	Suspended       int                 `json:"suspended_specs"`
	Unknown         int                 `json:"unknown_clocks"`
	Profiles        []RetentionForecast `json:"profiles"`
	Reasons         []StorageReason     `json:"reasons,omitempty"`
}

func retentionDeadline(now time.Time, days int, events ...time.Time) (time.Time, bool) {
	if days <= 0 || len(events) == 0 {
		return time.Time{}, false
	}
	var last time.Time
	for _, at := range events {
		if at.IsZero() || at.After(now) || at.Before(last) {
			return time.Time{}, false
		}
		last = at
	}
	return last.UTC().AddDate(0, 0, days), true
}

func (w *RetentionWindow) observe(now time.Time, at time.Time) {
	if w.Days == nil {
		return
	}
	deadline, ok := retentionDeadline(now, *w.Days, at)
	if !ok {
		return
	}
	if !now.Before(deadline) {
		w.Reached++
		return
	}
	w.Waiting++
	if w.Next == nil || deadline.Before(*w.Next) {
		w.Next = &deadline
	}
}

func (g *storageReferences) forecast(now time.Time, opt RetentionOptions) (RetentionReport, error) {
	r := RetentionReport{
		Schema: 1, Project: g.project, Scope: opt.Scope, Source: "existing-contracts", AsOf: now.UTC(),
		PolicyDigest: g.policy, ReferenceDigest: g.digest, Protected: g.inventory.ProtectedUnique,
		Simulation: true, Losses: map[string]int{}, Guarantees: []string{"verify-decision", "audit-original-bytes", "reproduce-when-promised"},
		Events:     []string{"spec.completed_at", "verified-run.ended_at"},
		Exceptions: []string{"original-commitments", "open-obligations", "explicit-holds", "unverified-clocks", "knowledge-and-report-history", "no-expiry-adopted"},
	}
	if g.inventory.Git != nil {
		r.Revision = g.inventory.Git.Head.Commit
	}
	if g.declared {
		r.Source = "existing-contracts+shared-protections"
	}
	for code, n := range g.losses {
		r.Losses[code] = n
	}
	if opt.Scope != "" {
		if _, ok := g.scopes[opt.Scope]; !ok {
			return RetentionReport{}, fmt.Errorf("storage: scope unavailable, use a local spec, roadmap or milestone reference")
		}
		var complete bool
		r.Reasons, complete = g.explain(opt.Scope)
		if !complete {
			r.Losses["explanation-limit"]++
		}
	}
	for _, scenario := range []struct {
		name           string
		evidence, logs int
	}{{"essential", 30, 7}, {"balanced", 90, 30}, {"audit", 0, 0}} {
		if opt.Profile != "" && opt.Profile != scenario.name {
			continue
		}
		f := RetentionForecast{Profile: scenario.name}
		if scenario.evidence > 0 {
			f.Evidence.Days = &scenario.evidence
			f.Logs.Days = &scenario.logs
		}
		r.Profiles = append(r.Profiles, f)
	}
	if len(r.Profiles) == 0 {
		return RetentionReport{}, ErrRetentionProfile
	}
	// The calendar is a lower bound assuming no later mandatory event.
	// No verified consolidation or release record is yet adopted. The
	// effective clock therefore stays blocked even after this minimum.
	for id, c := range g.scopes {
		if opt.Scope != "" && id != opt.Scope {
			continue
		}
		if strings.HasPrefix(id, "spec:") {
			if discoveryState(c.status) == "active" {
				r.Suspended++
				continue
			}
			at, err := time.Parse(time.DateOnly, c.closed)
			if c.status != "done" || err != nil || at.After(now) {
				r.Unknown++
			} else {
				if id == opt.Scope {
					r.ScopeClosed = &at
				}
				for i := range r.Profiles {
					r.Profiles[i].Evidence.observe(now, at)
				}
			}
		}
		for _, at := range c.logs {
			if at.IsZero() || at.After(now) {
				r.Unknown++
				continue
			}
			for i := range r.Profiles {
				r.Profiles[i].Logs.observe(now, at)
			}
		}
	}
	r.Complete = len(r.Losses) == 0
	r.CountBasis = "partial"
	if r.Complete {
		r.CountBasis = "observed"
	}
	return r, nil
}

// StorageRetention cannot select or persist a policy. Incomplete readings
// are returned with explicit losses so callers can inspect the blockers.
func StorageRetention(ctx context.Context, root string, opt RetentionOptions) (RetentionReport, error) {
	if opt.Profile != "" && opt.Profile != "essential" && opt.Profile != "balanced" && opt.Profile != "audit" {
		return RetentionReport{}, ErrRetentionProfile
	}
	g, err := storageReferenceView(ctx, root)
	if err != nil {
		return RetentionReport{}, err
	}
	return g.forecast(engineEffects().Now().UTC(), opt)
}
