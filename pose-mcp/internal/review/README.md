# Closeout decision

Decide accepts a Selection assembled by the POSE adapter from review, lifecycle,
child, federation, action request and receipt observations. It returns a terminal
flag, a next action and a typed step. Its digest identifies the facts used by
this decision only. A caller must still verify bundle inputs, read freshness
and authority. No cached verdict authorizes a write.

Run `go test ./internal/review` from the module root. TestDecisionPrecedence
checks competing actions. TestDecisionBindsEverySelectedField checks the digest.
See pose-review-package-selection-decision-audit.
