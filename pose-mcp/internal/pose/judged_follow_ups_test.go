package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// R1: the open follow-ups that say why they wait are read, numbered in
// order, without their ownership group; others are not.
func TestJudgedFollowUpsAreReadFromTheSpec(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Bound the lock (batch round 20, N1): waits because it is held for milliseconds (owner:@pose-maintainers crit:low review:2027-01-31)\n" +
		"- [open] Rename the helper (owner:@pose-maintainers crit:low review:2027-01-31)\n" +
		"- [done] Fix the parser: waits because nothing\n" +
		"- [open] Cover the retry (round 20, N2): waits with N1, the same lock (owner:@pose-maintainers crit:low review:2027-01-31)\n" +
		"- [open] Traduzir o aviso: espera porque o texto muda na rodada seguinte\n" +
		"\n### Other\n- [open] Not a follow-up: waits because it is elsewhere\n"
	got := ParseJudgedFollowUps(body)
	want := []ReviewJudgedFollowUp{
		{ID: "J1", Text: "Bound the lock (batch round 20, N1): waits because it is held for milliseconds"},
		{ID: "J2", Text: "Cover the retry (round 20, N2): waits with N1, the same lock"},
		{ID: "J3", Text: "Traduzir o aviso: espera porque o texto muda na rodada seguinte"},
	}
	if len(got) != len(want) {
		t.Fatalf("R1: read %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("R1: follow-up %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

// R2: the current brief lists the judged follow-ups and says how to treat a
// finding that repeats one; R3: /18 renders no such section.
func TestTheBriefListsTheJudgedFollowUps(t *testing.T) {
	bundle := fixedBriefBundle()
	bundle.Payload.Plan.JudgedFollowUps = []ReviewJudgedFollowUp{{ID: "J1", Text: "Bound the lock: waits because it is held for milliseconds"}}
	current := renderReviewBriefBody(bundle, ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	for _, want := range []string{"## Follow-ups already judged", "- J1: ", "waits because it is held for milliseconds", "do not report it again", "`disputes <id>:`", "(o) a finding that repeats a follow-up"} {
		if !strings.Contains(current, want) {
			t.Fatalf("R2: the brief lacks %q:\n%s", want, current)
		}
	}
	earlier := renderReviewBriefBody(bundle, ReviewBriefKindReview, reviewBriefTemplateRefusalCause, "", nil, &ReviewRound{Number: 1}, true, nil)
	if strings.Contains(earlier, "Follow-ups already judged") || strings.Contains(earlier, "(o) a finding") {
		t.Fatal("R3: /18 changed its text")
	}
	none := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	if !strings.Contains(none, "No open follow-up of the scope's spec is listed as judged") || strings.Contains(none, "records no open follow-up") {
		t.Fatal("R2: a scope without listed judged follow-ups does not say so, or says the spec records none")
	}
	// /21 keeps the text it rendered.
	if old := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateReviewerLevel, "", nil, &ReviewRound{Number: 1}, true, nil); !strings.Contains(old, "records no open follow-up that says why it waits") {
		t.Fatal("/21 changed its text")
	}
}

// R1: a bundle sealed over a spec with judged follow-ups carries them, and
// its brief lists them.
func TestASealedBundleCarriesTheJudgedFollowUps(t *testing.T) {
	root, store := reviewBundleFixture(t)
	path := filepath.Join(root, ".pose", "specs", "backend", "spec.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw) + "\n### Follow-ups\n- [open] Bound the lock (round 1, N1): waits because it is held for milliseconds (owner:@pose-maintainers crit:low review:2027-01-31)\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Now().UTC().Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got := bundle.Payload.Plan.JudgedFollowUps; len(got) != 1 || got[0].ID != "J1" {
		t.Fatalf("R1: the bundle sealed %+v", got)
	}
	brief, err := Briefs(store).RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil || !strings.Contains(brief.Text, "- J1: ") {
		t.Fatalf("R2: the brief does not list the sealed follow-up: %v", err)
	}
}

// Spec pose-review-brief-20-looks-before-it-stops R1, R2: /20 says to look
// before stopping; /19 keeps its boundary line as it rendered.
func TestTheBriefSaysToLookBeforeStopping(t *testing.T) {
	look := "If something you need is missing after you have looked for it, say what and stop"
	current := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateLooksFirst, "", nil, nil, false, nil)
	if !strings.Contains(current, look) || !strings.Contains(current, "Not having verified something yet is a reason to verify it, not to stop.") {
		t.Fatal("R1: /20 does not say to look before stopping")
	}
	earlier := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateJudgedFollowUps, "", nil, nil, false, nil)
	if strings.Contains(earlier, look) || !strings.Contains(earlier, "- If something you need is missing, say what and stop, rather than assuming it.") {
		t.Fatal("R2: /19 changed its boundary line")
	}
}

// Batch round 23, JParser and JReason: the brief reads follow-ups as the
// follow-up reader does, and a long description never loses its reason.
func TestJudgedFollowUpsReadLikeTheFollowUpReader(t *testing.T) {
	long := strings.Repeat("a long description ", 120)
	body := "## 6. Plan\n### Follow-ups\n- [open] outside the final report: waits because it is not there\n\n## 7. Final Report\n### Follow-ups\n" +
		"<!--\n- [open] commented out: waits because it is a comment\n-->\n" +
		"- [open] wrapped item;\n  waits because the reason is on the next line (owner:lead crit:low review:pending)\n" +
		"- [open] " + long + "— waits because the reason comes last\n" +
		"- [done] closed: waits because it is done\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 2 {
		t.Fatalf("JParser: %d follow-ups: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Text, "wrapped item; waits because the reason is on the next line") || strings.Contains(got[0].Text, "owner:") {
		t.Fatalf("JParser: wrapped item %q", got[0].Text)
	}
	if !strings.Contains(got[1].Text, "waits because the reason comes last") || len(got[1].Text) > judgedFollowUpMaxText+8 {
		t.Fatalf("JReason: %d bytes, %q", len(got[1].Text), got[1].Text[max(0, len(got[1].Text)-80):])
	}
}

// Batch round 24, N2Empty and N2Reason: a bare wait marker is no reason, and
// a reason that fits the budget is kept whole beside a long description.
func TestAJudgedReasonIsPresentAndKeptWhole(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Bound the read. It waits because\n" +
		"- [open] " + strings.Repeat("long description ", 60) + "— waits because " + strings.Repeat("the decisive qualification ", 25) + "END\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 {
		t.Fatalf("a bare marker was read as a judged follow-up: %+v", got)
	}
	if !strings.HasSuffix(got[0].Text, "END") || len(got[0].Text) > judgedFollowUpMaxText {
		t.Fatalf("the reason was cut although it fits the budget (%d bytes): %q", len(got[0].Text), got[0].Text)
	}
}

// Batch round 27, N5-ReasonCapacity: a reason that fits beside a short head
// is listed whole.
func TestAReasonThatFitsBesideAShortHeadIsListed(t *testing.T) {
	head := strings.Repeat("d", 300) + ": "
	reason := "waits because " + strings.Repeat("r", 1100-len("waits because "))
	body := "## 7. Final Report\n\n### Follow-ups\n- [open] " + head + reason + " (owner:@x crit:low review:2027-01-31)\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || !strings.HasSuffix(got[0].Text, reason) || len(got[0].Text) > judgedFollowUpMaxText {
		t.Fatalf("N5: a 1100-byte reason beside a 300-byte description was not listed whole: %d items", len(got))
	}
}
