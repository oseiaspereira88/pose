package release

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAuditJudgesCutsAndTags(t *testing.T) {
	t.Parallel()
	none := func() []string { return nil }
	audit := Audit{
		Legacy:      func(v string) bool { return v == "v0.1.0" },
		Assignments: func() []string { return []string{"assignment"} },
		Tags:        func() ([]string, error) { return []string{"v0.1.0", "v0.2.0", "v0.6.0", "v0.7.0", "v0.8.0"}, nil },
		Cuts: func() ([]string, error) {
			return []string{"v0.1.0", "not-a-version", "v0.2.0", "v0.3.0", "v0.4.0", "v0.5.0", "v0.5.1"}, nil
		},
		Check: func(v string) ([]string, bool) {
			switch v {
			case "v0.2.0", "v0.6.0":
				return nil, true
			case "v0.4.0":
				return []string{"stale"}, false
			}
			return []string{"stale", "old"}, true
		},
		Withdrawal: func(v string) (bool, string) {
			return strings.HasPrefix(v, "v0.5"), map[string]string{"v0.5.1": "withdrawn badly"}[v]
		},
		// v0.4.0 has no manifest: it can never be taken for a passed cut.
		Untaggable: func(v string) bool { return v == "v0.3.0" || v == "v0.4.0" },
		Snapshot: func(v string) ([]string, error) {
			switch v {
			case "v0.7.0":
				return []string{"a", "b"}, nil
			case "v0.8.0":
				return nil, errors.New("gone")
			}
			return nil, nil
		},
	}
	want := []Finding{
		{Gap, "release: assignment"},
		{Passed, "release: v0.3.0 is a prepared cut that the project's version has passed; it cannot be tagged: stale; old"},
		{Gap, "release: v0.4.0 is not a sound cut: stale"},
		{Unsound, "withdrawn badly"},
		{Gap, "release: governed tag v0.7.0 has a snapshot that is not intact: a; b"},
		{Gap, "release: governed tag v0.8.0 has no manifest in its tagged tree"},
	}
	if got := audit.Findings(); !slices.Equal(got, want) {
		t.Fatalf("R1: findings\n%q\nwant\n%q", got, want)
	}

	// A lost inventory is said, and each tag is still judged without it.
	audit.Assignments = none
	audit.Cuts = func() ([]string, error) { return nil, errors.New("denied") }
	audit.Tags = func() ([]string, error) { return []string{"v0.9.0"}, errors.New("git failed") }
	want = []Finding{
		{Gap, "release: the release tags could not be listed: git failed"},
		{Gap, "release: the release inventory could not be read: denied"},
		{Gap, "release: governed tag v0.9.0 is not a sound cut in the working tree: stale; old"},
	}
	if got := audit.Findings(); !slices.Equal(got, want) {
		t.Fatalf("R1: findings of a lost inventory\n%q\nwant\n%q", got, want)
	}
}

func TestAdoptionWitness(t *testing.T) {
	t.Parallel()
	list := func(names ...string) func() ([]string, error) {
		return func() ([]string, error) { return names, nil }
	}
	only := func(held string) func(string) (bool, error) {
		return func(tag string) (bool, error) {
			if tag == "v9.0.0" {
				return false, errors.New("unreadable")
			}
			return tag == held, nil
		}
	}
	failed := func() ([]string, error) { return nil, errors.New("denied") }
	for name, tc := range map[string]struct {
		adoption  Adoption
		want, err string
	}{
		"nothing":            {Adoption{list("notes"), list("v0.1.0", "nightly"), only(""), only("")}, "", ""},
		"cut":                {Adoption{list("v0.2.0"), failed, nil, nil}, "the cut v0.2.0 in the working tree", ""},
		"tag manifest":       {Adoption{list(), list("v0.1.0", "v0.2.0"), only("v0.2.0"), only("")}, "the manifest in the tree of tag v0.2.0", ""},
		"tag policy":         {Adoption{list(), list("v0.1.0"), only(""), only("v0.1.0")}, "the adopted release policy in the tree of tag v0.1.0", ""},
		"lost inventory":     {Adoption{failed, nil, nil, nil}, "", "the release inventory could not be read: denied"},
		"failed tags":        {Adoption{list(), failed, nil, nil}, "", "the release tags could not be listed: denied"},
		"unreadable tag":     {Adoption{list(), list("v9.0.0"), only(""), nil}, "", "tag v9.0.0 could not be read: unreadable"},
		"unreadable policy":  {Adoption{list(), list("v9.0.0"), func(string) (bool, error) { return false, nil }, only("")}, "", "the release policy in the tree of tag v9.0.0 could not be read: unreadable"},
		"other names ignore": {Adoption{list(), list("nightly"), only("nightly"), only("nightly")}, "", ""},
	} {
		got, err := tc.adoption.Witness()
		text := ""
		if err != nil {
			text = err.Error()
		}
		if got != tc.want || text != tc.err {
			t.Errorf("R1 %s: %q, %q", name, got, text)
		}
	}
}

func TestWithdrawalBar(t *testing.T) {
	t.Parallel()
	is := func(v bool) func() bool { return func() bool { return v } }
	for want, state := range map[string]CutState{
		"it has no readable manifest": {is(false), nil, nil, nil},
		"it is tagged":                {is(true), is(true), nil, nil},
		"it has release events":       {is(true), is(false), is(true), nil},
		"the project's version has not passed it; it can still be tagged": {is(true), is(false), is(false), is(false)},
		"": {is(true), is(false), is(false), is(true)},
	} {
		if got := state.WithdrawalBar(); got != want {
			t.Errorf("R1: %q, want %q", got, want)
		}
	}
	w := NewWithdrawal("v0.2.0", "  shipped later ", time.Date(2027, 1, 1, 2, 0, 0, 0, time.FixedZone("", 7200)))
	if w.Reason != "shipped later" || w.WithdrawnAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("R1: %+v", w)
	}
}

func TestNextCycleAndBackfill(t *testing.T) {
	t.Parallel()
	if NextCycle("v0.3.0", "v0.2.0", false) == nil || NextCycle("v0.2.0", "v0.2.0", true) == nil || NextCycle("v0.1.9", "v0.2.0", true) == nil {
		t.Fatal("R1: a cycle opened after an unverified or a later release")
	}
	if err := NextCycle("v0.10.0", "v0.9.0", true); err != nil {
		t.Fatal(err)
	}
	rows := Backfill([]string{"v0.10.0", "v0.9.0", "v0.2.0"}, func(v string) bool { return v != "v0.2.0" }, func(v string) bool { return v == "v0.10.0" })
	got := ""
	for _, row := range rows {
		got += row.Version + "=" + row.Confidence + ":" + strings.Join(row.Gaps, ",") + ";"
	}
	if got != "v0.2.0=low:missing local fragment archive,missing manifest; publication evidence not imported;v0.9.0=medium:missing manifest; publication evidence not imported;v0.10.0=high:;" {
		t.Fatal(got)
	}
}
