package pose

import (
	"strings"
	"testing"
	"time"
)

// Batch round 39, brief Joint17: a dependency on several follow-ups of
// different identifier shapes defers with a causal word, in either order;
// a capital name in the list still needs that word.
func TestAMixedDependencyListDefersInEitherOrder(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add metrics, waits with N1 and BP209 because both need the new schema.\n" +
		"- [open] Add metrics, waits with BP209 and N1 because both need the new schema.\n" +
		"- [open] Add metrics, waits with BusyDiagnostic5, BP209 and N1 since all need it.\n" +
		"- [open] Verify the worker connects, waits for N1 and SIGUSR1 until shutdown.\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1 and N1 as its stop.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Add metrics, waits with N1 and BP209 because both need the new schema.",
		"Add metrics, waits with BP209 and N1 because both need the new schema.",
		"Add metrics, waits with BusyDiagnostic5, BP209 and N1 since all need it.",
	}
	if len(got) != len(want) {
		t.Fatalf("Joint17: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Joint17: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 39, brief Space17: a pronoun after a parenthesis set apart
// is inside it, as one right after it is.
func TestAPronounAfterASpacedParenthesisIsNotTheItem(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify startup of the worker ( it waits for a lease before connecting).\n" +
		"- [open] Verify startup of the worker (it waits for a lease before connecting).\n" +
		"- [open] Add metrics (this waits for the schema release).\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || got[0].Text != "Add metrics (this waits for the schema release)." {
		t.Fatalf("Space17: read %+v", got)
	}
}

// Batch round 40, brief Events18: a list with a name of capitals waited for
// is the worker's events, not a dependency; with "waits with" it is one.
func TestAnEventListWaitedForIsNotADependency(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for Timer1 and IRQ2 because the device requires both events.\n" +
		"- [open] Verify the worker connects, waits for IRQ2 and Timer1 because the device requires both events.\n" +
		"- [open] Add metrics, waits with Timer1 and BP209 because both need the new schema.\n" +
		"- [open] Add metrics, waits for N1 because the schema changes.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Add metrics, waits with Timer1 and BP209 because both need the new schema.",
		"Add metrics, waits for N1 because the schema changes.",
	}
	if len(got) != len(want) {
		t.Fatalf("Events18: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Events18: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 40, brief Prefix18 and Signal18: an identifier closed by a
// comma before a name of capitals, and a single name of capitals waited
// for with a cause, are the worker's, not dependencies.
func TestACommaBeforeACapitalNameIsNotTheEnd(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, SIGUSR1 until shutdown.\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1 because the protocol requires a signal.\n" +
		"- [open] Add metrics, waits with N1, because the schema changes.\n" +
		"- [open] Add metrics, waits with N1.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits with N1, because the schema changes.", "Add metrics, waits with N1."}
	if len(got) != len(want) {
		t.Fatalf("Prefix18/Signal18: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Prefix18: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// TestAQualifiedOrProseFollowedItemStillDefers covers brief Qualified19
// and Comma19 (batch round 41).
func TestAQualifiedOrProseFollowedItemStillDefers(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add metrics, waits for cache#BP209 because that follow-up supplies the schema.\n" +
		"- [open] Add metrics, waits with N1, API migration tracked in N1.\n" +
		"- [open] Add metrics, waits with N1, Ética review first.\n" +
		"- [open] Verify the worker connects, waits for N1, SIGUSR1 until shutdown.\n" +
		"- [open] Verify the worker connects, waits for BP209 until shutdown.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits for cache#BP209 because that follow-up supplies the schema.", "Add metrics, waits with N1, API migration tracked in N1.", "Add metrics, waits with N1, Ética review first."}
	if len(got) != len(want) {
		t.Fatalf("Qualified19/Comma19: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Qualified19/Comma19: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// TestACapitalSignalOrVersionAfterTheCommaKeepsItsReading covers brief
// Signal20 and Version20 (batch round 42).
func TestACapitalSignalOrVersionAfterTheCommaKeepsItsReading(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, SIGTERM until shutdown.\n" +
		"- [open] Verify the worker connects, waits for N1, SIGTERM.\n" +
		"- [open] Add metrics, waits with N1, v2 migration tracked in N1.\n" +
		"- [open] Add metrics, waits with N1, APIs move first.\n" +
		"- [open] Add metrics, waits with N1, API migration tracked in N1.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits with N1, v2 migration tracked in N1.", "Add metrics, waits with N1, APIs move first.", "Add metrics, waits with N1, API migration tracked in N1."}
	if len(got) != len(want) {
		t.Fatalf("Signal20/Version20: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Signal20/Version20: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// TestANameWithADigitOrASecondCapitalAfterTheCommaKeepsItsReading covers
// brief Event21 and Prose21 (batch round 43).
func TestANameWithADigitOrASecondCapitalAfterTheCommaKeepsItsReading(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, event2 until shutdown.\n" +
		"- [open] Verify the worker connects, waits for N1, event2.\n" +
		"- [open] Add metrics, waits with N1, API V2 migration tracked in N1.\n" +
		"- [open] Add metrics, waits with N1, event2 migration tracked in N1.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits with N1, API V2 migration tracked in N1.", "Add metrics, waits with N1, event2 migration tracked in N1."}
	if len(got) != len(want) {
		t.Fatalf("Event21/Prose21: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Event21/Prose21: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// TestAListATimeWordOrADottedVersionAfterTheCommaKeepsItsReading covers
// brief Joint22, Signal22 and Version22 (batch round 44).
func TestAListATimeWordOrADottedVersionAfterTheCommaKeepsItsReading(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add metrics, waits with N1, J2.\n" +
		"- [open] Verify the worker connects, waits for N1, SIGUSR1 before shutdown.\n" +
		"- [open] Add metrics, waits with N1, v2.1 migration tracked in N1.\n" +
		"- [open] Verify the worker connects, waits for N1, v2.1 until shutdown.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits with N1, J2.", "Add metrics, waits with N1, v2.1 migration tracked in N1."}
	if len(got) != len(want) {
		t.Fatalf("Joint22/Signal22/Version22: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Joint22/Signal22/Version22: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 45, brief Dot23, Time23, Hyphen23 and Event23: a list closes
// the clause only at a sentence boundary; a wait with a list keeps its joint
// deferral after a word of time; a compound of lower-case words is prose;
// a name joined to its modifier by a hyphen stops the reading.
func TestABoundaryATimeAfterAJointWaitACompoundAndAModifierKeepTheirReading(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, V2.1 until shutdown.\n" +
		"- [open] Add metrics, waits with N1, J2 after schema approval.\n" +
		"- [open] Add metrics, waits with N1, API roll-out.\n" +
		"- [open] Verify the worker connects, waits for N1, SIGUSR1-triggered shutdown.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits with N1, J2 after schema approval.", "Add metrics, waits with N1, API roll-out."}
	if len(got) != len(want) {
		t.Fatalf("Dot23/Time23/Hyphen23/Event23: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Dot23/Time23/Hyphen23/Event23: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// TestAHyphenJoinsDigitsAndCapitalsInLinearTime covers batch round 46, brief
// Digit24, Mixed24 and Prefix24: event-2 and API-first are one word each, and
// a long run of hyphenated prefixes is read in linear time.
func TestAHyphenJoinsDigitsAndCapitalsInLinearTime(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, event-2 until shutdown.\n" +
		"- [open] Add metrics, waits with N1, API-first migration tracked in N1.\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || got[0].Text != "Add metrics, waits with N1, API-first migration tracked in N1." {
		t.Fatalf("Digit24/Mixed24: read %+v", got)
	}
	long := "## 7. Final Report\n\n### Follow-ups\n- [open] Add metrics, waits with N1, " + strings.Repeat("a-", 50000) + "a.\n"
	start := time.Now()
	ParseJudgedFollowUps(long)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Prefix24: 50000 hyphenated prefixes took %s", elapsed)
	}
}

// TestASignalWithoutADigitIsStillASignal covers batch round 47, brief
// Signal25: SIGTERM-triggered after a wait for N1 names what the worker
// waits for, as SIGUSR1-triggered does.
func TestASignalWithoutADigitIsStillASignal(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for N1, SIGTERM-triggered shutdown.\n" +
		"- [open] Add metrics, waits with N1, API-first migration tracked in N1.\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || got[0].Text != "Add metrics, waits with N1, API-first migration tracked in N1." {
		t.Fatalf("Signal25: read %+v", got)
	}
}

// TestASignalIsASignalInEitherWaitAndAWordIsAWord covers batch round 48,
// brief Compound26 and With26: API-first is a word of the reason after a
// wait for an item reference too, and SIGUSR1-triggered is a signal after a
// wait with another follow-up too.
func TestASignalIsASignalInEitherWaitAndAWordIsAWord(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add metrics, waits for cache#J2, API-first migration tracked in cache#J2.\n" +
		"- [open] Verify the worker connects, waits with N1, SIGUSR1-triggered cancellation enabled.\n" +
		"- [open] Verify the worker connects, waits for N1, SIGTERM-triggered shutdown.\n" +
		"- [open] Add metrics, waits with N1, API-first migration tracked in N1.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add metrics, waits for cache#J2, API-first migration tracked in cache#J2.", "Add metrics, waits with N1, API-first migration tracked in N1."}
	if len(got) != len(want) {
		t.Fatalf("Compound26/With26: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Compound26/With26: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}
