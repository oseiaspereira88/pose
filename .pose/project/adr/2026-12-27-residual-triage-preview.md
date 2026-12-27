# ADR — Read-only residual triage preview

## Status

Accepted for the preview in pose-residual-triage-and-risk-acceptance.

## Context

Snapshot numbers belong to a single inventory. A proposed classification
in an analysis cannot supply the authority required by an action request.
The current writer contract uses conditional publication and coordination
in writer_publication.go. action_preflight.go distinguishes preflight from
an accepted resolution. Neither contract authorizes a write on a read path.

## Decision

Add a versioned projection to the existing followups command and MCP tool.
Read one bounded JSON result inside the selected instance. Record the
declared baseline and digest of the input bytes separately from the current
Git revision, projected inventory digest and source losses. Compare all
recorded spec follow-ups, including historical dispositions. Exclude
synthetic documentation reminders from both inventories.

Resolve an explicit identity only by its current key or a checked direct
alias. Match legacy rows by exact spec and text only as candidates. Reject
ambiguous assignments in either direction. Keep review dates, routing,
scope and authority separate. Preview shows unchanged dispositions and no
applicable decision. It does not consume credentials or issue requests.

## Consequences

Reproducing a historical claim requires a separate read of that revision.
Counts cannot establish productivity. The preview digest is descriptive
and grants no right to write. Any writer must independently validate
authority, evidence and freshness and use the coordinated publisher.
No risk record, receipt format, or additional ledger is introduced here.
