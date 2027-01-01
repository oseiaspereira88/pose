package pose

// Implementer self-review (spec pose-implementer-self-review). The engine
// gives the implementer the guide of a pass, reads the cycles the
// implementer recorded in the spec's execution log and compares the rounds of
// separate review the specs took. A recorded cycle is the implementer's
// declaration: no approval, seal or closeout reads it.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

// Values of a recorded cycle.
const (
	SelfReviewSessionSame    = "same"
	SelfReviewSessionNew     = "new"
	SelfReviewSessionUnknown = "unknown"
	SelfReviewStopClean      = "clean"
	SelfReviewStopStalled    = "stalled"
)

// Groups of the comparison that are not a session kind.
const (
	SelfReviewGroupMixed           = "mixed"
	SelfReviewGroupRecorded        = "recorded"
	SelfReviewGroupAfterFirstRound = "after-first-round"
	SelfReviewGroupNone            = "none"
)

const (
	SelfReviewGuideSchema  = "pose.review.self/v1"
	SelfReviewReportSchema = "pose.review.self-report/v1"
)

// errReviewPolicyOff is a project that asks for no review.
var errReviewPolicyOff = errors.New("pose: review policy is absent or disabled")

// SelfReviewRecord is one cycle: the passes made before one seal, or before
// the spec was left waiting for its batch.
type SelfReviewRecord struct {
	At       time.Time `json:"at"`
	Session  string    `json:"session"`
	Passes   int       `json:"passes"`
	Findings int       `json:"findings"`
	Fixed    int       `json:"fixed"`
	Stop     string    `json:"stop"`
}

// Line is the execution-log bullet of the record.
func (r SelfReviewRecord) Line() string {
	return fmt.Sprintf("- self-review: at=%s session=%s passes=%d findings=%d fixed=%d stop=%s",
		r.At.UTC().Format(time.RFC3339), r.Session, r.Passes, r.Findings, r.Fixed, r.Stop)
}

var selfReviewLine = regexp.MustCompile(`(?i)^\s*[-*]\s*self-review\s*:\s*(.*)$`)

// The headings as the template writes them, a translation after them included.
var (
	selfReviewValidation = regexp.MustCompile(`(?i)^##\s+(\d+\.\s*)?validation\b`)
	selfReviewLog        = regexp.MustCompile(`(?i)^###\s+execution log\b`)
)

// ParseSelfReviewRecords reads the cycles in the `### Execution log` of a
// spec's Validation section. A line there that opens as a record and is not
// one, and a record written anywhere else, are reported and never counted.
// Fenced blocks are examples and are not read.
func ParseSelfReviewRecords(body string) (records []SelfReviewRecord, problems []string) {
	inValidation, inLog, fence := false, false, ""
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inValidation, inLog = selfReviewValidation.MatchString(line), false
			continue
		}
		if strings.HasPrefix(line, "### ") {
			inLog = inValidation && selfReviewLog.MatchString(line)
			continue
		}
		match := selfReviewLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		record, err := parseSelfReviewFields(match[1])
		if !inLog {
			if err == nil {
				problems = append(problems, fmt.Sprintf("self-review record %q is outside the Execution log and is not counted", quoteLedgerText(trimmed)))
			}
			continue
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("self-review record %q: %v", quoteLedgerText(trimmed), err))
			continue
		}
		records = append(records, record)
	}
	return records, problems
}

func parseSelfReviewFields(text string) (SelfReviewRecord, error) {
	values := map[string]string{}
	for _, field := range strings.Fields(text) {
		key, value, ok := strings.Cut(field, "=")
		if !ok || value == "" {
			return SelfReviewRecord{}, fmt.Errorf("%q is not key=value", field)
		}
		if _, repeated := values[key]; repeated {
			return SelfReviewRecord{}, fmt.Errorf("%s is given twice", key)
		}
		values[key] = value
	}
	take := func(key string) (string, error) {
		value, ok := values[key]
		if !ok {
			return "", fmt.Errorf("%s is missing", key)
		}
		delete(values, key)
		return value, nil
	}
	var record SelfReviewRecord
	at, err := take("at")
	if err != nil {
		return record, err
	}
	if record.At, err = time.Parse(time.RFC3339, at); err != nil {
		return record, fmt.Errorf("at is %q, not an RFC 3339 time", at)
	}
	if record.Session, err = take("session"); err != nil {
		return record, err
	}
	switch record.Session {
	case SelfReviewSessionSame, SelfReviewSessionNew, SelfReviewSessionUnknown:
	default:
		return record, fmt.Errorf("session is %q; use same, new or unknown", record.Session)
	}
	for _, count := range []struct {
		key string
		to  *int
		min int
	}{{"passes", &record.Passes, 1}, {"findings", &record.Findings, 0}, {"fixed", &record.Fixed, 0}} {
		value, err := take(count.key)
		if err != nil {
			return record, err
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < count.min {
			return record, fmt.Errorf("%s is %q, not an integer of at least %d", count.key, value, count.min)
		}
		*count.to = n
	}
	if record.Fixed > record.Findings {
		return record, fmt.Errorf("fixed is %d, above the %d findings", record.Fixed, record.Findings)
	}
	if record.Stop, err = take("stop"); err != nil {
		return record, err
	}
	if record.Stop != SelfReviewStopClean && record.Stop != SelfReviewStopStalled {
		return record, fmt.Errorf("stop is %q; use clean or stalled", record.Stop)
	}
	for key := range values {
		return record, fmt.Errorf("%s is not a field of the record", key)
	}
	return record, nil
}

// SelfReviewItem is one thing a pass answers with evidence.
type SelfReviewItem struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	Kind  string   `json:"kind,omitempty"`
	Rules []string `json:"rules,omitempty"`
}

// SelfReviewGuide is what one pass covers, read before any seal.
type SelfReviewGuide struct {
	Schema string `json:"schema"`
	Scope  string `json:"scope"`
	// Mode is review.self_review as this project resolves it.
	Mode string `json:"mode"`
	// Round is the delegated round the next seal opens; 0 without a policy.
	Round        int                 `json:"round"`
	Requirements []SelfReviewItem    `json:"requirements"`
	Criteria     []SelfReviewItem    `json:"criteria"`
	Files        []string            `json:"files"`
	OpenFindings []ReviewOpenFinding `json:"open_findings"`
	Sweeps       []SelfReviewItem    `json:"sweeps"`
	Steps        []string            `json:"steps"`
	SealBlockers []string            `json:"seal_blockers"`
	Warnings     []string            `json:"warnings"`
	RecordLine   string              `json:"record_line"`
}

// selfReviewSweeps are the defect classes delegated review rounds kept finding in
// work its implementer had called done.
var selfReviewSweeps = []SelfReviewItem{
	{ID: "partial-requirement", Text: "Is any requirement met only for the common case, or in only one of the places it names?"},
	{ID: "swallowed-error", Text: "Is any error, failed read or partial result dropped, or taken for an empty or successful one?"},
	{ID: "test-off-path", Text: "Does each new test run the path a user runs, and fail when the fix is taken out?"},
	{ID: "stale-document", Text: "Do help, manuals, translations and the spec say what the code does now?"},
}

var selfReviewSteps = []string{
	"Commit the change with its POSE-Spec trailer and run `pose index`: the guide lists only attributed commits.",
	"Answer every requirement, criterion, open finding and sweep with evidence: a file and line, a test or a command you ran. An answer without evidence is not an answer.",
	"Fix what is worth fixing now, validate again and make another pass over the fix and what it affects.",
	"Stop as clean after one pass over the whole spec that finds nothing worth fixing.",
	"Stop as stalled when a finding returns after its fix, or two passes in a row leave as many findings open; then show the person what is stuck.",
	"Add the record line, with its values, to `### Execution log`, under the spec's Validation. It prepares the separate review and never replaces it.",
}

// SelfReviews reads the guide of a pass and the comparison of what followed.
type SelfReviews struct {
	root       string
	specs      specapi.Catalogue
	prepare    func(string) (ReviewBundle, error)
	readiness  func(ReviewBundle) []string
	roundOf    func(ReviewBundle) (ReviewRound, error)
	archive    ReviewArchive
	loadBundle func(string) (ReviewBundle, error)
	settings   settingapi.Reader
}

// SelfReviewsOf binds the readers of one operation.
func SelfReviewsOf[S readInput](input S) SelfReviews {
	s := projectRead(input)
	return SelfReviews{root: s.Root, specs: Specs(s), prepare: Bundles(s).PrepareReviewBundle, readiness: Sealer(s).ReadinessBlockers,
		roundOf: Rounds(s).ReviewRoundOf, archive: ReviewArchiveFor(s), loadBundle: Evidence(s).LoadReviewBundle, settings: SettingsReader(s)}
}

// ReadinessBlockers are the declaration findings a seal of bundle would
// refuse, read without sealing.
func (s BundleSealer) ReadinessBlockers(bundle ReviewBundle) []string {
	return sealReadinessBlockers(s.evidence.root, s.evidence.files, s.scopeSpecs, s.integrity, bundle)
}

// Guide is the guide of a pass over the spec ref names. It writes nothing
// and needs no sealed bundle.
func (s SelfReviews) Guide(ref string, now time.Time) (SelfReviewGuide, error) {
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return SelfReviewGuide{}, err
	}
	if scope.Kind != "spec" {
		return SelfReviewGuide{}, fmt.Errorf("pose: a self-review covers a spec, not %s", ref)
	}
	settings, err := s.settings.Load()
	if err != nil {
		return SelfReviewGuide{}, err
	}
	mode, err := settings.Resolve(settingapi.SettingReviewSelf)
	if err != nil {
		return SelfReviewGuide{}, err
	}
	spec, err := s.specs.Get(scope.Slug)
	if err != nil {
		return SelfReviewGuide{}, err
	}
	bundle, err := s.prepare(scope.String())
	// The workflows ask for the pass by default, so a project without a review
	// policy still gets what does not come from a review plan.
	planless := errors.Is(err, errReviewPolicyOff)
	if err != nil && !planless {
		return SelfReviewGuide{}, err
	}
	var round ReviewRound
	blockers := []string{}
	if !planless {
		if round, err = s.roundOf(bundle); err != nil {
			return SelfReviewGuide{}, err
		}
		blockers = append(append(blockers, bundle.Blockers...), s.readiness(bundle)...)
	}
	guide := SelfReviewGuide{Schema: SelfReviewGuideSchema, Scope: scope.String(), Mode: mode.Value, Round: round.Number,
		Requirements: selfReviewRequirements(spec.Body), Criteria: []SelfReviewItem{}, Files: []string{},
		OpenFindings: append([]ReviewOpenFinding{}, round.Open...), Sweeps: selfReviewSweeps, Steps: selfReviewSteps,
		SealBlockers: append([]string{}, uniqueSorted(blockers)...),
		Warnings:     append([]string{}, bundle.Warnings...),
		RecordLine:   SelfReviewRecord{At: now, Session: SelfReviewSessionUnknown, Passes: 1, Stop: SelfReviewStopClean}.Line()}
	for _, c := range bundle.Payload.Plan.Criteria {
		guide.Criteria = append(guide.Criteria, SelfReviewItem{ID: c.ID, Text: c.Description, Kind: ReviewCriterionKind(c), Rules: c.Rules})
	}
	guide.Files = selfReviewFiles(s.root, bundle.Payload.Subject.Entries)
	_, malformed := ParseSelfReviewRecords(spec.Body)
	guide.Warnings = append(guide.Warnings, malformed...)
	if round.Broken != "" {
		guide.Warnings = append(guide.Warnings, round.Broken)
	}
	if planless {
		guide.Warnings = append(guide.Warnings, "review policy is absent or disabled: the guide has no criteria, files or seal blockers; take the files from the diff")
	} else if len(guide.Files) == 0 {
		guide.Warnings = append(guide.Warnings, "no committed change is attributed to this spec yet: commit it with the POSE-Spec trailer and run `pose index`")
	}
	return guide, nil
}

// selfReviewFiles are the paths of the subject. It names instance files as
// layout 1 does; the reader opens them where this project keeps them.
func selfReviewFiles(root string, entries []ReviewBundleSubjectEntry) []string {
	paths := []string{}
	for _, e := range entries {
		paths = append(paths, SpellInLayout(entryPath(e), InstanceLayoutVersion(root)))
	}
	return append([]string{}, uniqueSorted(paths)...)
}

// selfReviewRequirements are the requirements a spec declares, each with the
// lines that continue it.
func selfReviewRequirements(body string) []SelfReviewItem {
	items := []SelfReviewItem{}
	open := false
	for _, line := range strings.Split(markdownLevelTwoSections(body)["requirements"], "\n") {
		trimmed := strings.TrimSpace(line)
		if match := specapi.RequirementLineRE.FindStringSubmatch(line); match != nil {
			items = append(items, SelfReviewItem{ID: match[1], Text: match[3]})
			open = true
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || !strings.HasPrefix(line, " ") {
			open = false
			continue
		}
		if open {
			last := &items[len(items)-1]
			last.Text = strings.TrimSpace(last.Text + " " + trimmed)
		}
	}
	return items
}

// SelfReviewGroup is one group of the comparison.
type SelfReviewGroup struct {
	Group string `json:"group"`
	// Specs had at least one concluded delegated round; Waiting recorded a
	// cycle and had none yet, and enters no measure.
	Specs   int `json:"specs"`
	Waiting int `json:"waiting"`
	// FirstRoundApproved counts the specs approved in their first round.
	FirstRoundApproved int `json:"first_round_approved"`
	// Approved counts the specs with an approving round; the rounds to
	// approval are over them alone.
	Approved int `json:"approved"`
	// They are null when none was approved, never a zero.
	RoundsToApprovalMedian *float64 `json:"rounds_to_approval_median"`
	RoundsToApprovalMean   *float64 `json:"rounds_to_approval_mean"`
	// Blocking findings are those a round left open.
	FirstRoundBlocking int `json:"first_round_blocking"`
	Blocking           int `json:"blocking"`
	rounds             []int
}

// SelfReviewReport compares specs by what they recorded before their first
// delegated round.
type SelfReviewReport struct {
	Schema      string            `json:"schema"`
	Groups      []SelfReviewGroup `json:"groups"`
	Limitations []string          `json:"limitations"`
	Problems    []string          `json:"problems"`
}

var selfReviewLimitations = []string{
	"The groups differ in size, risk and period: a difference between them is an indication, not an effect.",
	"The session kind and the counts are what the implementer declared.",
	"Only rounds of a delegated review with a recorded run are counted.",
}

type selfReviewRound struct {
	bundle      string
	attestation ReviewAttestation
}

// Report builds the comparison.
func (s SelfReviews) Report() (SelfReviewReport, error) {
	report := SelfReviewReport{Schema: SelfReviewReportSchema, Limitations: selfReviewLimitations, Problems: []string{}}
	rounds, problems, err := s.roundsBySpec()
	if err != nil {
		return report, err
	}
	report.Problems = append(report.Problems, problems...)
	groups := map[string]*SelfReviewGroup{}
	order := []string{SelfReviewSessionSame, SelfReviewSessionNew, SelfReviewSessionUnknown, SelfReviewGroupMixed, SelfReviewGroupRecorded, SelfReviewGroupAfterFirstRound, SelfReviewGroupNone}
	for _, name := range order {
		groups[name] = &SelfReviewGroup{Group: name}
	}
	_, err = s.specs.Visit(func(spec Spec) error {
		records, bad := ParseSelfReviewRecords(spec.Body)
		for _, problem := range bad {
			report.Problems = append(report.Problems, "spec:"+spec.Slug+": "+problem)
		}
		taken := rounds[spec.Slug]
		if len(taken) == 0 && len(records) == 0 {
			return nil
		}
		// A spec whose only record is unreadable is not one without a record.
		if len(records) == 0 && len(bad) > 0 {
			return nil
		}
		first := time.Time{}
		if len(taken) > 0 && len(records) > 0 {
			var ok bool
			if first, ok = s.firstSeal(taken[0]); !ok {
				report.Problems = append(report.Problems, "spec:"+spec.Slug+": the seal time of its first round cannot be read; the spec is left out")
				return nil
			}
		}
		name := selfReviewGroupOf(records, first)
		targets := []*SelfReviewGroup{groups[name]}
		if name != SelfReviewGroupNone && name != SelfReviewGroupAfterFirstRound {
			targets = append(targets, groups[SelfReviewGroupRecorded])
		}
		for _, group := range targets {
			group.add(taken)
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	for _, name := range order {
		report.Groups = append(report.Groups, groups[name].measured())
	}
	report.Problems = append([]string{}, uniqueSorted(report.Problems)...)
	return report, nil
}

// selfReviewGroupOf names the group of a spec from the cycles recorded no
// later than the seal of its first round; a zero first means no round yet.
func selfReviewGroupOf(records []SelfReviewRecord, first time.Time) string {
	if len(records) == 0 {
		return SelfReviewGroupNone
	}
	group := ""
	for _, record := range records {
		if !first.IsZero() && record.At.After(first) {
			continue
		}
		if group != "" && group != record.Session {
			return SelfReviewGroupMixed
		}
		group = record.Session
	}
	if group == "" {
		return SelfReviewGroupAfterFirstRound
	}
	return group
}

func (g *SelfReviewGroup) add(rounds []selfReviewRound) {
	if len(rounds) == 0 {
		g.Waiting++
		return
	}
	g.Specs++
	approvedAt := 0
	for i, round := range rounds {
		blocking := 0
		for _, finding := range round.attestation.Findings {
			if finding.Disposition == "open" {
				blocking++
			}
		}
		g.Blocking += blocking
		if i == 0 {
			g.FirstRoundBlocking += blocking
		}
		if approvedAt == 0 && reviewDecisionApproves(round.attestation.Decision) {
			approvedAt = i + 1
		}
	}
	if approvedAt == 1 {
		g.FirstRoundApproved++
	}
	if approvedAt > 0 {
		g.Approved++
		g.rounds = append(g.rounds, approvedAt)
	}
}

func (g SelfReviewGroup) measured() SelfReviewGroup {
	n := len(g.rounds)
	if n == 0 {
		return g
	}
	sorted := append([]int{}, g.rounds...)
	sort.Ints(sorted)
	total := 0
	for _, rounds := range sorted {
		total += rounds
	}
	mean, median := float64(total)/float64(n), float64(sorted[(n-1)/2]+sorted[n/2])/2
	g.RoundsToApprovalMean, g.RoundsToApprovalMedian = &mean, &median
	return g
}

// roundsBySpec lists, per spec, the bundles a delegated run concluded, in the
// order of their first conclusion, each with its last one.
func (s SelfReviews) roundsBySpec() (map[string][]selfReviewRound, []string, error) {
	read, err := s.archive.ReadReviewAttestations("")
	if err != nil {
		return nil, nil, err
	}
	problems := []string{}
	for _, loss := range read.Coverage.Losses {
		problems = append(problems, loss.Artifact+": "+loss.Detail)
	}
	keyed, err := s.archive.evidence.keyedEvidence()
	if err != nil {
		return nil, nil, err
	}
	specOf := func(bundleID string) (string, error) {
		ref := keyed.Bundles[bundleID].Scope
		if ref == "" {
			bundle, err := s.loadBundle(bundleID)
			if err != nil {
				return "", err
			}
			ref = bundle.Payload.Scope.Ref
		}
		scope, err := ParseScopeRef(ref)
		if err != nil || scope.Kind != "spec" {
			return "", err
		}
		return scope.Slug, nil
	}
	rounds := map[string][]selfReviewRound{}
	type place struct {
		spec  string
		index int
	}
	seen := map[string]place{}
	for _, att := range read.Attestations {
		if att.Run == nil || att.Run.RunID == "" {
			continue
		}
		if at, ok := seen[att.BundleID]; ok {
			if at.spec != "" {
				rounds[at.spec][at.index].attestation = att
			}
			continue
		}
		slug, err := specOf(att.BundleID)
		if err != nil {
			problems = append(problems, "bundle "+att.BundleID+": "+err.Error())
		}
		seen[att.BundleID] = place{slug, len(rounds[slug])}
		if slug != "" {
			rounds[slug] = append(rounds[slug], selfReviewRound{att.BundleID, att})
		}
	}
	return rounds, problems, nil
}

func (s SelfReviews) firstSeal(round selfReviewRound) (time.Time, bool) {
	bundle, err := s.loadBundle(round.bundle)
	if err != nil {
		return time.Time{}, false
	}
	return reviewInstant(bundle.SealedAt)
}
