package release

// Check compares a tagged cut with its historical inputs and a candidate
// with current policy. Journal diagnostics follow fragment diagnostics.
type Check struct {
	PreparationGap   func() string
	TagState         func() ([]string, bool)
	Tagged, Prepared func() []string
	Pending          func() ([]ReleaseFragment, error)
	Journal          func() (string, []string, error)
}

func (c Check) Gaps(target string, fragments []ReleaseFragment) []string {
	gaps := []string{}
	if gap := c.PreparationGap(); gap != "" {
		gaps = append(gaps, gap)
	}
	tagGaps, tagged := c.TagState()
	gaps = append(gaps, tagGaps...)
	if tagged {
		gaps = append(gaps, c.Tagged()...)
	} else {
		gaps = append(gaps, c.Prepared()...)
	}
	pending, err := c.Pending()
	if err != nil {
		gaps = append(gaps, "pending fragments could not be read: "+err.Error())
	}
	archived := map[string]bool{}
	for _, f := range fragments {
		archived[f.Spec] = true
	}
	for _, p := range pending {
		if archived[p.Spec] {
			gaps = append(gaps, "fragment exists in pending and released locations: "+p.Spec)
		}
	}
	state, issues, err := c.Journal()
	if err != nil {
		return append(gaps, err.Error())
	}
	gaps = append(gaps, issues...)
	if !tagged && state != "prepared" && state != "failed" {
		gaps = append(gaps, "the events record "+state+", and the tag "+target+" does not exist")
	}
	return gaps
}
