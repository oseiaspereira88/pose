package pose

import (
	"strings"
	"testing"
)

// Spec pose-residuals-after-2026-11-28 R3: the remaining Markdown edges of
// the accepted-limits reader (origin pose-review-declared-limits-residuals,
// review round 3, N12–N15).
func TestAcceptedLimitsMarkdownEdges(t *testing.T) {
	limit := "- L1: An escape is open. Accepted because it is rare.\n"
	refused := func(name, body string) {
		t.Helper()
		if limits, problems := ParseAcceptedLimits(body); len(limits) != 0 || len(problems) == 0 {
			t.Fatalf("%s: read without a problem: %+v %v", name, limits, problems)
		}
	}
	sealed := func(name, body string) {
		t.Helper()
		if limits, problems := ParseAcceptedLimits(body); len(problems) != 0 || len(limits) != 1 {
			t.Fatalf("%s: %+v %v", name, limits, problems)
		}
	}
	// N12: a stray closer in the heading words, or a comment opened there and
	// closed on the next line, refuses the section.
	refused("a stray closer", "### Accepted --> limits\n"+limit)
	refused("a comment closed on the next line", "### Accepted <!-- x\n--> limits\n"+limit)
	// N13: a tab is indentation to the next multiple of four.
	sealed("a tab-indented fence", "Example:\n\n\t```\n\tcode\n\n### Accepted limits\n"+limit)
	sealed("two spaces and a tab", "Example:\n\n  \t```\n  \tcode\n\n### Accepted limits\n"+limit)
	// N14: a fence nested in a list item at four spaces is a fence, so a
	// comment opener shown inside it hides nothing, and its closer at two
	// spaces closes it.
	sealed("a comment opener in a nested fence", "- item\n\n    ```\n    <!-- shown\n    ```\n\n### Accepted limits\n"+limit)
	sealed("a nested fence closed at two spaces", "- item\n\n    ```\n    code\n  ```\n\n### Accepted limits\n"+limit)
	// N15: a fenced block indented under a limit is reported, and the limit
	// is not sealed.
	if limits, problems := ParseAcceptedLimits("### Accepted limits\n" + limit + "\n    ```\n    code\n    ```\n"); len(limits) != 0 || !strings.Contains(strings.Join(problems, ";"), "is a code fence") {
		t.Fatalf("a fence under a limit was flattened into it: %+v %v", limits, problems)
	}
	// N7 of the origin: a code span continued over lines shows a comment
	// opener inside it as text.
	sealed("a code span over two lines", "Text `code\nmore <!-- shown` text.\n\n### Accepted limits\n"+limit+"\n### Next\nAfter --> it.\n")
	// Round 1 of this spec, N1: a line that opens with a comment opener is a
	// comment block, whatever backtick came before; the section it holds is
	// hidden and never sealed, also after a heading or a fence holding a
	// backtick.
	for name, before := range map[string]string{"a stray backtick": "Stray ` backtick.\n", "a heading with a backtick": "### A ` heading\n", "a fence with a backtick": "~~~\n`\n~~~\n"} {
		if limits, _ := ParseAcceptedLimits(before + "<!--\n### Accepted limits\n" + limit + "### Next\n`\n-->\n"); len(limits) != 0 {
			t.Fatalf("%s: a section inside a comment was sealed: %+v", name, limits)
		}
	}
	// N2: a fence nested in a list item ends with the item; a thematic break
	// is no list item.
	sealed("a nested fence ended by its item", "- item\n\n    ```\n    code\n\n### Accepted limits\n"+limit)
	for name, body := range map[string]string{
		"a nested fence holding the section": "- item\n\n    ```\n\n    Outro.\n\n```\n### Accepted limits\n" + limit + "### Next\n```\n",
		"a thematic break before a fence":    "* * *\n\n    ```\n\n```\n### Accepted limits\n" + limit + "### Next\n```\n",
	} {
		if limits, _ := ParseAcceptedLimits(body); len(limits) != 0 {
			t.Fatalf("%s: a section shown only as code was sealed: %+v", name, limits)
		}
	}
	// N3: a heading that opens with the section's first word and holds a
	// closed comment is another heading.
	sealed("another heading with a comment", "### Accepted risks <!-- hint -->\nProse.\n\n### Accepted limits\n"+limit)
	sealed("a pt-BR heading with a comment", "## Limites conhecidos <!-- x -->\nProse.\n\n### Accepted limits\n"+limit)
	// Round 2, N1: a comment raw HTML opens and leaves open hides the Markdown
	// after it, the section too.
	for _, before := range []string{"<!-- a --> <!--\n", "<!--\nnote\n--> <!--\n", "<pre>x</pre> <!--\n", "<div><!--\n\n", "<div>\n<!--\n</div>\n\n"} {
		if limits, problems := ParseAcceptedLimits(before + "### Accepted limits\n" + limit); len(limits) != 0 || len(problems) == 0 {
			t.Fatalf("%q: a section after an open comment: %+v %v", before, limits, problems)
		}
	}
	if limits, problems := ParseAcceptedLimits("<!-- a --> <!--\n### Accepted limits\n" + limit + "### Next\n<!-- b -->\n"); len(limits) != 0 || !strings.Contains(strings.Join(problems, ";"), "inside an HTML comment") {
		t.Fatalf("a section inside a comment closed later: %+v %v", limits, problems)
	}
	// An inline comment closes one a raw HTML block left open, as the page
	// does: the section after it is shown.
	sealed("an inline closer", "<div><!--\n\nText <!-- y --> after.\n\n### Accepted limits\n"+limit)
	// Round 2, N2: a setext underline or an empty indented heading inside the
	// section does not end it silently.
	refused("a setext heading", "### Accepted limits\n"+limit+"\nexcept on Windows where it is common\n---\n")
	refused("an empty indented heading", "### Accepted limits\n"+limit+" ###\n- L2: Another. Accepted because it is rarer.\n")
	// Round 2, N4, N5, N6: raw HTML in a limit refuses the section; a <pre>
	// example holding the heading line refuses nothing; a heading nested in
	// a list item is reported.
	refused("raw HTML in a limit", "### Accepted limits\n- L1: A <span hidden>x y</span> gap. Accepted because it is rare.\n")
	sealed("a pre example", "<pre>\n### Accepted limits\n</pre>\n\n### Accepted limits\n"+limit)
	refused("a nested heading", "- item\n\n  ### Accepted limits\n\n  "+limit)
	// Round 3, N1: a setext heading whose first line starts with '#' but is
	// no ATX heading does not end the section.
	refused("a '#1' setext heading", "### Accepted limits\n"+limit+"\n#1 exception: this is common on Windows\n---\n")
	refused("a seven-'#' setext heading", "### Accepted limits\n"+limit+"\n####### except on Windows\n===\n")
	refused("a '#word' setext heading", "### Accepted limits\n"+limit+"\n#windows is excluded\n---\n- L2: Another. Accepted because it is rarer.\n")
	// Round 3, N2: raw HTML in alt text closes nothing on the page.
	for _, alt := range []string{"![a <!-- y --> b](x)", "![<a title=\"-->\">](x)"} {
		if limits, _ := ParseAcceptedLimits("<div><!--\n\n" + alt + "\n\n### Accepted limits\n" + limit); len(limits) != 0 {
			t.Fatalf("%s closed a comment: %+v", alt, limits)
		}
	}
	// Round 3, N3: a raw HTML tag on the section heading refuses it.
	refused("a tag after the heading", "### Accepted limits <br>\n"+limit)
	refused("a heading in a span", "### <span>Accepted limits</span>\n"+limit)
	// Round 3, N4: an empty item is named by its kind.
	if _, problems := ParseAcceptedLimits("### Accepted limits\n" + limit + "-\n"); !strings.Contains(strings.Join(problems, ";"), "listitem block") {
		t.Fatalf("an empty item: %v", problems)
	}
	// N4: a closer indented four columns does not close a top-level fence.
	if limits, _ := ParseAcceptedLimits("```\n    ```\n### Accepted limits\n" + limit + "### Next\n```\n"); len(limits) != 0 {
		t.Fatalf("an indented closer closed a fence: %+v", limits)
	}
}
