package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/harne8/pose-mcp/internal/core/jsoncheck"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Reader binds a single operation's document and catalogue. Full mode
// needs no catalogue lookup, even when the directory is inaccessible.
type Reader struct {
	ReadRaw    func() ([]byte, bool, error)
	SourcePath func() string
	GroupLimit int
	Members    func() ([]Member, bool, error)
}

func (r Reader) DeferredGates(settings ProjectSettings) (DeferredGatesStatus, error) {
	return DeferredGates(settings, r.GroupLimit, r.Members)
}

// Load uses the confined reader before resolving the layout-specific source.
func (r Reader) Load() (ProjectSettings, error) {
	raw, exists, err := r.ReadRaw()
	if err != nil {
		return ProjectSettings{}, err
	}
	source := r.SourcePath()
	if !exists {
		return ProjectSettings{SchemaVersion: 1}.WithSource(source), nil
	}
	settings, err := Decode(raw)
	settings = settings.WithSource(source)
	return settings, err
}

// Decode checks uniqueness, strict JSON and the document version.
func Decode(raw []byte) (ProjectSettings, error) {
	// A key given twice is refused: the last would silently win (batch
	// review settings-duplicate-key).
	if key, found := FindDuplicateJSONKey(raw); found {
		return ProjectSettings{}, fmt.Errorf("pose: %s gives %q more than once", SettingsPolicyFile, key)
	}
	var settings ProjectSettings
	if err := jsoncheck.DecodeStrictJSON(raw, &settings); err != nil {
		return ProjectSettings{}, fmt.Errorf("pose: %s is not a settings document: %w", SettingsPolicyFile, err)
	}
	if settings.SchemaVersion != 1 {
		return ProjectSettings{}, fmt.Errorf("pose: %s schema_version %d is not supported (want 1)", SettingsPolicyFile, settings.SchemaVersion)
	}
	return settings, nil
}

// FindDuplicateJSONKey reports whether an object of raw gives a key twice,
// and which: an empty key repeated is a duplicate too, never the "none"
// answer (batch round 15, settings N601).
func FindDuplicateJSONKey(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	// The document's own fields are matched by Go's decoder without case,
	// by Unicode simple folding, so two spellings of one field collide;
	// keys below them (the values map) are matched exactly, so only an exact
	// repeat collides there (batch review round 10, N1, N2).
	var walk func(fold bool) (string, bool)
	walk = func(fold bool) (string, bool) {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch d := tok.(type) {
		case json.Delim:
			switch d {
			case '{':
				seen := map[string]bool{}
				for dec.More() {
					keyTok, err := dec.Token()
					if err != nil {
						return "", false
					}
					key, _ := keyTok.(string)
					identity := key
					if fold {
						identity = simpleFoldKey(key)
					}
					if seen[identity] {
						return key, true
					}
					seen[identity] = true
					if dup, found := walk(false); found {
						return dup, true
					}
				}
				_, _ = dec.Token()
			case '[':
				for dec.More() {
					if dup, found := walk(false); found {
						return dup, true
					}
				}
				_, _ = dec.Token()
			}
		}
		return "", false
	}
	return walk(true)
}

// simpleFoldKey maps each rune to the smallest rune of its Unicode simple
// folding orbit, the equivalence encoding/json uses to match field names.
func simpleFoldKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < least {
				least = f
			}
		}
		b.WriteRune(least)
	}
	return b.String()
}

// Member describes an in-progress spec from the repository adapter.
type Member struct{ Slug, CreatedAt string }

// DeferredGatesStatus is what the deferred-gates mode reports.
type DeferredGatesStatus struct {
	Mode    string   `json:"mode"`
	Ceiling int      `json:"batch_ceiling"`
	Waiting []string `json:"waiting,omitempty"`
	Due     bool     `json:"batch_due"`
	// Review is how the waiting specs are reviewed (R3, R4).
	Review *DeferredReviewMode `json:"review,omitempty"`
}

// DeferredReviewMode is the review mode of the deferred gates: the setting,
// the mode to use, and whether the person accepts it first.
type DeferredReviewMode struct {
	Setting         string `json:"setting"`
	Mode            string `json:"mode"`
	NeedsAcceptance bool   `json:"needs_acceptance"`
	Reason          string `json:"reason"`
	Grouping        string `json:"grouping"`
	// Groups, under accumulation, are the waiting specs in the order they
	// accumulated, up to the ceiling, in groups of at most
	// review.batch_group_max_members; the caller dispatches them (review
	// round 1, F7; batch round 38, Fit116).
	Groups [][]string `json:"groups,omitempty"`
}

// AccumulationGroups cuts the specs, in accumulation order, up to ceiling,
// into groups of at most maxMembers.
func AccumulationGroups(ordered []string, ceiling, maxMembers, fallback int) [][]string {
	if maxMembers < 1 {
		maxMembers = max(1, fallback)
	}
	if ceiling > 0 && len(ordered) > ceiling {
		ordered = ordered[:ceiling]
	}
	groups := [][]string{}
	for len(ordered) > 0 {
		n := min(maxMembers, len(ordered))
		groups = append(groups, append([]string(nil), ordered[:n]...))
		ordered = ordered[n:]
	}
	return groups
}

// ProposeDeferredReviewMode resolves review.deferred_mode for the waiting
// specs: auto proposes a batch when two or more specs wait, since they share
// the batch head's validation, and per-spec for one (R3).
func ProposeDeferredReviewMode(setting, grouping string, waiting int) *DeferredReviewMode {
	mode := &DeferredReviewMode{Setting: setting, Mode: setting, Grouping: grouping}
	switch setting {
	case ReviewModeBatch:
		mode.Reason = "review.deferred_mode is batch"
	case ReviewModePerSpec:
		mode.Reason = "review.deferred_mode is per-spec"
	default:
		mode.NeedsAcceptance = true
		if waiting >= 2 {
			mode.Mode = ReviewModeBatch
			mode.Reason = fmt.Sprintf("%d specs wait and share the batch head's validation", waiting)
		} else {
			mode.Mode = ReviewModePerSpec
			mode.Reason = "one spec waits"
		}
	}
	return mode
}

// DeferredGates resolves the gate mode and, in deferred mode, the specs that
// wait for their batch review and closeout: the in-progress ones (D2).
func DeferredGates(settings ProjectSettings, fallback int, read func() ([]Member, bool, error)) (DeferredGatesStatus, error) {
	mode, err := settings.Resolve(SettingGatesMode)
	if err != nil {
		return DeferredGatesStatus{}, err
	}
	ceiling, err := settings.Resolve(SettingGatesBatchCeiling)
	if err != nil {
		return DeferredGatesStatus{}, err
	}
	n, _ := strconv.Atoi(ceiling.Value)
	status := DeferredGatesStatus{Mode: mode.Value, Ceiling: n}
	if mode.Value != GateModeDeferred {
		return status, nil
	}
	specs, present, err := read()
	if err != nil {
		return status, err
	}
	if !present {
		return status, nil
	}
	// Accumulation order: the oldest spec first, by creation date, then slug.
	sort.SliceStable(specs, func(i, j int) bool {
		if specs[i].CreatedAt != specs[j].CreatedAt {
			return specs[i].CreatedAt < specs[j].CreatedAt
		}
		return specs[i].Slug < specs[j].Slug
	})
	ordered := []string{}
	for _, spec := range specs {
		status.Waiting = append(status.Waiting, spec.Slug)
		ordered = append(ordered, spec.Slug)
	}
	sort.Strings(status.Waiting)
	status.Due = len(status.Waiting) > status.Ceiling
	reviewMode, err := settings.Resolve(SettingReviewDeferredMode)
	if err != nil {
		return status, err
	}
	grouping, err := settings.Resolve(SettingReviewBatchGrouping)
	if err != nil {
		return status, err
	}
	// Nothing waits: there is no review to propose (review round 1, F10).
	if len(status.Waiting) == 0 {
		return status, nil
	}
	status.Review = ProposeDeferredReviewMode(reviewMode.Value, grouping.Value, len(status.Waiting))
	if status.Review.Mode == ReviewModeBatch && grouping.Value == BatchGroupingAccumulate {
		status.Review.Groups = AccumulationGroups(ordered, status.Ceiling, GroupMaxMembers(settings, fallback), fallback)
	}
	return status, nil
}

// ReviewGroupLimit reports why a stored cap was set aside.
func (r Reader) ReviewGroupLimit() (int, error) {
	doc, err := r.Load()
	if err != nil {
		return r.GroupLimit, fmt.Errorf("the settings cannot be read: %w", err)
	}
	return groupLimit(doc, r.GroupLimit)
}

func GroupMaxMembers(settings ProjectSettings, fallback int) int {
	n, _ := groupLimit(settings, fallback)
	return n
}

func groupLimit(settings ProjectSettings, fallback int) (int, error) {
	value, err := settings.Resolve(SettingReviewBatchGroupMaxMembers)
	if err != nil {
		return fallback, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return fallback, fmt.Errorf("%s is %q, not a positive integer", SettingReviewBatchGroupMaxMembers, value.Value)
	}
	return n, nil
}

// MachineJobsChoice is machine.jobs as a command applies it: the mode (auto,
// all or fixed), the number when fixed, where it came from, and why a stored
// value was set aside (spec pose-machine-use-settings, batch review F2, F3).
type MachineJobsChoice struct {
	Mode    string
	N       int
	Source  string
	Problem string
	// FileUnreadable is set when the whole settings file, not machine.jobs,
	// was set aside (batch round 14, N105).
	FileUnreadable bool
}

// MachineJobs resolves machine.jobs through the operation's files. The
// value validated by Resolve is the one applied, trimmed the same way, so a
// stored value either applies or is reported as set aside.
func (r Reader) MachineJobs() MachineJobsChoice {
	settings, err := r.Load()
	if err != nil {
		return MachineJobsChoice{Mode: MachineJobsAuto, Source: "default", Problem: "the settings file cannot be read: " + err.Error(), FileUnreadable: true}
	}
	value, err := settings.Resolve(SettingMachineJobs)
	if err != nil {
		return MachineJobsChoice{Mode: MachineJobsAuto, Source: "default", Problem: err.Error()}
	}
	source := "setting machine.jobs"
	if value.Source == "default" {
		source = "default"
	}
	text := strings.TrimSpace(value.Value)
	if parsed, err := strconv.Atoi(text); err == nil {
		return MachineJobsChoice{Mode: "fixed", N: parsed, Source: source}
	}
	return MachineJobsChoice{Mode: text, Source: source}
}
