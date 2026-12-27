# ADR: Default check routing

## Status

Proposed under `pose-checks-route-to-the-runtime-by-default`.

## Context

Operators opt in to a worktree runtime by starting it. Requiring a different
command to reuse its cache makes repeated checks unnecessarily costly.
The terminal belongs to the caller. The runtime usually has no terminal.

## Decision

Route the five checks in the existing hosted allowlist from the outer CLI
invocation only. Use the same worktree, protocol, engine, build and
environment checks as explicit runtime requests. Keep usage accounting at
the caller. Never start a runtime implicitly. Use `--no-runtime` on a check
or `POSE_NO_RUNTIME=1` for standalone execution. Reserve that flag only
outside option values and before an end-of-options marker.

Propagate terminal detection for each stream independently. Validate the
environment inputs to color, locale and width. Explicit envelope output
remains machine-readable. A hosted child dispatches locally.

## Consequences

A missing or incompatible endpoint, or a refusal before execution, runs
the check in the caller. An uncertain outcome after sending the request
must be reported without replay. The existing output size limit and
deadline still apply. Use standalone execution for larger results.
