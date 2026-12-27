# ADR — Release cut, replay and recovery

## Status

Implementation decision for the four release specs. No active project policy changes.

## Decision

Use one read-only cut evaluation in plan, prepare and pose_release_status with
plan enabled. Scope defaults to the pending queue. Explicit selection uses
spec slugs, a roadmap or milestone and criteria on that scope. Resolve
canonical Cut criteria outside code fences. A manual-review path remains
a document reference in legacy diagnostics. For a cut requiring a judgment
require verified approval bound to that path and origin. Refuse unsupported
refs and unavailable current delivery evidence. A deferred target is disclosed
and never counts as delivered. No automatic exception or new waiver.

Preserve v1 manifest input digests for legacy cuts. Bind explicit selection
and its sources in an optional versioned manifest extension. Preview the
mapping without migrating history. Compare ownership by canonical spec slug.
Use project writer coordination, conditional file publication and an
immutable prepare intent per version outside the release tree. Inventory
and observed postimages determine resume. Never delete a divergent file.
Events retain v1 bytes. An explicit predecessor digest starts a replacement
attempt, independent verification must bind the new publication. Verify
history with the tagged contract, current candidates with current inputs.
An imported report is declarative. Do not grant provider identity from URLs.
MCP remains read-only for releases. Surface pending operations and evidence
limits there, with CLI as the sole local writer. Coordination covers cooperating
writers on the same root, not external Git changes or power loss.
