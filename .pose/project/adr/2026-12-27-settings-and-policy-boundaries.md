# ADR: Settings and policy boundaries

## Status

Proposed under `pose-settings-inventory-separates-settings-from-policy`.

## Context

Operators choose how to schedule reviews, use workers and observe CI. Some
choices used to live only in session instructions. A project also defines
which review is independent enough to authorize delivery. Both kinds of
choice can appear under the policy directory.

## Decision

Hold the subject, evidence and gate fixed. Change only the proposed value.

- Classify it as **policy** if it changes a gate verdict, the evidence
  accepted by the gate or who may authorize the action.
- Classify it as a **setting** if operators can choose a persistent default
  while those answers stay the same. Scheduling can change when a gate
  runs. Every required gate still applies to the resulting delivery.
- Keep a one-run selection, a computed observation or a safety invariant
  outside the settings registry. Use a flag, a report or an invariant test
  respectively.

Policy takes precedence. For example, `review.independence_default` sets
the preferred starting level. The strongest applicable reviewer floor from
`review.json` bounds the preference. With a model floor, vendor is allowed
and session is too weak. A manually edited preference cannot lower the
effective floor of a plan.

## Consequences

Use `pose-mcp/internal/pose/settings.go` for defaults and
`pose-mcp/internal/cli/settings_cmd.go` for the inspection command. Keep
the reviewer floor calculation in `reviewer_levels.go`. Expose an unreadable
floor as unknown. A preference alone supplies no verification evidence.

A registry of every flag would persist transient targets across commands.
Treating every preference as policy would make a change in worker count
a change to acceptance. Inferring policy from a file's path would conflate
the two because both live under the same directory.
