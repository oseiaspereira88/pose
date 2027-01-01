---
spec: pose-implementer-self-review
category: added
breaking: false
---

The implementer now reviews its own work before the separate review. The
feature, bugfix and refactor workflows ask it to review, fix and repeat until
a pass over the whole spec finds nothing worth fixing, and again after each
correction a separate review asks for.

`pose review self <spec>` shows what a pass covers: requirements, criteria,
changed files, open findings of the previous round and what a seal would
refuse. It needs no sealed bundle. `pose review self --report` compares the
delegated review rounds of specs with and without a recorded self-review, by
session kind.

The setting `review.self_review` is new and defaults to `until-clean`, so an
updated project's agents get this guidance without configuring anything; `off`
restores the previous flow. No approval, seal or closeout reads the record,
and specs without one stay valid.
