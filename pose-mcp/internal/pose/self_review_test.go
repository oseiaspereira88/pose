package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Spec pose-implementer-self-review.

const selfReviewFixtureLine = "- self-review: at=2026-08-13T10:00:00Z session=same passes=3 findings=5 fixed=4 stop=clean"

// recordSelfReview adds lines to the execution log of the backend fixture.
func recordSelfReview(t *testing.T, root string, lines ...string) {
	t.Helper()
	path := filepath.Join(root, ".pose/specs/backend/spec.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), "Not run yet.\n", "Not run yet.\n"+strings.Join(lines, "\n")+"\n", 1)
	if text == string(raw) {
		t.Fatal("the fixture has no execution log to extend")
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// R7: a record is read only from the execution log, strictly, and what is
// not one is reported and never counted.
func TestSelfReviewRecordsAreReadStrictly(t *testing.T) {
	body := func(section, line string) string {
		return "## 6. Validation\n\n### " + section + "\n" + line + "\n\n## 7. Final Report\nx\n"
	}
	records, problems := ParseSelfReviewRecords(body("Execution log", selfReviewFixtureLine))
	if len(problems) != 0 || len(records) != 1 {
		t.Fatalf("records=%v problems=%v", records, problems)
	}
	if got := records[0].Line(); got != selfReviewFixtureLine {
		t.Fatalf("the record does not round-trip: %s", got)
	}
	for name, text := range map[string]string{
		"fenced": body("Execution log", "```\n"+selfReviewFixtureLine+"\n```"),
		"prose":  body("Execution log", "- the self-review: found nothing"),
	} {
		if records, problems := ParseSelfReviewRecords(text); len(records)+len(problems) != 0 {
			t.Errorf("%s: records=%v problems=%v", name, records, problems)
		}
	}
	// The heading some specs translate, and a capital in the key.
	records, problems = ParseSelfReviewRecords(body("Execution log / Log de execução", strings.Replace(selfReviewFixtureLine, "self-", "Self-", 1)))
	if len(records) != 1 || len(problems) != 0 {
		t.Errorf("translated heading: records=%v problems=%v", records, problems)
	}
	for name, text := range map[string]string{
		"other section": body("Known gaps", selfReviewFixtureLine),
		"other chapter": "## 4. Tasks\n### Execution log\n" + selfReviewFixtureLine + "\n",
	} {
		if records, problems := ParseSelfReviewRecords(text); len(records) != 0 || len(problems) != 1 || !strings.Contains(problems[0], "outside the Execution log") {
			t.Errorf("%s: records=%v problems=%v", name, records, problems)
		}
	}
	for old, replacement := range map[string]string{
		"session=same": "session=mesma", "passes=3": "passes=0", "findings=5": "findings=-1", "fixed=4": "fixed=6",
		"stop=clean": "stop=ok", "at=2026-08-13T10:00:00Z": "at=2026-08-13", " passes=3": "", " findings=5": " findings=5 findings=5",
		"fixed=4 ": "fixed=4 approved=yes ",
	} {
		line := strings.Replace(selfReviewFixtureLine, old, replacement, 1)
		if records, problems := ParseSelfReviewRecords(body("Execution log", line)); len(records) != 0 || len(problems) != 1 {
			t.Errorf("%s: records=%v problems=%v", line, records, problems)
		}
	}
}

// R2, R3, R10: the guide needs no sealed bundle, writes nothing and covers
// the spec's requirements and only the plan's own criteria.
func TestSelfReviewGuideNeedsNoSealedBundle(t *testing.T) {
	root, store := reviewBundleFixture(t)
	guide, err := SelfReviewsOf(store).Guide("spec:backend", time.Date(2026, 8, 14, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if guide.Mode != settingapi.SelfReviewUntilClean || guide.Round != 1 {
		t.Fatalf("mode=%s round=%d", guide.Mode, guide.Round)
	}
	if len(guide.Requirements) != 1 || guide.Requirements[0].ID != "R1" || guide.Requirements[0].Text != "The backend shall remain compatible." {
		t.Fatalf("requirements=%v", guide.Requirements)
	}
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if len(guide.Criteria) == 0 || len(guide.Criteria) != len(bundle.Payload.Plan.Criteria) {
		t.Fatalf("criteria=%v", guide.Criteria)
	}
	if strings.Join(guide.Files, " ") != "api/server.go" || len(guide.Sweeps) != 4 {
		t.Fatalf("files=%v sweeps=%v", guide.Files, guide.Sweeps)
	}
	if records, problems := ParseSelfReviewRecords("## 6. Validation\n### Execution log\n" + guide.RecordLine + "\n"); len(records) != 1 || len(problems) != 0 {
		t.Fatalf("the record line the guide offers is not one: %s %v", guide.RecordLine, problems)
	}
	if sealed, err := ReviewArchiveFor(store).ListReviewBundles("spec:backend"); err != nil || len(sealed) != 0 {
		t.Fatalf("the guide sealed %v (%v)", sealed, err)
	}
	for _, ref := range []string{"roadmap:x", "milestone:x/y", "spec:absent"} {
		if _, err := SelfReviewsOf(store).Guide(ref, time.Now()); err == nil {
			t.Errorf("%s has a guide", ref)
		}
	}
	writeReviewFixture(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"review.self_review":"off"}}`)
	if guide, err = SelfReviewsOf(store).Guide("spec:backend", time.Now()); err != nil || guide.Mode != settingapi.SelfReviewOff {
		t.Fatalf("mode=%s err=%v", guide.Mode, err)
	}
	writeReviewFixture(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"review.self_review":true}}`)
	if _, err = SelfReviewsOf(store).Guide("spec:backend", time.Now()); err == nil {
		t.Fatal("an invalid setting is read as a mode")
	}
}

// A requirement keeps the lines that continue it, and no other.
func TestSelfReviewRequirementsKeepTheirContinuation(t *testing.T) {
	got := selfReviewRequirements("## 2. Requirements\n\n### Functional\n- R1: first\n  goes on\n- a note\n  of its own\n- R2 [must]: second\n\n  apart\n## 3. Technical Plan\n- R3: elsewhere\n")
	if len(got) != 2 || got[0].Text != "first goes on" || got[1].ID != "R2" || got[1].Text != "second" {
		t.Fatalf("%+v", got)
	}
}

// R7, R8: recording a cycle leaves the subject's digest as it was, and the
// independent reviewer's brief does not say it happened.
func TestSelfReviewRecordStaysOutOfTheReviewSubject(t *testing.T) {
	root, store := reviewBundleFixture(t)
	before, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	recordSelfReview(t, root, selfReviewFixtureLine)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Now().UTC().Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if before.BundleDigest != digestOfPreparation(t, store) {
		t.Fatal("recording a self-review changed the review subject")
	}
	brief, err := Briefs(store).RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(brief.Text), "self-review") {
		t.Fatalf("the brief tells the reviewer about the self-review:\n%s", brief.Text)
	}
}

// R11: a clean record takes no blocker away from a seal, and the guide tells
// its author when a record cannot be read.
func TestSelfReviewRecordClearsNoSealBlocker(t *testing.T) {
	root, store := reviewBundleFixture(t)
	// No commit is attributed to the spec: a seal refuses it.
	graph := filepath.Join(root, ".pose/indexes/delivery-integrity.json")
	raw, err := os.ReadFile(graph)
	if err != nil {
		t.Fatal(err)
	}
	var index DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	index.ChangeSets = nil
	if raw, err = json.Marshal(index); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	guide := func() SelfReviewGuide {
		t.Helper()
		guide, err := SelfReviewsOf(store).Guide("spec:backend", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return guide
	}
	before := guide()
	if len(before.SealBlockers) == 0 {
		t.Fatal("the guide shows no blocker for a spec without an attributed change")
	}
	recordSelfReview(t, root, selfReviewFixtureLine, "- self-review: done")
	after := guide()
	if strings.Join(after.SealBlockers, "\n") != strings.Join(before.SealBlockers, "\n") {
		t.Fatalf("the record changed the seal blockers: %v, then %v", before.SealBlockers, after.SealBlockers)
	}
	if !strings.Contains(strings.Join(after.Warnings, "\n"), "- self-review: done") {
		t.Fatalf("the guide hides a malformed record: %v", after.Warnings)
	}
}

func digestOfPreparation(t *testing.T, store ProjectRead) string {
	t.Helper()
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	return bundle.BundleDigest
}

// R9: the cycles recorded up to the seal of the first round name the group.
func TestSelfReviewGroups(t *testing.T) {
	first := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	at := func(hours int, session string) SelfReviewRecord {
		return SelfReviewRecord{At: first.Add(time.Duration(hours) * time.Hour), Session: session}
	}
	for want, records := range map[string][]SelfReviewRecord{
		SelfReviewGroupNone:            nil,
		SelfReviewSessionSame:          {at(-2, "same"), at(0, "same"), at(3, "new")},
		SelfReviewSessionNew:           {at(-1, "new")},
		SelfReviewSessionUnknown:       {at(-1, "unknown")},
		SelfReviewGroupMixed:           {at(-2, "same"), at(-1, "new")},
		SelfReviewGroupAfterFirstRound: {at(1, "same")},
	} {
		if got := selfReviewGroupOf(records, first); got != want {
			t.Errorf("%v: %s, want %s", records, got, want)
		}
	}
	if got := selfReviewGroupOf([]SelfReviewRecord{at(1, "same")}, time.Time{}); got != SelfReviewSessionSame {
		t.Errorf("without a round yet: %s", got)
	}
}

// R9: the measures of a group.
func TestSelfReviewMeasures(t *testing.T) {
	round := func(decision string, dispositions ...string) selfReviewRound {
		att := ReviewAttestation{Decision: decision}
		for _, d := range dispositions {
			att.Findings = append(att.Findings, ReviewFinding{Disposition: d})
		}
		return selfReviewRound{attestation: att}
	}
	group := SelfReviewGroup{}
	group.add([]selfReviewRound{round("approved", "accepted-risk")})
	group.add([]selfReviewRound{round("changes-requested", "open", "open", "accepted-risk"), round("changes-requested", "open"), round("approved"), round("approved")})
	group.add([]selfReviewRound{round("changes-requested", "open")})
	group.add(nil)
	got := group.measured()
	if got.Specs != 3 || got.Waiting != 1 || got.FirstRoundApproved != 1 || got.Approved != 2 || got.FirstRoundBlocking != 3 || got.Blocking != 4 {
		t.Fatalf("%+v", got)
	}
	if got.RoundsToApprovalMedian == nil || *got.RoundsToApprovalMedian != 2 || *got.RoundsToApprovalMean != 2 {
		t.Fatalf("rounds: %v %v", got.RoundsToApprovalMedian, got.RoundsToApprovalMean)
	}
	if empty := (SelfReviewGroup{}).measured(); empty.RoundsToApprovalMedian != nil || empty.RoundsToApprovalMean != nil {
		t.Fatal("a group without an approval reports rounds to it")
	}
}

// R9: the report reads the recorded attestations of delegated runs, places
// the spec by the seal of its first round and names what it left out.
func TestSelfReviewReportReadsTheLedger(t *testing.T) {
	root, store := reviewBundleFixture(t)
	sealedAt := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", sealedAt)
	if err != nil {
		t.Fatal(err)
	}
	att := ReviewAttestation{SchemaVersion: 1, BundleID: bundle.BundleID, BundleDigest: bundle.BundleDigest, Reviewer: "agent:r", Decision: "changes-requested",
		Run: &ReviewRunReference{RunID: "rrn-0000000000000000"}, Findings: []ReviewFinding{{ID: "F1", Severity: "medium", Disposition: "open"}}, AttestedAt: "2026-08-14T13:00:00Z"}
	att.AttestationID = reviewAttestationID(att)
	raw, _ := json.Marshal(att)
	rel := ".pose/review-attestations/"
	if strings.Contains(bundle.Path, "evidence/") {
		rel = filepath.ToSlash(filepath.Dir(bundle.Path)) + "/attestations/"
	}
	writeReviewFixture(t, root, rel+att.AttestationID+".json", string(raw))
	groupWith := func() (string, SelfReviewReport) {
		t.Helper()
		report, err := SelfReviewsOf(store).Report()
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, g := range report.Groups {
			if g.Specs > 0 {
				names = append(names, g.Group)
				if g.FirstRoundBlocking != 1 || g.Approved != 0 {
					t.Fatalf("%+v", g)
				}
			}
		}
		return strings.Join(names, " "), report
	}
	if got, _ := groupWith(); got != "none" {
		t.Fatalf("without a record: %s", got)
	}
	recordSelfReview(t, root, strings.Replace(selfReviewFixtureLine, "08-13", "08-15", 1))
	if got, _ := groupWith(); got != SelfReviewGroupAfterFirstRound {
		t.Fatalf("recorded after the first round: %s", got)
	}
	recordSelfReview(t, root, selfReviewFixtureLine)
	if got, report := groupWith(); got != "same recorded" || len(report.Problems) != 0 || len(report.Limitations) == 0 {
		t.Fatalf("recorded before the first round: %s %v", got, report.Problems)
	}
	recordSelfReview(t, root, "- self-review: done")
	if _, report := groupWith(); len(report.Problems) != 1 || !strings.Contains(report.Problems[0], "spec:backend") {
		t.Fatalf("a malformed record is not reported: %v", report.Problems)
	}
}

// R2: the guide names files the implementer can open, in the layout the
// project keeps them.
func TestSelfReviewFilesFollowTheLayout(t *testing.T) {
	entries := []ReviewBundleSubjectEntry{{Path: ".pose/workflows/feature.md"}, {Path: "api/server.go"}}
	root := t.TempDir()
	if got := strings.Join(selfReviewFiles(root, entries), " "); got != ".pose/workflows/feature.md api/server.go" {
		t.Fatalf("layout 1: %s", got)
	}
	root = t.TempDir()
	writeReviewFixture(t, root, ".pose/project.json", `{"layout_version":2}`)
	if got := strings.Join(selfReviewFiles(root, entries), " "); got != ".pose/governance/workflows/feature.md api/server.go" {
		t.Fatalf("layout 2: %s", got)
	}
}
