# ADR: Accepted limits are read with a CommonMark parser

## Status

Accepted on 2026-11-29 for `pose-residuals-after-2026-11-28` (decision D3).

## Context

A spec's `### Accepted limits` section is sealed into its review bundle: a
limit the reader takes from text Markdown hides is accepted without anyone
having seen it. The section was read by a line-based reader that tracked
comments, fences and code spans by hand. The specs `pose-review-declared-threat-model`,
`pose-review-declared-limits-followups` and `pose-review-declared-limits-residuals`
each closed with reader edges still open, and round 1 of
`pose-residuals-after-2026-11-28` found that the fixes for the last four
opened new ones: a code span carried across a comment block sealed a hidden
section, list tracking read a thematic break as an item and kept a nested
fence open past its item, and a heading rule refused unrelated headings.
This is the situation ADR `2026-11-14-governance-association-links-are-read-with-a-commonmark-parser`
describes for association links: an approximation of a grammar defined by a
specification, where each fix opens the next variant.

## Decision

Read the spec body with the CommonMark parser the engine already uses,
`github.com/yuin/goldmark`, and take the section from its syntax tree: the
heading whose text is `Accepted limits` or `Limites aceitos`, then the blocks
up to the next heading. Comments, code blocks and code spans are what
CommonMark makes them.

Inside the section the reading stays fail-closed, on the tree: only bullet
items whose paragraphs are the limit, with every wrapped line indented past
the marker as written; any other block (prose, a code block, a nested list, a
heading, an ordered item) is reported and the limit it belongs to is not
sealed; only an unindented `#` heading ends the section, so a setext
underline or an empty or indented heading cannot cut a limit silently; any
comment marker or raw HTML in the section refuses the whole section. Raw HTML
passes into the rendered page as written, so the comment state is followed
across raw HTML pieces in document order: a comment raw HTML leaves open hides
the Markdown after it, and a section heading met inside one, or a comment
still open at the end, refuses the spec's limits; a comment block whose text
outside its comments reads as the section's heading is reported, and so is a
section heading nested in another block, rather than read as an empty
section.

## Alternatives rejected

- **Keep fixing the line-based reader.** Four specs of rounds showed the
  variants do not converge.
- **Refuse any limits section near a comment, a fence or a list.** It stops
  the silent seals but refuses ordinary specs and still has to find where a
  fence or a comment ends, which is the parsing problem.

## Consequences

- No new dependency: goldmark v1.8.4 is already the engine's parser for
  association links.
- Every spec of this repository and of Harne8 (1000 spec files, 10 with
  limits) reads the same with both readers.
- Answers change where the line-based reader departed from Markdown: an
  inline comment opener that no closer follows is text, so the section after
  it is read; a fence nested in a list item ends with its item; a closer
  indented four columns does not close a top-level fence. Each is recorded
  in the spec's decisions and tests.
- A change of the parser version is a change of what a spec's limits are, and
  is reviewed as one.
- The spec's own accepted limit L1 (the module metadata read of carry below
  the repository top) is about the index reads of R1, not about this reader:
  this decision accepts nothing of it.
