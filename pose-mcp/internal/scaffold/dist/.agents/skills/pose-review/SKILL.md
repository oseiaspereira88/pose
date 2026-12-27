---
name: pose-review
description: Use for POSE pull-request or code review to verify controlled scope, preserved contracts, security and observability impact, risk-proportional validation, and escalation where applicable. Trigger keywords - review, code review, PR review, review opinion, ultrareview.
when_to_use: Evaluating your own or another author's diff or PR under POSE. Use before commenting or approving to select rules, inspect validation evidence and prior decisions, and issue an actionable decision.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read
---

# Skill: pose-review

## Required reading

1. [AGENTS.md](../../../AGENTS.md).
2. [`.pose/governance/workflows/review.md`](../../../.pose/governance/workflows/review.md).
3. Applicable domain rules; security takes precedence in conflicts.

Resolve the selected task with `pose context --task <typed-or-qualified-artifact-ref> --json` before reviewing. Follow its canonical authority and stop on ambiguity, stale binding, unsupported metadata or `transfer-in-progress`. Use the qualified `xref:` scope for cross-project review; every cross-project write requires an explicit `POSE_PROJECT_ROOTS` binding and the current `context_revision` as `--expect-context`. Keep review evidence and its `POSE-Spec:` trailer in the authority repository.

## Steps

See `operating-practices.json` in the instance rules. Consult `first-inventory` before the first round and `batch-triage` when classifying findings. Check `batch-order` before editing and `batch-finish` when leaving a batch.

1. Classify the change as feature, bugfix, refactor, documentation, or mixed.
2. Run `pose assess tech-debt` during code review to ensure markers (`TODO`, `FIXME`, `stub`, `panic`) are covered by follow-ups or specs. Run `pose assess integrate` when touching inter-module contracts (Protobuf, Kafka, REST, MCP).
3. Resolve `pose review bundle <scope> --explain` to inspect effective criteria, components and tool requirements.
4. Run active required tools first, record why each recommended tool was used or skipped, and keep completion tools deferred until attestation.
5. Select rules with `pose suggest review --path <affected-dir>` for every mapped component.
6. Search `.pose/knowledge/` for prior module decisions, accepted risks, and pending follow-ups.
7. Require deterministic `pose validate --strict` evidence matching delivery targets.
8. Evaluate every required plan criterion, including cross-component boundaries. When the change adds or alters a governance gate, also answer: what is the cheapest way to satisfy this gate in form without producing its value, and what stops that? Point to the adversarial corpus case that proves it (`pose-mcp/internal/cli/testdata/adversarial/README.md`), or record the gap.
9. Classify findings as critical, high, medium, or low with evidence and expected action. Whether one blocks follows the review policy's convergence rule when the project declares it (`convergence.blocks`; with it declared, by default only a high finding, or a medium one that breaks a stated requirement or a public contract with a concrete scenario, blocks); every other finding is a follow-up, judged on its merit as step 13 of the review workflow says: a non-blocking finding is not deferred for being low or for citing no requirement.
10. Run `pose recurrence-check --tolerant --window-days 14`; use recurrence escalation for a matching systemic signal.
11. Create a handoff with `pose new-knowledge handoff <slug>` for accepted residual risk, monitoring, or deferred action.
12. Seal the review subject with `pose review bundle <scope> --seal`.
13. Prepare the mechanical half with `pose review auto-attest <bundle-id> --reviewer agent:<id>` — without `--apply` — and read `review_attestation.pending`: those are the criteria no registered check answers, and they are yours to answer. Then record the attestation with `pose review attest`, giving every judgment criterion a conclusion. `--apply` on auto-attest records only when nothing is pending; it refuses otherwise, and never answers a judgment criterion for you. An explicit attestation records `--criterion ID|passed|evidence` (or `not-applicable` with a rationale, or `finding` naming a recorded finding) and `--finding ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]`; every finding needs a severity and an action, and an `accepted-risk` or `wont-fix` finding also needs an owner, a rationale and a review date. A `passed` criterion may cite only evidence the sealed bundle contains, of a class the criterion accepts. For a cross-project attestation, use the qualified `xref:` as the target argument to `pose review attest`, include `--expect-context <digest>` with `--apply`, and keep the explicit project binding; a bundle ID alone does not select an authority project.
14. Run `pose review verify <scope>` and `pose review-check <scope>`; close only when both confirm a valid, approved attestation.
15. Decide: approved, approved with reservations, changes requested, or rejected.
16. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

## Output requirements

- Completed Rules applied during review section.
- Bundle/plan digests and dispositions for required, recommended and deferred completion tools.
- Severity-classified findings with expected actions.
- Clear and actionable final decision.
- Handoff when residual risk is accepted.

For `within-limit`, give the rationale and the ID of the accepted limit sealed in the bundle.
