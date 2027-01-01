package pose

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// ReviewJudgedFollowUp is an open follow-up of the scope's spec that says
// why it waits: the brief lists it so a reviewer does not report it again
// without disputing its reason (spec pose-review-brief-lists-judged-follow-ups
// R1).
type ReviewJudgedFollowUp struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Spec names the spec that recorded the follow-up when the scope holds
	// more than one; the id is then qualified as <spec>#J<N>.
	Spec string `json:"spec,omitempty"`
}

// judgedFollowUpReasonRE finds the words that say why a follow-up waits.
var judgedFollowUpReasonRE = regexp.MustCompile(`(?i)\b(?:waits (?:because|with|for)|espera (?:porque|com))\b`)

// judgedFollowUpOwnershipRE is the trailing ownership group of a follow-up.
var judgedFollowUpOwnershipRE = regexp.MustCompile(`\s*\(owner:[^)]*\)\s*$`)

// judgedFollowUpMaxText bounds the text of one listed follow-up.
const judgedFollowUpMaxText = 1200

// judgedFollowUpMinHead is the least of a long follow-up's head kept before
// its reason: enough to name the item, so a reason up to the bound less
// this and the separator is listed whole (batch round 27,
// N5-ReasonCapacity; it was 120, which dropped reasons a shorter head would
// have fit).
const judgedFollowUpMinHead = 32

// ParseJudgedFollowUps reads the open follow-ups of a spec body's Final
// Report `### Follow-ups` section that say why they wait, numbered J1, J2, …
// in the order they are written. It reads them as the follow-up reader
// does: HTML comments removed, a bullet wrapped across lines joined, only
// the Final Report's section (batch round 23, JParser).
func ParseJudgedFollowUps(body string) []ReviewJudgedFollowUp {
	var out []ReviewJudgedFollowUp
	body = followupHTMLCommentRE.ReplaceAllString(body, "")
	inFinal, inFollowups := false, false
	// A bullet's lines are gathered and joined once, at its end: each
	// continuation does not copy the growing bullet (batch round 43, brief
	// Wrap21).
	var pending strings.Builder
	flush := func() {
		item := pending.String()
		pending.Reset()
		parsed := followupDispositionRE.FindStringSubmatch(item)
		if parsed == nil || parsed[1] != "open" {
			return
		}
		text, _, _, _, _, _ := ParseFollowupMeta(strings.TrimSpace(parsed[3]))
		text = strings.TrimSpace(judgedFollowUpOwnershipRE.ReplaceAllString(text, ""))
		// The marker opens a reason clause attached to the follow-up: at its
		// start or after a clause boundary, never inside the description
		// ("the worker waits for a lease"; batch round 28, N6MarkerContext).
		// A marker with no explanation after it is no reason (batch round
		// 24, N2Empty): the first marker that opens a clause and has words
		// is the reason, so an empty one before a complete one does not
		// discard the item (batch round 32, N10Marker).
		var loc []int
		for _, at := range judgedFollowUpReasonRE.FindAllStringIndex(text, -1) {
			if !judgedReasonClauseStart(text[:at[0]]) && !judgedCommaDeferral(text[:at[0]], text[at[0]:at[1]], text[at[1]:]) {
				continue
			}
			if !judgedFollowUpReasonHasWords(text[at[1]:]) {
				continue
			}
			loc = at
			break
		}
		if loc == nil {
			return
		}
		bounded, whole := boundJudgedText(text, loc[0])
		if !whole {
			return
		}
		out = append(out, ReviewJudgedFollowUp{ID: fmt.Sprintf("J%d", len(out)+1), Text: bounded})
	}
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.HasPrefix(line, "## ") {
			flush()
			heading := strings.TrimSpace(strings.TrimLeft(line, "#0123456789. "))
			inFinal = strings.HasPrefix(strings.ToLower(heading), "final report")
			inFollowups = false
			continue
		}
		if inFinal && strings.HasPrefix(line, "### ") {
			flush()
			inFollowups = strings.HasPrefix(strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "###"))), "follow-up")
			continue
		}
		if !inFollowups {
			continue
		}
		if match := followupBulletRE.FindStringSubmatch(line); match != nil {
			flush()
			pending.WriteString(match[1])
			continue
		}
		if pending.Len() > 0 {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				pending.WriteString(" ")
				pending.WriteString(trimmed)
			} else {
				flush()
			}
		}
	}
	flush()
	return out
}

// boundJudgedText bounds a follow-up to judgedFollowUpMaxText bytes and keeps
// its reason, which starts at reason: a long description is cut before it,
// never the reason itself (batch round 23, JReason).
func boundJudgedText(text string, reason int) (string, bool) {
	if len(text) <= judgedFollowUpMaxText {
		return text, true
	}
	// The head is normalized before the reason is measured: runs of space
	// are no part of the item (batch round 28, N6ReasonBoundary).
	head := strings.Join(strings.Fields(text[:reason]), " ")
	normalized := text[reason:]
	if head != "" {
		normalized = head + " " + normalized
	}
	if len(normalized) < len(text) {
		return boundJudgedText(normalized, len(normalized)-len(text[reason:]))
	}
	cut := func(s string, n int) string {
		if len(s) <= n {
			return s
		}
		for n > 0 && !delegation.Utf8RuneStart(s[n]) {
			n--
		}
		return s[:n]
	}
	// The reason is never cut: it keeps all the room but a short head, and
	// one that does not fit whole is not listed as judged, so a reviewer
	// may report the item again (batch round 26, R4Reason).
	headMin := min(reason, judgedFollowUpMinHead)
	why := text[reason:]
	if len(why) > judgedFollowUpMaxText-headMin-len(" … ") {
		return "", false
	}
	head = cut(text[:reason], judgedFollowUpMaxText-len(why)-len(" … "))
	if len(head) < reason {
		head = strings.TrimSpace(head) + " … "
	}
	return head + why, true
}

// judgedReasonClauseStart tells whether a wait marker after before opens a
// clause about the follow-up: before is empty, ends with a sentence or
// clause boundary (. ; : — – -), or ends with the follow-up named as the
// subject ("it", "this", "the follow-up"). After a comma or an opening
// parenthesis the marker may be one of the item's own verbs ("verify the
// worker connects, waits because the queue is empty, then exits"; "startup
// (waits for a lease)"), so only a named subject makes it a reason there
// (batch round 30, N8Worker; batch round 31, N9Parenthesis).
func judgedReasonClauseStart(before string) bool {
	return judgedReasonClauseStartAt(before, 0)
}

// judgedSubjectDepth bounds how many named subjects a clause start looks
// through ("this follow-up", then "it"): a chain of them is not read word
// by word to its start (batch round 32, N10Cost).
const judgedSubjectDepth = 2

// lastFields returns at most n of the last whitespace-separated fields of
// s, read from its end, without splitting the whole text (batch round 32,
// N10Cost).
func lastFields(s string, n int) []string {
	var out []string
	end := len(s)
	for len(out) < n {
		for end > 0 {
			r, size := utf8.DecodeLastRuneInString(s[:end])
			if !unicode.IsSpace(r) {
				break
			}
			end -= size
		}
		if end == 0 {
			break
		}
		start := end
		for start > 0 {
			r, size := utf8.DecodeLastRuneInString(s[:start])
			if unicode.IsSpace(r) {
				break
			}
			start -= size
		}
		out = append([]string{s[start:end]}, out...)
		end = start
	}
	return out
}

func judgedReasonClauseStartAt(before string, depth int) bool {
	trimmed := strings.TrimRightFunc(before, unicode.IsSpace)
	if trimmed == "" {
		return true
	}
	for _, end := range []string{".", ";", ":", "—", "–", "-"} {
		if strings.HasSuffix(trimmed, end) {
			return true
		}
	}
	// "It waits because" and "this waits for": the follow-up is the
	// subject, after a sentence boundary or at the start.
	// A word opening a parenthesis is read without it: "(this waits for"
	// names the subject as "this waits for" does.
	if depth >= judgedSubjectDepth {
		return false
	}
	raw := lastFields(trimmed, 2)
	fields := make([]string, len(raw))
	for i := range raw {
		fields[i] = strings.TrimLeft(raw[i], "(")
	}
	last := strings.ToLower(fields[len(fields)-1])
	// "(it waits" names no item: inside a parenthesis the pronoun is as
	// likely the description's own subject ("the worker (it waits for a
	// lease)"); only "this" names the item there (batch round 32,
	// N10Pronoun).
	// A parenthesis apart from the pronoun, "( it waits", opens it too
	// (batch round 39, brief Space17).
	if last == "it" && (strings.HasPrefix(raw[len(raw)-1], "(") || len(raw) >= 2 && strings.HasSuffix(raw[len(raw)-2], "(")) {
		return false
	}
	if last == "it" || last == "this" || last == "isto" || last == "isso" {
		return judgedSubjectClauseStartAt(strings.TrimSuffix(trimmed, fields[len(fields)-1]), depth+1)
	}
	// "This follow-up waits because" and "o item espera porque": the
	// follow-up named as the subject (batch round 30, N8Missing).
	if len(fields) >= 2 && judgedSubjectNouns[last] && judgedSubjectDeterminers[strings.ToLower(fields[len(fields)-2])] {
		// The noun is stripped before the determiner is located, so the
		// "o" of "o follow-up" is not found inside "follow-up" (batch round
		// 31, N9Subject).
		withoutNoun := strings.TrimRightFunc(strings.TrimSuffix(trimmed, fields[len(fields)-1]), unicode.IsSpace)
		return judgedSubjectClauseStartAt(strings.TrimSuffix(withoutNoun, fields[len(fields)-2]), depth+1)
	}
	return false
}

// judgedSubjectClauseStart tells whether a named subject opens a clause:
// what judgedReasonClauseStart takes, or a comma or an opening parenthesis,
// since the subject itself ties the reason to the follow-up.
func judgedSubjectClauseStartAt(before string, depth int) bool {
	trimmed := strings.TrimRightFunc(before, unicode.IsSpace)
	if strings.HasSuffix(trimmed, ",") || strings.HasSuffix(trimmed, "(") {
		return true
	}
	return judgedReasonClauseStartAt(before, depth)
}

// judgedCommaDeferral admits a marker right after a comma when its clause
// is a deferral, not one verb of a series: "Add metrics, waits because the
// schema changes" defers the item, while "the worker connects, waits for a
// signal, then exits" coordinates the worker's verbs (batch round 32,
// N10Comma).
// After a comma only the causal marker defers: "waits for a lease and
// exits" is one more verb of the series, with or without a comma before
// its last verb, where "waits because" ties a reason to the item (batch
// round 33, N11CommaSeries).
func judgedCommaDeferral(before, marker, after string) bool {
	if !strings.HasSuffix(strings.TrimRightFunc(before, unicode.IsSpace), ",") {
		return false
	}
	// A wait with or for another follow-up, named by its identifier, is an
	// explicit dependency, as "waits because" is a cause: "Add cache
	// metrics, waits with N1 because both depend on the schema release"
	// defers the item (batch round 34, brief N12Dependency). "waits for a
	// lease" names no follow-up and stays one verb of a series.
	if !judgedCausalMarkerRE.MatchString(marker) && !judgedDependency(after, judgedWithMarkerRE.MatchString(marker)) && !(judgedWithMarkerRE.MatchString(marker) && judgedCapsDependencyRE.MatchString(after)) {
		return false
	}
	clause := after
	if end := judgedReasonSentenceEndRE.FindStringIndex(clause); end != nil {
		clause = clause[:end[0]]
	}
	return !judgedCoordinationRE.MatchString(clause)
}

// judgedDependencyRE opens a clause with a follow-up's identifier, such as
// N1, J2, F03 or R11-N4, as a dependency names the item it waits with.
// The identifier must close the clause or open its reason: "waits for
// SIGUSR1 and exits" names a signal, one more verb of the worker's series,
// not an item it waits with (batch round 35, brief Signal13). Several
// identifiers joined by a comma, "and" or "e" are one dependency ("waits
// with N1 and J2 because ..."), and a reason word ends at a space or the
// end, not at Go's ASCII word boundary, which never follows "até" (batch
// round 36, brief Joint14 and Ate14).
//
// A name of two or more capitals, such as BP209 or SIGUSR1, is ambiguous between an
// item and a signal or constant: it defers only with a causal word, never
// with a word of time or manner such as until or as (batch round 38, brief
// Signal16). A list that holds one keeps that rule, whatever its other
// members: "waits with N1 and BP209 because" defers in either order (batch
// round 39, brief Joint17).
//
// A comma closes the identifier only before a word in lower case or the
// end: "waits for N1, SIGUSR1 until shutdown" goes on to a name of
// capitals, which keeps its own rule (batch round 40, brief Prefix18).
// A word of letters only after the comma is prose, whatever its case:
// "waits with N1, API migration tracked in N1" defers (batch round 41,
// brief Comma19). A name of capitals qualified by its spec, such as
// cache#BP209, is an item, never a signal: it defers like any identifier
// (batch round 41, brief Qualified19).
var judgedDependencyRE = regexp.MustCompile(`^\s+(?:` + judgedIDList(`(?:`+judgedIDPattern+`|`+judgedQualifiedCapsIDPattern+`)`) + `(?:[.;!?]|,(?:\s+[\pL\pN]|\s*$)|\s*$)|` + judgedIDList(`(?:`+judgedIDPattern+`|`+judgedMixedIDPattern+`|`+judgedQualifiedCapsIDPattern+`)`) + `\s+(?:because|since|until|as|porque|pois|até)(?:[\s,;:]|$))`)

// judgedDependency reports whether after opens with a dependency on
// another follow-up. After the identifier's comma, a word in lower case of
// letters only is prose: "waits with N1, API migration tracked in N1".
// Names, words with a capital or a digit such as SIGTERM, event2, v2 or
// API V2, are prose only when such a word of the clause follows them, and
// never when it is a word of time or manner: "waits for N1, SIGTERM until
// shutdown" and "waits for N1, event2 until shutdown" name what the worker
// waits for, where "waits with N1, API V2 migration tracked in N1" defers
// (batch round 42, brief Signal20 and Version20; batch round 43, brief
// Event21 and Prose21).
//
// A wait with another follow-up is a joint deferral whatever word of time
// follows the list: "waits with N1, J2 after schema approval" defers, where
// a worker that waits for N1, SIGUSR1 before shutdown does not (batch round
// 45, brief Time23).
func judgedDependency(after string, with bool) bool {
	if !judgedDependencyRE.MatchString(after) {
		return false
	}
	// A whole list of identifiers closing the clause is the dependency,
	// before any of its members is read as prose: "waits with N1, J2."
	// (batch round 44, brief Joint22).
	if judgedCompleteListRE.MatchString(after) {
		return true
	}
	m := judgedAfterCommaRE.FindStringSubmatch(after)
	if m == nil {
		return true
	}
	rest, named := m[1], false
	for {
		end := judgedNameWordEnd(rest)
		word := rest[:end]
		if word == "" {
			return false
		}
		// A capital name joined to its modifier by a hyphen may be what the
		// worker waits on, SIGTERM-triggered or EOF-triggered, or a word of
		// the reason, API-first or UTF8-only, and no reading of the word
		// tells which (batch rounds 45 to 49). It is read on the safe side:
		// not a deferral, so the follow-up is shown to the reviewer, never
		// hidden (spec D2, decided by the maintainer).
		if head, _, joined := strings.Cut(word, "-"); joined && judgedSignalNameRE.MatchString(head) {
			return false
		}
		if judgedLowerWord(word) {
			return !named || with || !judgedTimeOrMannerWords[word]
		}
		named = true
		tail := rest[end:]
		rest = strings.TrimLeftFunc(tail, unicode.IsSpace)
		if len(rest) == len(tail) {
			return false
		}
	}
}

// judgedNameWordEnd is where the word that opens s ends: letters and
// digits, joined by a dot or a hyphen before another letter or digit, so a dotted
// version such as v2.1 is one word (batch round 44, brief Version22).
func judgedNameWordEnd(s string) int {
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			i += size
			continue
		}
		// A dot or a hyphen before another letter or digit joins one word:
		// v2.1, roll-out, event-2, API-first (batch round 44, brief
		// Version22; batch round 46, brief Digit24 and Mixed24). The scan is
		// linear (batch round 46, brief Prefix24).
		if (r == '.' || r == '-') && i > 0 && i+size < len(s) {
			next, _ := utf8.DecodeRuneInString(s[i+size:])
			if unicode.IsLetter(next) || unicode.IsNumber(next) {
				i += size
				continue
			}
		}
		break
	}
	return i
}

// judgedCompleteListRE is an identifier list that closes the clause.
//
// Its punctuation must end the sentence, a space or the end after it:
// "waits for N1, V2.1 until shutdown" goes on past V2 (batch round 45,
// brief Dot23).
var judgedCompleteListRE = regexp.MustCompile(`^\s+` + judgedIDList(`(?:`+judgedIDPattern+`|`+judgedQualifiedCapsIDPattern+`)`) + `(?:[.;!?](?:\s|$)|\s*$)`)

// judgedSignalNameRE is a capital name of two or more capitals and digits
// that begins with a capital, such as SIGTERM, EOF, IRQ2, API or UTF8: any
// of them joined by a hyphen is read on the safe side.
var judgedSignalNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9]+$`)

// judgedLowerWord is a word of lower-case letters only, a compound joined
// by hyphens included (batch round 45, brief Hyphen23).
func judgedLowerWord(word string) bool {
	if word == "" || strings.HasPrefix(word, "-") || strings.HasSuffix(word, "-") {
		return false
	}
	for _, r := range word {
		if !unicode.IsLower(r) && r != '-' {
			return false
		}
	}
	return true
}

// judgedAfterCommaRE is an identifier list closed by a comma before a
// word; its group is the clause from that word on.
var judgedAfterCommaRE = regexp.MustCompile(`(?s)^\s+` + judgedIDList(`(?:`+judgedIDPattern+`|`+judgedQualifiedCapsIDPattern+`)`) + `,\s+([\pL\pN].*)$`)

// judgedTimeOrMannerWords tie a name of capitals to the worker's wait.
// A word of time after a name, such as before in "waits for N1, SIGUSR1
// before shutdown", ties the name to the wait too (batch round 44, brief
// Signal22).
var judgedTimeOrMannerWords = map[string]bool{"until": true, "as": true, "while": true, "unless": true, "before": true, "after": true, "during": true, "when": true, "once": true, "até": true, "enquanto": true, "antes": true, "depois": true, "durante": true, "quando": true}

// judgedCapsDependencyRE is a list that holds a name of capitals, opening
// its causal reason. It defers only in an item's context, a wait with
// another follow-up: "waits for Timer1 and IRQ2 because the device
// requires both events" names the events a worker waits for, one more
// verb of its series (batch round 40, brief Events18).
var judgedCapsDependencyRE = regexp.MustCompile(`^\s+` + judgedIDList(`(?:`+judgedIDPattern+`|`+judgedMixedIDPattern+`|`+judgedCapsIDPattern+`)`) + `\s+(?:because|since|porque|pois)(?:[\s,;:]|$)`)

// judgedWithMarkerRE is the marker of a wait with another item.
var judgedWithMarkerRE = regexp.MustCompile(`(?i)^(waits with|espera com)$`)

// judgedIDList is one identifier of pattern, or several joined by a comma,
// "and" or "e".
func judgedIDList(pattern string) string {
	return pattern + `(?:\s*,\s*` + pattern + `|\s+(?:and|e)\s+` + pattern + `)*`
}

// judgedIDPattern is a follow-up's identifier that may close the clause on
// its own: one capital, lower-case letters, digits and an optional
// capitalized suffix, optionally qualified by a spec (N1, F03, R11-N4,
// N12Dependency, cache#J2). An all-capital word with digits, such as
// SIGUSR1, ending the sentence is a name, not a follow-up (batch round 36,
// brief Signal14 and Names14).
const judgedIDPattern = `(?:[a-z0-9][a-z0-9-]*#)?(?:R[0-9]+-)?[A-Z][a-z]*[0-9]+(?:[A-Z][A-Za-z0-9]*)?`

// judgedMixedIDPattern is an identifier with a lowercase letter before its
// digits, such as BusyDiagnostic5; judgedCapsIDPattern one of capitals
// only, such as BP209.
const judgedMixedIDPattern = `(?:[a-z0-9][a-z0-9-]*#)?(?:R[0-9]+-)?[A-Z][A-Za-z]*[a-z][A-Za-z]*[0-9]+[A-Za-z0-9]*`
const judgedQualifiedCapsIDPattern = `[a-z0-9][a-z0-9-]*#(?:R[0-9]+-)?[A-Z]{2,}[0-9]+[A-Za-z0-9]*`
const judgedCapsIDPattern = `(?:[a-z0-9][a-z0-9-]*#)?(?:R[0-9]+-)?[A-Z]{2,}[0-9]+[A-Za-z0-9]*`

// judgedCausalMarkerRE is the marker that states a cause.
var judgedCausalMarkerRE = regexp.MustCompile(`(?i)^(waits because|espera porque)$`)

// judgedCoordinationRE is a further verb of the same series.
var judgedCoordinationRE = regexp.MustCompile(`(?i)(,\s*(then|and|e|depois)\b)|\b(and then|e depois)\b`)

// judgedSubjectNouns and judgedSubjectDeterminers name the follow-up
// itself as a reason's subject.
var (
	judgedSubjectNouns        = map[string]bool{"follow-up": true, "followup": true, "item": true}
	judgedSubjectDeterminers  = map[string]bool{"this": true, "the": true, "este": true, "esse": true, "o": true}
	judgedReasonSentenceEndRE = regexp.MustCompile(`[.;!?](\s|$)`)
)

// judgedFollowUpReasonHasWords reports whether the text after a wait marker
// explains it: at least one letter or digit before the end.
func judgedFollowUpReasonHasWords(rest string) bool {
	// Only the reason's own clause counts: letters of the next sentence
	// are no explanation (batch round 30, N8Empty).
	if end := judgedReasonSentenceEndRE.FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	for _, r := range rest {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// judgedFollowUpsOf collects the judged follow-ups of the scope's specs,
// qualifying each id by its spec when there is more than one.
func judgedFollowUpsOf(readScope reviewScopeReader, scope ScopeRef) ([]ReviewJudgedFollowUp, error) {
	// A failed read is said, never taken for a spec with no judged
	// follow-up (batch round 23, JRead).
	specs, err := readScope(scope)
	if err != nil {
		return nil, fmt.Errorf("pose: the judged follow-ups of %s could not be read: %w", scope.Kind+":"+scope.Slug, err)
	}
	var out []ReviewJudgedFollowUp
	for _, spec := range specs {
		for _, f := range ParseJudgedFollowUps(spec.Body) {
			if len(specs) > 1 {
				f.ID, f.Spec = spec.Slug+"#"+f.ID, spec.Slug
			}
			out = append(out, f)
		}
	}
	return out, nil
}
