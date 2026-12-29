package pose

// Accepted limits (spec pose-review-declared-threat-model): a spec declares
// the residual limits of a guarantee it makes, each with a stable id and why
// it is accepted. The review plan seals them; the brief lists them; a
// reviewer classifies a finding that falls inside one as within that limit,
// or disputes the limit as a finding of its own. A declared limit never
// hides a defect inside the declared scope: it is visible in the bundle, the
// brief and the attestation.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// ReviewAcceptedLimit is one declared residual limit.
type ReviewAcceptedLimit struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Spec names the spec that declared the limit when the scope holds more
	// than one; the id is then qualified as <spec>#L<N> (review round 1, N1).
	Spec string `json:"spec,omitempty"`
}

// acceptedLimitMarkerRE finds the marker where a sentence opens, after the
// assumption: "<assumption>. Accepted because <reason>." A marker inside a
// sentence ("Not accepted because") is not one (review round 3, N1).
var acceptedLimitMarkerRE = regexp.MustCompile(`[.;:!?]\s+(?:Accepted because|Aceito porque)\s+`)

// acceptedLimitReasonWordRE is a word with at least one letter.
var acceptedLimitReasonWordRE = regexp.MustCompile(`\p{L}+`)

// hasAcceptedLimitReason reads an entry as written: an assumption of at
// least two words, then the marker opening a sentence, then a reason of at
// least two words in that same sentence. A marker alone, punctuation, a
// missing assumption or a reason borrowed from a later sentence does not say
// why a limit is accepted (review rounds 1–4).
func hasAcceptedLimitReason(text string) bool {
	loc := acceptedLimitMarkerRE.FindStringIndex(text)
	if loc == nil {
		return false
	}
	assumption, rest := text[:loc[0]], text[loc[1]:]
	if end := strings.IndexAny(rest, ".;!?"); end >= 0 {
		rest = rest[:end]
	}
	return len(acceptedLimitReasonWordRE.FindAllString(assumption, -1)) >= 2 && len(acceptedLimitReasonWordRE.FindAllString(rest, -1)) >= 2
}

// ParseAcceptedLimits reads the `### Accepted limits` section of a spec body.
// It returns the limits and the problems that keep the section from being
// read as written: a bullet that is not `- L<N>: ...`, a repeated id, or a
// limit that does not say why it is accepted ("Accepted because ..." or
// "Aceito porque ...").
//
// The body is read with a CommonMark parser, as association links are (ADR
// 2026-11-14-governance-association-links-are-read-with-a-commonmark-parser;
// spec pose-residuals-after-2026-11-28 D3): what Markdown hides in a comment,
// a code block or a code span is never a limit, and the section is the one a
// reader sees. Inside the section the reading stays fail-closed (review
// rounds 8 to 10 of pose-review-declared-threat-model): it holds only limits,
// each one bullet item whose wrapped lines are indented deeper than its
// marker; any other block (prose, a lazy continuation, a nested list, a code
// block, another kind of item) is reported and the limit it belongs to or
// follows is not sealed, and any comment marker refuses the whole section.
func ParseAcceptedLimits(body string) ([]ReviewAcceptedLimit, []string) {
	src := []byte(body)
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	var limits []ReviewAcceptedLimit
	var problems []string
	type entry struct {
		id, text string
		bad      bool
	}
	var entries []entry
	report := func(line, why string) {
		// The quoted line is cut, never the reason after it (review round 2,
		// N10).
		problems = append(problems, "accepted limits: "+quoteLedgerText(TruncateUTF8(strings.TrimSpace(line), acceptedLimitQuoteBytes))+" "+why)
		if len(entries) > 0 && !entries[len(entries)-1].bad {
			entries[len(entries)-1].bad = true
		}
	}
	// A comment Markdown never closes hides the rest of the spec, wherever it
	// opens.
	// Raw HTML passes into the rendered page as written, so a comment one
	// raw HTML piece opens stays open over the Markdown after it until a
	// later piece closes it. The pieces are read in document order: a section
	// heading met while a comment is open is hidden, and a comment still open
	// at the end hides the rest of the spec; both are reported, never read as
	// an empty section (round 2 of pose-residuals-after-2026-11-28, N1).
	// A comment block whose text outside its comments reads as the section's
	// heading (one that ends or starts on the heading's line) is reported as
	// well (review round 1 of pose-review-declared-limits-followups, N2).
	open, hiddenHeading, sharedLine := false, false, false
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch b := n.(type) {
		case *ast.HTMLBlock:
			var all strings.Builder
			lines := b.Lines()
			for k := 0; k < lines.Len(); k++ {
				seg := lines.At(k)
				all.Write(seg.Value(src))
			}
			if b.HasClosure() {
				all.Write(b.ClosureLine.Value(src))
			}
			block := all.String()
			open = markdownCommentStateAfter(open, block)
			if b.HTMLBlockType == ast.HTMLBlockType2 {
				for _, l := range strings.Split(markdownCommentRE.ReplaceAllString(block, " "), "\n") {
					if hiddenAcceptedLimitsHeadingRE.MatchString(l) {
						sharedLine = true
					}
				}
			}
		case *ast.Image:
			// Alt text is not emitted as HTML: raw HTML in it opens or closes
			// nothing on the page (round 3, N2).
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			for k := 0; k < b.Segments.Len(); k++ {
				seg := b.Segments.At(k)
				open = markdownCommentStateAfter(open, string(seg.Value(src)))
			}
		case *ast.Heading:
			if text, _ := markdownInlineText(b, src); open && isAcceptedLimitsHeading(text) {
				hiddenHeading = true
			}
		}
		return ast.WalkContinue, nil
	})
	switch {
	case open:
		return nil, []string{"accepted limits: an unterminated HTML comment hides the rest of the spec"}
	case hiddenHeading:
		return nil, []string{"accepted limits: the section heading is inside an HTML comment that raw HTML opened; write the limits outside comments"}
	case sharedLine:
		return nil, []string{"accepted limits: the section heading shares its line with an HTML comment; write it without comments"}
	}
	// A section heading nested in another block is shown, but is not where a
	// reader of the spec looks for it: it is reported (round 2, N6).
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if _, top := n.(*ast.Heading); top {
			continue
		}
		nested := false
		_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
			if h, ok := c.(*ast.Heading); entering && ok {
				if text, _ := markdownInlineText(h, src); isAcceptedLimitsHeading(text) {
					nested = true
					return ast.WalkStop, nil
				}
			}
			return ast.WalkContinue, nil
		})
		if nested {
			return nil, []string{"accepted limits: the section heading is nested in another block; write it unindented at the top level"}
		}
	}
	refused := false
	refuse := func(why string) {
		if !refused {
			problems = append(problems, "accepted limits: "+why)
		}
		refused = true
	}
	in := false
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			heading, html := markdownInlineText(h, src)
			line := markdownSourceLine(src, h)
			// Only an unindented ATX heading, its '#' first as written, ends
			// the section: a setext underline or an empty or indented heading
			// would cut a limit a reader takes as whole (round 2, N2).
			atx := markdownIndent(line) == 0 && atxHeadingLineRE.MatchString(line)
			switch {
			case in && !atx:
				// An indented heading inside the section: written as one it
				// would end the section and cut a limit (R1 of
				// pose-review-declared-limits-followups; review round 1, N5).
				report(line, "is a heading-like line in the accepted limits section that does not end it (only an unindented '#' heading does); write each limit as one item")
				if html || markdownHasCommentMarker(line) {
					refuse("the section holds an HTML comment marker; write the limits without comments")
				}
				continue
			case (html || markdownHasCommentMarker(heading)) && readsAsAcceptedLimitsHeading(heading):
				// A heading that reads as the section's only once a comment or
				// a stray marker is taken out (R3; review round 3, N12).
				refuse("the section heading holds an HTML comment marker; write it without comments")
				in = true
				continue
			}
			in = isAcceptedLimitsHeading(heading)
			continue
		}
		if !in {
			continue
		}
		if markdownBlockHasCommentMarker(n, src) {
			refuse("the section holds an HTML comment marker; write the limits without comments")
			continue
		}
		if markdownBlockHasRawHTML(n) {
			// Raw HTML may hide what a limit says (round 2, N4).
			refuse("the section holds raw HTML; write the limits without it")
			continue
		}
		list, ok := n.(*ast.List)
		if !ok {
			why := "is neither a limit nor indented under one; the section holds only limits"
			switch n.(type) {
			case *ast.FencedCodeBlock:
				why = "is a code fence; examples belong outside the section"
			case *ast.CodeBlock:
				why = "is indented code; examples belong outside the section"
			}
			for _, line := range markdownBlockLines(n, src) {
				report(line, why)
			}
			continue
		}
		for item := list.FirstChild(); item != nil; item = item.NextSibling() {
			first := markdownSourceLine(src, item)
			if list.IsOrdered() {
				report(first, "is not written as '- L<N>: <assumption>. Accepted because <reason>.'")
				entries = append(entries, entry{bad: true})
				continue
			}
			marker := markdownIndent(first)
			var parts []string
			var bad []func()
			for child := item.FirstChild(); child != nil; child = child.NextSibling() {
				switch c := child.(type) {
				case *ast.Paragraph, *ast.TextBlock:
					lines := c.Lines()
					for k := 0; k < lines.Len(); k++ {
						seg := lines.At(k)
						raw := markdownLineAt(src, seg.Start)
						if (k > 0 || len(parts) > 0) && markdownIndent(raw) <= marker {
							// A lazy continuation: Markdown joins it, a reader
							// of the file may not (review rounds 8 to 10).
							line := raw
							bad = append(bad, func() { report(line, "is neither a limit nor indented under one; the section holds only limits") })
						}
						parts = append(parts, strings.TrimSpace(string(seg.Value(src))))
					}
				case *ast.List:
					line := markdownSourceLine(src, c)
					bad = append(bad, func() { report(line, "is a nested list; write the limit as one item") })
				case *ast.Heading:
					line := markdownSourceLine(src, c)
					bad = append(bad, func() {
						report(line, "is a heading-like line in the accepted limits section that does not end it (only an unindented '#' heading does); write each limit as one item")
					})
				case *ast.FencedCodeBlock:
					for _, line := range markdownBlockLines(c, src) {
						line := line
						bad = append(bad, func() { report(line, "is a code fence; examples belong outside the section") })
					}
				default:
					for _, line := range markdownBlockLines(c, src) {
						line := line
						bad = append(bad, func() { report(line, "is neither a limit nor indented under one; the section holds only limits") })
					}
				}
			}
			m := acceptedLimitItemRE.FindStringSubmatch(strings.Join(parts, " "))
			if m == nil {
				report(first, "is not written as '- L<N>: <assumption>. Accepted because <reason>.'")
				entries = append(entries, entry{bad: true})
				for _, b := range bad {
					b()
				}
				continue
			}
			entries = append(entries, entry{id: m[1], text: strings.TrimSpace(m[2])})
			for _, b := range bad {
				b()
			}
		}
	}
	if refused {
		return nil, boundProblems(problems)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.id == "" {
			continue
		}
		if seen[e.id] {
			problems = append(problems, "accepted limit "+TruncateUTF8(e.id, 40)+" is declared twice")
			continue
		}
		seen[e.id] = true
		if e.bad {
			problems = append(problems, "accepted limit "+TruncateUTF8(e.id, 40)+" is not sealed: part of it could not be read")
			continue
		}
		if !hasAcceptedLimitReason(e.text) {
			problems = append(problems, "accepted limit "+TruncateUTF8(e.id, 40)+" does not say why it is accepted ('Accepted because ...')")
			continue
		}
		limits = append(limits, ReviewAcceptedLimit{ID: e.id, Text: e.text})
	}
	return limits, boundProblems(problems)
}

// acceptedLimitProblemLimit bounds the problems one spec reports, and
// acceptedLimitProblemBytes the size of each.
const (
	acceptedLimitProblemLimit = 20
	acceptedLimitQuoteBytes   = 160
	acceptedLimitProblemBytes = 600
)

// boundProblems keeps the first problems and counts the rest (R4).
func boundProblems(problems []string) []string {
	// Each problem is bounded in size too (review round 1, N2).
	for i, p := range problems {
		problems[i] = TruncateUTF8(p, acceptedLimitProblemBytes)
	}
	if len(problems) <= acceptedLimitProblemLimit {
		return problems
	}
	rest := len(problems) - acceptedLimitProblemLimit
	return append(problems[:acceptedLimitProblemLimit:acceptedLimitProblemLimit], fmt.Sprintf("accepted limits: %d more problems not shown", rest))
}

// isAcceptedLimitsHeading reports whether a heading's text, its words read as
// Markdown shows them, is the section's heading (R1).
func isAcceptedLimitsHeading(heading string) bool {
	return acceptedLimitsHeadingRE.MatchString(strings.Join(strings.Fields(heading), " "))
}

// readsAsAcceptedLimitsHeading reports whether a heading holding a comment
// or a comment marker reads as the section's heading once they are taken
// out, or opens with the heading's first word and leaves a comment open
// (R3; review round 3, N12; round 1 of pose-residuals-after-2026-11-28, N3).
func readsAsAcceptedLimitsHeading(heading string) bool {
	stripped := markdownCommentRE.ReplaceAllString(heading, " ")
	stripped = strings.NewReplacer("<!--", " ", "-->", " ").Replace(stripped)
	// A raw HTML tag in the heading too (round 3, N3).
	stripped = markdownTagRE.ReplaceAllString(stripped, " ")
	if isAcceptedLimitsHeading(stripped) {
		return true
	}
	words := strings.Fields(stripped)
	open := strings.LastIndex(heading, "<!--") > strings.LastIndex(heading, "-->")
	return open && len(words) > 0 && (strings.EqualFold(words[0], "accepted") || strings.EqualFold(words[0], "limites"))
}

var (
	// acceptedLimitsHeadingRE is the text of the accepted limits heading.
	acceptedLimitsHeadingRE = regexp.MustCompile(`(?i)^(accepted limits|limites aceitos)$`)
	acceptedLimitItemRE     = regexp.MustCompile(`^(L[1-9][0-9]*):\s+(.+)$`)
	markdownCommentRE       = regexp.MustCompile(`(?s)<!--.*?-->`)
	markdownTagRE           = regexp.MustCompile(`<[^<>]*>`)
	// atxHeadingLineRE is an ATX heading line as written: one to six '#'
	// then a space or the end; a setext heading's first line is not one.
	atxHeadingLineRE = regexp.MustCompile(`^#{1,6}([ \t]|$)`)
	// hiddenAcceptedLimitsHeadingRE is a line of a comment that reads as the
	// section's heading once the comment markers are taken out.
	hiddenAcceptedLimitsHeadingRE = regexp.MustCompile(`(?i)^\s*#{1,6}\s+(accepted limits|limites aceitos)\s*#*\s*$`)
)

// markdownInlineText is the text Markdown shows for a block's inline content,
// with raw HTML kept as written, and whether it holds raw HTML.
func markdownInlineText(n ast.Node, src []byte) (string, bool) {
	var b strings.Builder
	html := false
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.RawHTML:
			html = true
			for k := 0; k < t.Segments.Len(); k++ {
				seg := t.Segments.At(k)
				b.Write(seg.Value(src))
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String(), html
}

// markdownHasCommentMarker reports whether s holds a comment marker.
func markdownHasCommentMarker(s string) bool {
	return strings.Contains(s, "<!--") || strings.Contains(s, "-->")
}

// markdownBlockHasCommentMarker reports whether a block, as written, holds a
// comment marker or raw HTML anywhere, in code too: inside the section any
// marker refuses it (spec pose-review-declared-limits-followups).
func markdownBlockHasCommentMarker(n ast.Node, src []byte) bool {
	if _, ok := n.(*ast.HTMLBlock); ok {
		return true
	}
	for _, line := range markdownBlockLines(n, src) {
		if markdownHasCommentMarker(line) {
			return true
		}
	}
	return false
}

// markdownBlockHasRawHTML reports whether a block holds inline raw HTML.
func markdownBlockHasRawHTML(n ast.Node) bool {
	found := false
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if _, ok := c.(*ast.RawHTML); entering && ok {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

// markdownCommentStateAfter is whether an HTML comment is open after s, read
// from open: an opener opens one, the next closer closes it.
func markdownCommentStateAfter(open bool, s string) bool {
	for {
		if open {
			end := strings.Index(s, "-->")
			if end < 0 {
				return true
			}
			s, open = s[end+3:], false
			continue
		}
		start := strings.Index(s, "<!--")
		if start < 0 {
			return false
		}
		s, open = s[start+4:], true
	}
}

// markdownBlockLines are the source lines a block spans, as written.
func markdownBlockLines(n ast.Node, src []byte) []string {
	start, end := markdownBlockRange(n)
	if start < 0 {
		return []string{"a " + strings.ToLower(n.Kind().String()) + " block"}
	}
	lineStart := bytesLastLineStart(src, start)
	if end > len(src) {
		end = len(src)
	}
	block := strings.TrimRight(string(src[lineStart:end]), "\n")
	var out []string
	for _, l := range strings.Split(block, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		out = []string{markdownSourceLine(src, n)}
	}
	return out
}

// markdownBlockRange is the byte range of the lines under n, or -1.
func markdownBlockRange(n ast.Node) (int, int) {
	start, end := -1, -1
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || c.Type() != ast.TypeBlock {
			return ast.WalkContinue, nil
		}
		lines := c.Lines()
		for k := 0; k < lines.Len(); k++ {
			seg := lines.At(k)
			if start < 0 || seg.Start < start {
				start = seg.Start
			}
			if seg.Stop > end {
				end = seg.Stop
			}
		}
		return ast.WalkContinue, nil
	})
	return start, end
}

// markdownSourceLine is the source line a block starts on, or its kind when
// it has no source line (an empty item or heading, a thematic break).
func markdownSourceLine(src []byte, n ast.Node) string {
	start, _ := markdownBlockRange(n)
	if start < 0 {
		return "a " + strings.ToLower(n.Kind().String()) + " block"
	}
	return markdownLineAt(src, start)
}

// markdownLineAt is the whole source line holding offset at.
func markdownLineAt(src []byte, at int) string {
	start := bytesLastLineStart(src, at)
	end := strings.IndexByte(string(src[at:]), '\n')
	if end < 0 {
		return string(src[start:])
	}
	return string(src[start : at+end])
}

func bytesLastLineStart(src []byte, at int) int {
	if at > len(src) {
		at = len(src)
	}
	return strings.LastIndexByte(string(src[:at]), '\n') + 1
}

// markdownIndent is the indentation of line in columns, a tab advancing to
// the next multiple of four, as Markdown counts it.
func markdownIndent(line string) int {
	col := 0
	for _, c := range line {
		switch c {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return col
		}
	}
	return col
}

// acceptedLimitsAndProblemsOf collects the limits the scope's specs declare, with the problems that kept
// limits from being sealed, so the plan says so (review round 1, N1).
func acceptedLimitsAndProblemsOf(readScope reviewScopeReader, scope ScopeRef) ([]ReviewAcceptedLimit, []string) {
	specs, err := readScope(scope)
	if err != nil {
		return nil, nil
	}
	var problems []string
	for _, spec := range specs {
		if _, p := ParseAcceptedLimits(spec.Body); len(p) > 0 {
			problems = append(problems, "accepted limits of spec "+spec.Slug+" are not all sealed: "+strings.Join(p, "; "))
		}
	}
	return acceptedLimitsOfSpecs(specs), problems
}

// acceptedLimitsOfSpecs collects the limits specs declare, qualifying each id
// by its spec when there is more than one spec.
func acceptedLimitsOfSpecs(specs []Spec) []ReviewAcceptedLimit {
	var out []ReviewAcceptedLimit
	for _, spec := range specs {
		limits, _ := ParseAcceptedLimits(spec.Body)
		for _, l := range limits {
			// Ids are spec-local: across specs each is qualified by its spec,
			// so a finding names exactly one sealed limit.
			if len(specs) > 1 {
				l.ID, l.Spec = spec.Slug+"#"+l.ID, spec.Slug
			}
			out = append(out, l)
		}
	}
	return out
}

// sealedAcceptedLimit reports whether the bundle sealed limit id.
func sealedAcceptedLimit(bundle ReviewBundle, id string) bool {
	for _, l := range bundle.Payload.Plan.AcceptedLimits {
		if l.ID == id {
			return true
		}
	}
	return false
}
