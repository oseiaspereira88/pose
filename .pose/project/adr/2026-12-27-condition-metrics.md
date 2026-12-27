# ADR — Condition metrics v2

## Context

Answering a question and satisfying its condition are distinct events.
The existing wait distribution ends at first response or retirement.

## Decision

Preserve that v1 distribution and attribution under their existing names.
Add per-request elapsed age at observation, first response and known
pending intervals in UTC seconds. Missing endpoints give bounds only.
Count unions independently by project, phase and qualified scope. The
whole-spec execution total sums only comparable spec unions. It describes
declared restrictions, never inactivity. Only verified journal views
supply events. Attention uses its projection clock and those same views.
The current work inventory has separate denominators and coverage.
Neither interface writes dispositions or infers adoption or effectiveness.
