package delegation

import (
	"fmt"
	"time"
)

// AttemptRun is the ledger evidence shared by reviews and tasks.
type AttemptRun struct {
	AttemptID, SupersededBy, StartedAt, EndedAt, Adapter string
	Continues                                            bool
}

type Limits struct {
	MaxResumes  int
	MaxWallTime string
}

// ContinuationBudget charges every live run, including handoffs, against
// the opening adapter's limits. Superseded evidence is never charged twice.
func ContinuationBudget[R any](runs []R, attempt string, project func(R) AttemptRun, limits func(string) (Limits, bool)) (int, time.Duration, int, time.Duration, error) {
	var origin *AttemptRun
	count, spent := 0, time.Duration(0)
	for _, run := range runs {
		r := project(run)
		if r.AttemptID != attempt || r.SupersededBy != "" {
			continue
		}
		start, e1 := time.Parse(time.RFC3339Nano, r.StartedAt)
		end, e2 := time.Parse(time.RFC3339Nano, r.EndedAt)
		if e1 != nil || e2 != nil || end.Before(start) {
			return 0, 0, 0, 0, fmt.Errorf("invalid accumulated wall-clock evidence")
		}
		spent += end.Sub(start)
		if r.Continues {
			count++
		} else {
			origin = &r
		}
	}
	if origin == nil {
		return 0, 0, 0, 0, fmt.Errorf("pose: the first run of attempt %s is not recorded, so its continuation budget cannot be read", attempt)
	}
	config, ok := limits(origin.Adapter)
	if !ok {
		return 0, 0, 0, 0, fmt.Errorf("pose: agent %s, which opened attempt %s, is no longer configured, so its continuation budget cannot be read", origin.Adapter, attempt)
	}
	limit, total := 3, 60*time.Minute
	if config.MaxResumes > 0 {
		limit = config.MaxResumes
	}
	if config.MaxWallTime != "" {
		total, _ = time.ParseDuration(config.MaxWallTime)
	}
	return count, spent, limit, total, nil
}
