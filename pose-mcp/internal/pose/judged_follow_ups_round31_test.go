package pose

import (
	"strings"
	"testing"
	"time"
)

// Batch round 31, N9Parenthesis and N9Subject: a parenthesis or a comma
// before the marker admits the item's own verb, so only a named subject
// makes a reason there; and the determiner of a lowercase Portuguese
// subject is found before its noun, not inside it.
func TestAJudgedReasonNamesTheFollowUp(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify worker startup (waits for a lease before starting)\n" +
		"- [open] Verify the worker connects, waits because the queue is empty, then exits\n" +
		"- [open] Corrigir cache: o follow-up espera porque a API vai mudar\n" +
		"- [open] Tune the pool (this waits for the load test)\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Corrigir cache: o follow-up espera porque a API vai mudar", "Tune the pool (this waits for the load test)"}
	if len(got) != len(want) {
		t.Fatalf("read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 32, N10Marker: an empty marker before a complete reason does
// not discard the item.
func TestAnEmptyMarkerBeforeAReasonKeepsTheItem(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Repair cache: waits because. This follow-up waits for the schema release.\n"
	if got := ParseJudgedFollowUps(body); len(got) != 1 {
		t.Fatalf("N10Marker: the complete reason was discarded: %+v", got)
	}
}

// Batch round 32, N10Cost: a long run of rejected markers is read in time
// linear in the text, not field by field to its start for each marker.
func TestRejectedMarkersDoNotRescanTheText(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n- [open] " + strings.Repeat("worker waits for x ", 20000) + "\n"
	start := time.Now()
	ParseJudgedFollowUps(body)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("N10Cost: 20000 rejected markers took %s", elapsed)
	}
	if got := lastFields("a b  c\t", 2); len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("lastFields: %q", got)
	}
}

// Batch round 32, N10Pronoun and N10Comma: "(it waits" is the description's
// own subject, while a comma before a deferral without a further verb of the
// series defers the item.
func TestACommaDefersAndAParenthesizedPronounDoesNot(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify startup of the worker (it waits for a lease before connecting)\n" +
		"- [open] Add cache metrics, waits because the follow-up depends on the new schema\n" +
		"- [open] Verify the worker connects, waits because the queue is empty, then exits\n" +
		"- [open] Bound the lock, waits because it is held for milliseconds\n" +
		// Batch round 33, N11CommaSeries: a series whose last verb follows
		// "and" without a comma coordinates the worker's verbs.
		"- [open] Verify the worker connects, waits for a lease and exits.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Add cache metrics, waits because the follow-up depends on the new schema", "Bound the lock, waits because it is held for milliseconds"}
	if len(got) != len(want) {
		t.Fatalf("N10Pronoun/N10Comma: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 34, brief N12Dependency: after a comma, a wait with or for
// another follow-up named by its identifier is an explicit dependency and
// defers the item, in both languages, beside the worker's series, which
// does not.
func TestACommaDependencyOnAnotherFollowUpDefers(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add cache metrics, waits with N1 because both depend on the schema release.\n" +
		"- [open] Bound the retry, waits for J2, which changes the budget.\n" +
		"- [open] Medir o cache, espera com F03 porque ambos dependem do schema.\n" +
		"- [open] Verify the worker connects, waits for a lease and exits.\n" +
		"- [open] Verify the worker connects, waits for a lease, then exits.\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1 and exits.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Add cache metrics, waits with N1 because both depend on the schema release.",
		"Bound the retry, waits for J2, which changes the budget.",
		"Medir o cache, espera com F03 porque ambos dependem do schema.",
	}
	if len(got) != len(want) {
		t.Fatalf("N12Dependency: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("N12Dependency: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 36, brief Ate14 and Joint14: a Portuguese "até" reason and a
// wait with two follow-ups both defer the item; a signal before a further
// verb still does not.
func TestJointAndAteDependenciesDefer(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Medir o cache, espera com F03 até a API mudar.\n" +
		"- [open] Add metrics, waits with N1 and J2 because both block delivery.\n" +
		"- [open] Add metrics, waits with N1, J2 because both block delivery.\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1 and exits.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Medir o cache, espera com F03 até a API mudar.",
		"Add metrics, waits with N1 and J2 because both block delivery.",
		"Add metrics, waits with N1, J2 because both block delivery.",
	}
	if len(got) != len(want) {
		t.Fatalf("Ate14/Joint14: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Ate14/Joint14: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 36, brief Signal14 and Names14: a signal ending the sentence
// is no dependency, while a suffixed or qualified identifier is one.
func TestSignalsAndQualifiedIDsAreJudged(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1.\n" +
		"- [open] Add metrics, waits with N12Dependency because both block delivery.\n" +
		"- [open] Add metrics, waits with cache#J2 because both block delivery.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Add metrics, waits with N12Dependency because both block delivery.",
		"Add metrics, waits with cache#J2 because both block delivery.",
	}
	if len(got) != len(want) {
		t.Fatalf("Signal14/Names14: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Signal14/Names14: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 37, brief Case15 and Cause15: a mixed-case or acronym
// identifier with an explicit reason defers, as does a reason word followed
// by a comma; a signal ending the sentence still does not.
func TestMixedCaseIDsAndPunctuatedReasonsDefer(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Add metrics, waits with BusyDiagnostic5 because both require the schema.\n" +
		"- [open] Add metrics, waits with BP209 because both require the schema.\n" +
		"- [open] Add metrics, waits with N1 because, like N1, it requires the new schema.\n" +
		"- [open] Verify the worker connects, waits for SIGUSR1.\n" +
		// Batch round 38, brief Signal16: a capital name with a word of
		// time is worker behavior, not a deferral.
		"- [open] Verify the worker connects, waits for SIGUSR1 until shutdown.\n" +
		"- [open] Verify the worker connects, waits for SIGTERM as its stop.\n"
	got := ParseJudgedFollowUps(body)
	want := []string{
		"Add metrics, waits with BusyDiagnostic5 because both require the schema.",
		"Add metrics, waits with BP209 because both require the schema.",
		"Add metrics, waits with N1 because, like N1, it requires the new schema.",
	}
	if len(got) != len(want) {
		t.Fatalf("Case15/Cause15: read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("Case15/Cause15: follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}
