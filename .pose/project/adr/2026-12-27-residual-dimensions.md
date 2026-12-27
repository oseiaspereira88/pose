# ADR — Residual work dimensions

## Status

Accepted for local implementation of `pose-residual-nature-commitment-and-effect`.

## Context

The 2026-10-04 obligation decision keeps effects and satisfaction with the
authoritative producer. The residual identity decision separates occurrences
from tracked intent. A label cannot establish what blocks a release.

## Decision

Expose a versioned, optional dimensions object on existing projections.
Keep v1 observation extensible and existing effect, status and identity
fields unchanged. Do not introduce another store or rewrite older records.

Use explicit top-level Markdown fences named `pose-residual` in the owning
spec. One field per line, separated from its value by the first equals sign,
keeps evidence beside the source without changing the ownership grammar.
Bind declarations to a local tracked key, its verified former key or an
exact occurrence covered by the declaring spec. Conflicts fail closed.
Expose the declared evidence and its origin, never an inferred verdict.

A requirement reference identifies a portion of a named requirement.
Only an unambiguous current requirement in an in-progress spec can support
a current link. A link records scope and evidence, never authorization.
Only existing obligation effects can restrict a phase. Release and consumer
are a paired relationship. An advisory, routing outcome, expired triage
date or classification cannot resolve work or authorize a release.

## Consequences

Sources without declarations remain unknown. Human review of factual
adequacy is still necessary. Counts separate occurrences, tracked intentions,
routing candidates and phase restrictions. No migration runs on read.
