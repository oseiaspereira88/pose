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
	sealed("a code span over two lines", "Text `code\n<!-- shown` text.\n\n### Accepted limits\n"+limit+"\n### Next\nAfter --> it.\n")
}
