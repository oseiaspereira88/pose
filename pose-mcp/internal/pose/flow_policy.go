package pose

import (
	"errors"
	"io/fs"
	"sort"
	"strconv"
	"time"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

type FlowQueue struct {
	Policy     string   `json:"policy"`
	Waiting    []string `json:"waiting"`
	OldestDays *int     `json:"oldest_days"`
	Reasons    []string `json:"wait_reasons"`
	UnknownAge int      `json:"unknown_age"`
}

func (s Store) FlowQueue(settings cfg.ProjectSettings, gates cfg.DeferredGatesStatus, now time.Time) (FlowQueue, error) {
	q := FlowQueue{Waiting: []string{}, Reasons: []string{}}
	policy, err := settings.Resolve(cfg.SettingFlowPolicy)
	if err != nil {
		return q, err
	}
	q.Policy = policy.Value
	limit, err := settings.Resolve(cfg.SettingFlowAge)
	if err != nil {
		return q, err
	}
	days, _ := strconv.Atoi(limit.Value)
	limit, err = settings.Resolve(cfg.SettingFlowWIP)
	if err != nil {
		return q, err
	}
	maxWIP, _ := strconv.Atoi(limit.Value)
	if _, err := s.fsys().Stat(InstancePath(s.Root, "specs")); errors.Is(err, fs.ErrNotExist) {
		return q, nil
	}
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return q, err
	}
	specs, err := Specs(s).List("in-progress", "")
	if err != nil {
		return q, err
	}
	for _, sp := range specs {
		if q.Policy != "batched" {
			full, err := Specs(s).Get(sp.Slug)
			if err != nil {
				return q, err
			}
			if !phaseTasksDone(full.Body) {
				continue
			}
		}
		q.Waiting = append(q.Waiting, sp.Slug)
		start, err := time.Parse(time.DateOnly, sp.CreatedAt)
		if err != nil || start.After(now) {
			q.UnknownAge++
			continue
		}
		age := int(now.UTC().Sub(start) / (24 * time.Hour))
		if q.OldestDays == nil || age > *q.OldestDays {
			q.OldestDays = &age
		}
	}
	sort.Strings(q.Waiting)
	if q.Policy == "batched" {
		if gates.Due {
			q.Reasons = append(q.Reasons, "batch_ceiling")
		}
		if q.OldestDays != nil && *q.OldestDays > days {
			q.Reasons = append(q.Reasons, "batch_max_age_days")
		}
	}
	if q.Policy == "continuous" && len(q.Waiting) > maxWIP {
		q.Reasons = append(q.Reasons, "review_wip")
	}
	if q.Policy == "sequential" && len(q.Waiting) > 0 {
		q.Reasons = append(q.Reasons, "sequential_review")
	}
	return q, nil
}
