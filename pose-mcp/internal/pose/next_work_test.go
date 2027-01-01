package pose

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNextWorkExclusive(t *testing.T) {
	s, _ := startFixture(t, true, strings.Replace(startSpecBody, "status: draft", "status: draft\npriority: 1", 1))
	item, err := WorkFor(s).NextWork("implementation")
	if err != nil || item.Scope != "spec:work" || item.Action != "start" {
		t.Fatal(item, err)
	}
	var wg sync.WaitGroup
	results := make(chan NextWork, 2)
	for _, agent := range []string{"one", "two"} {
		wg.Add(1)
		go func() { defer wg.Done(); v, _ := WorkFor(s).ClaimNextDraft(item, agent); results <- v }()
	}
	wg.Wait()
	close(results)
	count := 0
	for v := range results {
		if v.Claimed {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d winners", count)
	}
	if _, err := WorkFor(s).ClaimNextDraft(item, "again"); err == nil {
		t.Fatal("replayed claim")
	}
}
func TestNextWorkRead(t *testing.T) {
	s, _ := startFixture(t, true, startSpecBody)
	if item, err := WorkFor(s).NextWork("spec:work"); err != nil || item.Action != "start" || item.Claimed {
		t.Fatal(item, err)
	}
	if _, ok, err := Starts(s).GetStartRecord("work"); err != nil || ok {
		t.Fatal(err)
	}
	if _, err := WorkFor(s).NextWork("review:spec:../bad"); err == nil {
		t.Fatal("escaped")
	}
}

func TestNextWorkValidationAndReport(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] implement\n\n## 6. Validation\n### Strategy\nRun checks.\n"
	for _, tc := range []struct{ more, action, command string }{
		{"### Execution log\n### Requirement trace\n- R1", "validate", "pose validate --strict"},
		{"```\n### Execution log\nexample\n```", "validate", "pose validate --strict"},
		{"### Execution log\nRan tests.\n", "write-trace", "pose lint-spec work"},
		{"### Execution log\nRan tests.\n### Requirement trace\n- R1 [satisfied] test:A\n- R2 [satisfied] test:B\n## 7. Final Report\n### Delivered scope\nRascunho: nada entregue ainda.", "write-report", "pose specs facts work --json"},
	} {
		s, _ := startFixture(t, true, body+tc.more)
		got, err := WorkFor(s).NextWork("spec:work")
		if err != nil || got.Action != tc.action || got.Command != tc.command || got.Claimed {
			t.Errorf("want %s got %+v err %v", tc.action, got, err)
		}
	}
}

func TestNextWorkRemediation(t *testing.T) {
	e := ReviewEvaluation{Required: true, Current: &ReviewAttempt{Findings: []ReviewFinding{{Disposition: "open"}}}}
	if nextReviewRemediation(e) {
		t.Fatal("stale attempt")
	}
	e.BundleState = "changes-requested"
	if !nextReviewRemediation(e) {
		t.Fatal("negative bundle")
	}
	e.BundleState = ""
	e.Fresh = true
	if !nextReviewRemediation(e) {
		t.Fatal("current finding")
	}
	e.Current.Findings[0].Disposition = "resolved"
	if nextReviewRemediation(e) {
		t.Fatal("resolved finding")
	}
}

func TestNextWorkSections(t *testing.T) {
	log, report := nextWorkSections("## 6. Validation\n### Execution log\n- Test passed\n## 7. Final Report\n### Delivered scope\nImplemented.\n")
	if !log || !report {
		t.Fatal(log, report)
	}
	if log, _ := nextWorkSections("## 7. Final Report\n### Execution log\n- Test passed\n"); !log {
		t.Fatal("the log of a report that keeps it was not read")
	}
}

func TestNextWorkReservationLifetime(t *testing.T) {
	s, _ := startFixture(t, true, strings.Replace(startSpecBody, "status: draft", "status: draft\npriority: 1", 1))
	draft, err := WorkFor(s).NextWork("implementation")
	if err != nil {
		t.Fatal(err)
	}
	winner, err := ClaimNextWork(s, draft, "first")
	if err != nil || !winner.Claimed || winner.ExpiresAt == "" {
		t.Fatal(winner, err)
	}
	if got, err := WorkFor(s).NextWork("implementation"); err != nil || got.Scope != "spec:dep" {
		t.Fatal(got, err)
	}
	expiry, err := time.Parse(time.RFC3339Nano, winner.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	ledger, _, err := readWorkLedger(s.Root, expiry)
	if err != nil || len(ledger.Members) != 0 {
		t.Fatal(ledger, err)
	}
	dir, name, err := openQueueDir(s.Root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	ledger.Members["work"] = workReservation{Agent: "first", Queue: "implementation", Since: time.Now().Add(-time.Hour)}
	raw, _ := json.Marshal(ledger)
	if err := PublishIn(dir, name, raw, 0600); err != nil {
		t.Fatal(err)
	}
	resumed, err := WorkFor(s).NextWork("implementation")
	if err != nil || resumed.Action != "implement" {
		t.Fatal(resumed, err)
	}
	if _, err = ClaimNextWork(s, resumed, "second"); err != nil {
		t.Fatal(err)
	}
	if err := PublishIn(dir, name, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = WorkFor(s).NextWork("implementation"); err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "remove it") {
		t.Fatal("a malformed ledger names no way out", err)
	}
	if err := dir.Remove(name); err != nil {
		t.Fatal(err)
	}
	if _, err = WorkFor(s).NextWork("implementation"); err != nil {
		t.Fatal("the queue does not recover", err)
	}
}
func TestNextWorkReviewReservation(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] done\n"
	s, _ := startFixture(t, true, body)
	item, err := WorkFor(s).NextWork("review")
	if err != nil || item.Action != "review" {
		t.Fatal(item, err)
	}
	if _, err = ClaimNextWork(s, item, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err = ClaimNextWork(s, item, "second"); err == nil {
		t.Fatal("duplicate")
	}
	if got, err := WorkFor(s).NextWork("review"); err != nil || got.Action != "none" {
		t.Fatal(got, err)
	}
}

func TestNextWorkUnmarkedReservation(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] done\n"
	s, _ := startFixture(t, true, body)
	a := DelegatedReviewAttempt{SchemaVersion: 1, BundleID: "rvb-0123456789abcdef", Scope: "spec:work", Ordinal: 1, ReservedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	a.AttemptID = attemptIdentity(a)
	if err := publishDelegatedReviewAttempt(s.Root, a); err != nil {
		t.Fatal(err)
	}
	if got, err := WorkFor(s).NextWork("review"); err != nil || got.Action != "none" {
		t.Fatal(got, err)
	}
}

func TestNextWorkConcurrentGroup(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] done\n"
	s, _ := startFixture(t, true, body)
	writeReviewFixture(t, s.Root, ".pose/specs/2026-09-27-dep.md", strings.Replace(body, "slug: work", "slug: dep", 1))
	writeSettingsFile(t, s.Root, `{"schema_version":1,"values":{"gates.mode":"deferred","gates.batch_ceiling":2,"review.deferred_mode":"batch","review.batch_grouping":"accumulation"}}`)
	item, err := WorkFor(s).NextWork("review")
	if err != nil || len(item.Group) != 2 {
		t.Fatal(item, err)
	}
	results := make(chan error, 2)
	for _, owner := range []string{"first", "second"} {
		go func(agent string) { _, err := ClaimNextWork(s, item, agent); results <- err }(owner)
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	ledger, _, err := readWorkLedger(s.Root, time.Now())
	if err != nil || len(ledger.Members) != 2 || ledger.Members["work"] != ledger.Members["dep"] {
		t.Fatal(ledger, err)
	}
	ref := reviewClaimRef(s.Root, ledger.Members["work"])
	plan := attemptLedgerPlan()
	plan.Brief.Scope = "spec:work"
	a1, err := prepareDelegatedReviewAttempt(attemptLedgerFor(s).reviewAttemptAdmission, plan, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = publishQueueAttempt(s, a1, ref, time.Now); err != nil {
		t.Fatal(err)
	}
	if err = CheckReviewClaim(s.Root, "spec:dep", ref, time.Now()); err != nil {
		t.Fatal(err)
	}
	if CheckReviewClaim(s.Root, "spec:work", ref, time.Now()) == nil {
		t.Fatal("group member replay")
	}
}

func TestNextWorkDispatchClaim(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] done\n"
	claim := func() (ProjectRead, NextWork) {
		s, _ := startFixture(t, true, body)
		item, err := WorkFor(s).NextWork("review")
		if err != nil {
			t.Fatal(err)
		}
		got, err := ClaimNextWork(s, item, "first")
		if err != nil || !isSHA256(got.ReviewClaim) {
			t.Fatal(got, err)
		}
		return s, got
	}
	s, c := claim()
	other, second := claim()
	expires, err := time.Parse(time.RFC3339Nano, c.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if CheckReviewClaim(other.Root, c.Scope, c.ReviewClaim, time.Now()) == nil || CheckReviewClaim(s.Root, c.Scope, c.ReviewClaim, expires) == nil || CheckReviewClaim(s.Root, "spec:other", c.ReviewClaim, time.Now()) == nil {
		t.Fatal("accepted mismatched or stale claim")
	}
	if err := CheckReviewClaim(other.Root, second.Scope, second.ReviewClaim, time.Now()); err != nil {
		t.Fatal(err)
	}
	plan := attemptLedgerPlan()
	plan.Brief.Scope = c.Scope
	results := make(chan error, 2)
	for _, id := range []string{"rvb-0123456789abcdef", "rvb-fedcba9876543210"} {
		plan.Bundle.BundleID = id
		a, err := prepareDelegatedReviewAttempt(attemptLedgerFor(s).reviewAttemptAdmission, plan, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		go func() { results <- publishQueueAttempt(s, a, c.ReviewClaim, time.Now) }()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	ledger, _, err := readWorkLedger(s.Root, time.Now())
	if err != nil || ledger.Members["work"].Attempt == "" || CheckReviewClaim(s.Root, c.Scope, c.ReviewClaim, time.Now()) == nil {
		t.Fatal(ledger, err)
	}
	busy := map[string]bool{}
	if err := historySource(s).busyReviewReservations(busy); err != nil || !busy[c.Scope] {
		t.Fatal(busy, err)
	}
}
