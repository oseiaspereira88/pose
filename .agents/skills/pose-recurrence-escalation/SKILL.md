---
name: pose-recurrence-escalation
description: Use when recurrence-check flags a recurring task above threshold to investigate systemic cause, propose a rule or workflow change, document the decision, and close the loop. Trigger keywords - recurrence, recurring pattern, recurrence-escalation, escalation, systemic debt.
when_to_use: Manual or CI recurrence-check flags at least one key above threshold. Use before labeling the problem intermittent or suppressing the signal.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, workflow-write, rule-write
---

# Skill: pose-recurrence-escalation

## Required reading

1. [`.pose/governance/workflows/recurrence-escalation.md`](../../../.pose/governance/workflows/recurrence-escalation.md).
2. [`.pose/governance/rules/_base-recurrence.md`](../../../.pose/governance/rules/_base-recurrence.md).
3. Matching JSONL history under `.pose/knowledge/reports/history/`.

## Steps

See `operating-practices.json` in the instance rules. Start a recurring practice as `documented`. Promote to `diagnosed` only after testing an engine warning (see `spec-need`), and to `enforced` only after proving automatic behavior and its limits. Keep the ID and cite the engine function and test.

1. Confirm the signal with `pose recurrence-check --tolerant --window-days 30 --threshold 3`.
2. Aggregate workflow and task outcomes with `pose stats workflows --since-days 30` and `pose stats tasks --since-days 30 --json`.
3. Investigate common modules, root causes, repeatedly violated rules, and missing workflow prevention.
4. Add or adjust the cheapest effective rule or workflow; promote an optional check only with at least 95 percent success over four weeks.
5. Record the decision with `pose new-knowledge decision-log escalation-<task-slug> --owner @<owner> --ttl-days 90`.
6. Update the related spec and link the decision log.
7. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type bug --title "<summary>"`. Show the draft and require separate authorization to submit.

## Output requirements

- Decision log linked to historical outcomes.
- Rule, workflow, or matrix change that addresses the systemic cause.
- `pose recurrence-check --strict` expected to pass after the next cycle (the remediation worked).
- Updated escalation workflow when the escalation pattern is new.
