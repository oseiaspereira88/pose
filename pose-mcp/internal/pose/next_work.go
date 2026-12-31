package pose

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type NextWork struct {
	ReviewClaim string              `json:"review_claim,omitempty"`
	Schema      int                 `json:"schema_version"`
	Queue       string              `json:"queue"`
	Scope       string              `json:"scope,omitempty"`
	Action      string              `json:"action"`
	Command     string              `json:"command,omitempty"`
	Group       []string            `json:"group,omitempty"`
	ExpiresAt   string              `json:"expires_at,omitempty"`
	Claimed     bool                `json:"claimed"`
	Agent       string              `json:"agent,omitempty"`
	Limits      []string            `json:"limitations,omitempty"`
	Blocking    map[string][]string `json:"blocking,omitempty"`
}

func (s WorkPlanner) NextWork(query string) (NextWork, error) {
	result := NextWork{Schema: 1, Queue: query, Action: "none"}
	if query != "implementation" && query != "review" {
		scope, review := strings.CutPrefix(query, "review:")
		ref, err := ParseScopeRef(scope)
		if err != nil || (!review && ref.Kind != "spec") {
			return result, fmt.Errorf("invalid queue or scope")
		}
		result.Scope = scope
		var logged, reported bool
		if ref.Kind == "spec" {
			sp, err := s.spec(ref.Slug)
			if err != nil {
				return result, err
			}
			if terminalStatuses[sp.Status] {
				result.Action = "terminal"
				return result, nil
			}
			if sp.Status == "draft" {
				plan, err := s.preview(sp.Slug)
				if err != nil {
					return result, err
				}
				result.Action = "prepare"
				result.Command = "pose lint-spec " + sp.Slug + " --ready-check"
				if plan.Ready {
					result.Action = "start"
					result.Command = "pose start " + scope
				}
				return result, nil
			}
			if !review && !phaseTasksDone(sp.Body) {
				result.Action = "implement"
				result.Command = "pose context --task " + scope
				return result, nil
			}
			if !review {
				logged, reported = nextWorkSections(sp.Body)
			}
		}
		report, err := s.obligations(ObligationQuery{Scope: scope})
		if err != nil {
			return result, err
		}
		result.Blocking = BuildAttention(report, "").Blocking
		result.Limits = report.Limitations
		if !report.Complete {
			result.Limits = append(result.Limits, "incomplete-coverage")
		}
		if !review {
			if !logged {
				result.Action = "validate"
				result.Command = "pose validate --strict"
				return result, nil
			}
			if !reported {
				result.Action = "write-report"
				result.Command = "pose specs facts " + ref.Slug + " --json"
				return result, nil
			}
		}
		state, err := s.closeout(scope)
		if err != nil {
			return result, err
		}
		result.Command = "pose state --attention --json"
		if state.NextStep != nil {
			result.Action = state.NextStep.Code
		}
		if nextReviewRemediation(state.Review) {
			result.Action = "fix-findings"
			result.Command = "pose review-check " + scope + " --json"
			return result, nil
		}
		if state.Review.Required && !state.Review.Approved {
			result.Command = "pose review bundle " + scope + " --json"
			if state.Review.BundleID == "" {
				result.Action = "prepare-bundle"
			}
		}
		return result, nil
	}
	ledger, _, err := readWorkLedger(s.root, engineEffects().Now().UTC())
	if err != nil {
		return result, err
	}
	settings, err := s.settings.Load()
	if err != nil {
		return result, err
	}
	gates, err := s.settings.DeferredGates(settings)
	if err != nil {
		return result, err
	}
	full := map[string]Spec{}
	specs, err := s.visit(func(sp Spec) error {
		if sp.Status == "in-progress" {
			full[sp.Slug] = sp
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	priority := func(sp Spec) int {
		if sp.Priority == nil {
			return int(^uint(0) >> 1)
		}
		return *sp.Priority
	}
	sort.SliceStable(specs, func(i, j int) bool {
		if priority(specs[i]) != priority(specs[j]) {
			return priority(specs[i]) < priority(specs[j])
		}
		return specs[i].Slug < specs[j].Slug
	})
	if query == "implementation" {
		for _, sp := range specs {
			if sp.Status != "draft" && sp.Status != "in-progress" {
				continue
			}
			if sp.Status == "in-progress" && phaseTasksDone(full[sp.Slug].Body) {
				continue
			}
			if _, reserved := ledger.Members[sp.Slug]; reserved {
				continue
			}
			lock, err := (StartLocks{Root: s.root}).StartLockState(sp.Slug)
			if err != nil {
				return result, err
			}
			if lock != nil {
				continue
			}
			record, exists, err := s.start(sp.Slug)
			if err != nil {
				return result, err
			}
			if exists && (record.Phase != "started" || sp.Status != "in-progress") {
				continue
			}
			ready, err := s.ready(sp.Slug)
			if err != nil {
				return result, err
			}
			if !ready.Ready {
				continue
			}
			scope := "spec:" + sp.Slug
			if sp.Status == "draft" {
				plan, err := s.preview(sp.Slug)
				if err != nil {
					return result, err
				}
				if !plan.Ready {
					continue
				}
				result.Action = "start"
				result.Command = "pose start " + scope
			} else {
				result.Action = "implement"
				result.Command = "pose context --task " + scope
				result.Limits = append(result.Limits, "ownership-unrecorded")
			}
			result.Scope = scope
			return result, nil
		}
		return result, nil
	}
	active, losses, err := (DelegationActivity{Root: s.root}).ListDelegationActive()
	if err != nil {
		return result, err
	}
	if len(losses) > 0 {
		return result, fmt.Errorf("incomplete delegation coverage")
	}
	busy := map[string]bool{}
	for slug := range ledger.Members {
		busy["spec:"+slug] = true
	}
	for _, marker := range active {
		busy[marker.Scope] = true
	}
	if err := s.busy(busy); err != nil {
		return result, err
	}
	var candidates []Spec
	for _, sp := range specs {
		if sp.Status != "in-progress" || busy["spec:"+sp.Slug] || !phaseTasksDone(full[sp.Slug].Body) {
			continue
		}
		candidates = append(candidates, sp)
	}
	if len(candidates) == 0 {
		return result, nil
	}
	if gates.Review != nil && gates.Review.Mode == settingapi.ReviewModeBatch {
		groups := gates.Review.Groups
		if gates.Review.Grouping != settingapi.BatchGroupingAccumulate {
			policy, err := LoadArtifactPolicyIn(s.files, s.root)
			if err != nil {
				return result, err
			}
			var claims []ArtifactClaim
			for _, sp := range candidates {
				c, _, err := ParseArtifactClaims(full[sp.Slug], policy)
				if err != nil {
					return result, err
				}
				claims = append(claims, c...)
			}
			project, err := s.projectID()
			if err != nil {
				return result, err
			}
			proposals, invalid := ProposeReviewGroupsOf(settingapi.GroupMaxMembers(settings, ReviewGroupMaxMembers), candidates, claims, "review-"+engineEffects().Now().UTC().Format("20060102"), project)
			if len(invalid) > 0 {
				return result, fmt.Errorf("invalid group inputs")
			}
			for _, g := range proposals {
				groups = append(groups, g.Members)
			}
		}
		for _, group := range groups {
			ok := len(group) > 0
			for _, slug := range group {
				if full[slug].Status != "in-progress" || busy["spec:"+slug] || !phaseTasksDone(full[slug].Body) {
					ok = false
				}
			}
			if ok {
				result.Action = "review-group"
				result.Group = group
				result.Command = "pose review groups --json"
				return result, nil
			}
		}
		return result, nil
	}
	result.Scope = "spec:" + candidates[0].Slug
	result.Action = "review"
	result.Command = "pose review bundle " + result.Scope + " --json"
	return result, nil
}

// Queue reservations coordinate callers of next in one checkout. They never
// authorize dispatch, release a ledger attempt or stand in for a start lock.
const nextReservations = "next-work-v1.json"
const nextReservationLimit = 1 << 20

type workReservation struct {
	ClaimID string    `json:"claim_id,omitempty"`
	Attempt string    `json:"attempt,omitempty"`
	Agent   string    `json:"agent"`
	Queue   string    `json:"queue"`
	Since   time.Time `json:"since"`
}
type workLedger struct {
	Schema  int                        `json:"schema_version"`
	Members map[string]workReservation `json:"members"`
}

func readWorkLedger(root string, now time.Time) (workLedger, PublishExpectation, error) {
	l := workLedger{1, map[string]workReservation{}}
	absent := ExpectBytes(nil, false)
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if errors.Is(err, os.ErrNotExist) {
		return l, absent, nil
	}
	if err != nil {
		return l, absent, err
	}
	defer cache.Close()
	data, _, ok, err := ReadRegularIn(cache, nextReservations, nextReservationLimit)
	if err != nil || !ok {
		return l, absent, err
	}
	l = workLedger{}
	invalid := errors.New("invalid work reservation ledger")
	if rejectDuplicateJSONKeys(data, false, true) != nil || strictJSONBytes(data, &l) != nil || l.Schema != 1 || l.Members == nil {
		return l, absent, invalid
	}
	for slug, r := range l.Members {
		if r.ClaimID != "" && (r.Queue != "review" || !isSHA256(r.ClaimID)) {
			return l, absent, invalid
		}
		if r.Attempt != "" && (r.ClaimID == "" || (r.Queue != "review" || !strings.HasPrefix(r.Attempt, "rat-") || len(r.Attempt) != 68 || !isLowerHex(r.Attempt[4:]))) {
			return l, absent, invalid
		}
		if ValidateSlug(slug) != nil || ValidateSlug(r.Agent) != nil || !activityValueKept(r.Agent) || (r.Queue != "implementation" && r.Queue != "review") || r.Since.IsZero() || r.Since.After(now) {
			return l, absent, invalid
		}
		if !now.Before(r.Since.Add(reviewOrphanReservationAge)) {
			delete(l.Members, slug)
		}
	}
	return l, ExpectBytes(data, true), nil
}

// ClaimNextWork repeats discovery inside the governance lease. One atomic
// publication covers all members, so overlapping groups cannot both win.
func ClaimNextWork[S readInput](input S, item NextWork, agent string) (NextWork, error) {
	s := projectRead(input)
	if (item.Queue != "implementation" && item.Queue != "review") || ValidateSlug(agent) != nil || !activityValueKept(agent) {
		return NextWork{}, fmt.Errorf("claim requires a queue and an agent id")
	}
	var result NextWork
	err := guardedService(s, workClaimFor)("next.claim", func(g workClaim) error {
		ledger, expect, err := readWorkLedger(g.root, engineEffects().Now().UTC())
		if err != nil {
			return err
		}
		current, err := g.next(item.Queue)
		if err != nil {
			return err
		}
		if current.Action == "none" || current.Action != item.Action || current.Scope != item.Scope || !slices.Equal(current.Group, item.Group) {
			return fmt.Errorf("selection changed or unavailable")
		}
		members := current.Group
		if current.Scope != "" {
			members = []string{strings.TrimPrefix(current.Scope, "spec:")}
		}
		if len(members) == 0 {
			return fmt.Errorf("empty work selection")
		}
		now := engineEffects().Now().UTC()
		var claimID string
		if item.Queue == "review" {
			claimID = storageDigest(rand.Text())
		}
		for _, slug := range members {
			if _, busy := ledger.Members[slug]; busy || ValidateSlug(slug) != nil {
				return fmt.Errorf("unavailable work selection")
			}
			ledger.Members[slug] = workReservation{ClaimID: claimID, Agent: agent, Queue: item.Queue, Since: now}
		}
		data, err := json.Marshal(ledger)
		if err != nil || len(data) > nextReservationLimit {
			return fmt.Errorf("work reservation limit exceeded")
		}
		_, cache, err := OpenInstanceCache(g.root)
		if err != nil {
			return err
		}
		defer cache.Close()
		if err = PublishInExpecting(cache, nextReservations, data, 0600, expect); err != nil {
			return err
		}
		if current.Action == "start" {
			// A failed start can have persisted its baseline. Leave the
			// bounded reservation in place for recovery, never replay it.
			current, err = g.startSelectedDraft(current, agent)
			if err != nil {
				return err
			}
		}
		if item.Queue == "review" {
			current.ReviewClaim = reviewClaimRef(g.root, ledger.Members[members[0]])
		}
		current.Agent = agent
		current.Claimed = true
		current.ExpiresAt = now.Add(reviewOrphanReservationAge).Format(time.RFC3339Nano)
		current.Limits = slices.DeleteFunc(current.Limits, func(v string) bool { return v == "ownership-unrecorded" })
		result = current
		return nil
	})
	if err != nil {
		return NextWork{}, err
	}
	return result, nil
}

// ClaimNextDraft is separate from discovery. A normal start can replay a
// completed plan. A queue claim must instead lose under the same lock.
func (s WorkPlanner) ClaimNextDraft(item NextWork, agent string) (NextWork, error) {
	if item.Queue != "implementation" || item.Action != "start" {
		return NextWork{}, fmt.Errorf("draft required")
	}
	return s.claim(item, agent)
}

type workClaim struct {
	root    string
	next    func(string) (NextWork, error)
	preview func(string) (StartPlan, error)
	start   func(StartPlan, string, StartFailureHook, string) (StartRecord, error)
}

func workClaimFor(s ProjectRead) workClaim {
	planner := WorkFor(s)
	return workClaim{root: s.Root, next: planner.NextWork, preview: planner.preview, start: StartWrites(s).startForAgent}
}

func (s workClaim) startSelectedDraft(item NextWork, agent string) (NextWork, error) {
	if item.Queue != "implementation" || item.Action != "start" {
		return NextWork{}, fmt.Errorf("claim requires a draft and an agent id")
	}
	ref, err := ParseScopeRef(item.Scope)
	if err != nil || ref.Kind != "spec" {
		return NextWork{}, fmt.Errorf("invalid selection")
	}
	plan, err := s.preview(ref.Slug)
	if err != nil {
		return NextWork{}, err
	}
	if !plan.Ready || len(plan.PendingDependencies) > 0 {
		return NextWork{}, fmt.Errorf("selection changed")
	}
	if _, err = s.start(plan, plan.Digest, nil, agent); err != nil {
		return NextWork{}, err
	}
	item.Agent = agent
	item.Claimed = true
	item.Action = "implement"
	item.Command = "pose context --task " + item.Scope
	return item, nil
}

// The log and report guide the author. Neither is a validation verdict.
// Ignore headings inside examples, and do not count the template's draft.
func nextWorkSections(body string) (logged, reported bool) {
	raw := []byte(body)
	doc := goldmark.New().Parser().Parse(text.NewReader(raw))
	var validation, log, report bool
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			title := strings.ToLower(strings.TrimSpace(string(h.Lines().Value(raw))))
			if h.Level <= 2 {
				log = false
				validation = h.Level == 2 && (title == "6. validation" || title == "validation" || title == "6. validação" || title == "validação")
				report = h.Level == 2 && specFinalReportTitle.MatchString(title)
			} else if h.Level == 3 {
				log = validation && (title == "execution log" || title == "registro de execução")
			}
			continue
		}
		switch n.(type) {
		case *ast.Paragraph, *ast.List, *ast.FencedCodeBlock, *ast.CodeBlock:
			value := strings.ToLower(strings.TrimSpace(string(n.Text(raw))))
			if value == "" || strings.HasPrefix(value, "rascunho:") || strings.HasPrefix(value, "draft:") {
				continue
			}
			logged = logged || log
			reported = reported || report
		}
	}
	return
}

func nextReviewRemediation(e ReviewEvaluation) bool {
	if !e.Required || e.Approved || e.Current == nil || (!e.Fresh && e.BundleState != "changes-requested" && e.BundleState != "rejected") {
		return false
	}
	for _, f := range e.Current.Findings {
		if f.Disposition == "changes-requested" || f.Disposition == "open" {
			return true
		}
	}
	return false
}

// A reservation can precede its marker. Until a verified receipt exists
// even an old reservation needs explicit reconciliation by its producer.
func (source runHistorySource) busyReviewReservations(busy map[string]bool) error {
	runs := reviewRunsForScan(source, nil)
	dirs, err := ledgerEntriesIn(runs.files, runs.root, reviewAttemptDir)
	if err != nil {
		return err
	}
	budget := reviewReadBudget(runs.files, source.inventory, nil)
	for _, d := range dirs {
		if !d.IsDir() || len(d.Name()) != 24 || !isLowerHex(d.Name()) {
			return fmt.Errorf("invalid review attempt directory")
		}
		file := filepath.Join(InstancePath(runs.root, reviewAttemptDir), d.Name(), "000001.json")
		var first DelegatedReviewAttempt
		if err := readLedgerJSONBudgetIn(runs.files, file, &first, budget); err != nil {
			return err
		}
		if reviewAttemptKey(first.BundleID) != d.Name() {
			return fmt.Errorf("invalid review attempt binding")
		}
		attempts, err := readDelegatedReviewAttempts(runs.root, runs.files, source.inventory, first.BundleID, budget)
		if err != nil {
			return err
		}
		for _, a := range attempts {
			if _, err := runs.readAttemptReceipt(a, budget); err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					return err
				}
				busy[a.Scope] = true
			}
		}
	}
	return nil
}

// A checkout-local correlation value for one claim, shared by its group.
// It does not authenticate an agent or replace dispatch admission.
func reviewClaimRef(root string, r workReservation) string {
	return storageDigest([]string{root, r.ClaimID, r.Agent, r.Queue, r.Since.UTC().Format(time.RFC3339Nano)})
}

func CheckReviewClaim(root string, scope, claim string, now time.Time) error {
	return matchReviewClaim(root, scope, claim, now, "")
}

func matchReviewClaim(root string, scope, claim string, now time.Time, attempt string) error {
	ledger, expect, err := readWorkLedger(root, now.UTC())
	if err != nil {
		return err
	}
	slug, ok := strings.CutPrefix(scope, "spec:")
	r := ledger.Members[slug]
	if !ok || r.ClaimID == "" || r.Queue != "review" || r.Attempt != "" || claim != reviewClaimRef(root, r) {
		return errors.New("review queue claim expired, mismatched or already assigned")
	}
	if attempt == "" {
		return nil
	}
	r.Attempt = attempt
	ledger.Members[slug] = r
	raw, err := json.Marshal(ledger)
	if err != nil || len(raw) > nextReservationLimit {
		return errors.New("work reservation limit exceeded")
	}
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if err != nil {
		return err
	}
	defer cache.Close()
	return PublishInExpecting(cache, nextReservations, raw, 0600, expect)
}

// Bind before publishing. On interruption or a publication conflict the
// short lease remains consumed until expiry. Never replay a dispatch.
func publishQueueAttempt(s ProjectRead, a DelegatedReviewAttempt, claim string, now func() time.Time) error {
	return publishQueueAttemptWith(s, a, claim, now, publishDelegatedReviewAttempt)
}

func publishQueueAttemptWith(s ProjectRead, a DelegatedReviewAttempt, claim string, now func() time.Time, publish func(string, DelegatedReviewAttempt) error) error {
	if claim == "" {
		return publish(s.Root, a)
	}
	return withGovernanceWriteGuard(s, "next.dispatch", GuardedFiles(func(root string, _ Files) error {
		if a.AttemptID == "" || a.AttemptID != attemptIdentity(a) {
			return errors.New("invalid review attempt")
		}
		if err := matchReviewClaim(root, a.Scope, claim, now(), a.AttemptID); err != nil {
			return err
		}
		return publish(root, a)
	}))
}
