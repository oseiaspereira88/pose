---
name: pose-spec-closeout
description: Use to close a completed POSE spec by setting status done, recording completion date, and dispositioning every follow-up so the backlog remains live and deduplicated. Trigger keywords - closeout, close spec, complete spec, mark done, follow-up, triage, spec lifecycle, completed_at.
when_to_use: Feature, bugfix, or refactor implementation has passed deterministic validation and its spec needs formal closure. Use as the final workflow step before claiming delivery.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write
---

# Skill: pose-spec-closeout

Close a spec lifecycle and triage every follow-up without silently losing intent.

## Required reading

1. The spec — `.pose/project/specs/YYYY-MM-DD-<slug>.md` by default, or `YYYY-MM-DD-<slug>/spec.md` and `<slug>/spec.md` in folder layouts.
2. [`.pose/governance/templates/spec.md`](../../../.pose/governance/templates/spec.md).
3. [AGENTS.md](../../../AGENTS.md).

## Lifecycle

The normal path is `draft` to `in-progress` to `done`. Alternative terminal
states are `superseded` and `abandoned`. `blocked` is not terminal: it is an
operational condition the spec can leave, never a delivery outcome, and it is
never closed out. Set `completed_at` only when transitioning to `done`.

## Follow-up dispositions

| Disposition | Use when |
|---|---|
| `[open]` | Relevant live backlog without a dedicated spec |
| `[spawned: <slug>]` | Created or seeded a new spec |
| `[covered: <slug>]` | Already delivered by another existing spec |
| `[duplicate: <slug>]` | Duplicates a follow-up already triaged elsewhere |
| `[done]` | Resolved directly without another spec |
| `[wont-do: <reason>]` | Intentionally declined with rationale |

`[open]` is a deliberate live disposition, not an untriaged item.

A review's non-blocking findings reach this list only after the implementer
has judged them: what blocks is the review's call, under its policy, and a
finding that does not block is not deferred for being low or for citing no
requirement. Fix now each one that is clearly worth it
(correct, small, within the scope) and record as `[open]` only the rest, with
why it waits.

Every follow-up is one bullet in one format — the only one POSE reads:

```markdown
- [open] <what remains and why> (owner:@alias crit:low|medium|high review:YYYY-MM-DD)
```

The ownership group is required on `[open]` items and must be the last thing on
the bullet, in parentheses; the bullet may wrap onto indented lines. Ownership
written any other way — after a dash, mid-sentence, without parentheses — is
ignored: the item reads as unowned, with no criticality or review date, and
never becomes overdue. `pose lint-spec` warns when it sees that.

## Deterministic, semantic, and human triage

1. Run `pose followups --all` to aggregate backlog and lexical near-duplicate candidates.
2. Judge semantic equivalence yourself; lexical candidates are hints, not verdicts.
3. Check existing user authorization and request any missing confirmation before writing `spawned`, `covered`, or `duplicate`. These transitions create work or silently discard an item if wrong. `open`, `done`, and `wont-do` do not require confirmation.
4. Ensure every target slug exists and does not point back to the current spec.

## Recoverable plan (preferred)

For a spec, `pose close spec:<slug> --plan` shows the ordered closeout —
context, evidence, index, seal, mechanical attestation, judgment, verify,
transition — computed from the repository. `pose close spec:<slug> --apply
--reviewer agent:<id>` runs every mechanical step in that order (it regenerates
`results_path` before sealing) and stops with exit 3 when a judgment criterion
needs a reviewer: answer it with `pose review attest`, then
`pose close spec:<slug> --resume --reviewer agent:<id>`. An interrupted run is
resumed the same way; done steps are not repeated. The plan never answers a
judgment, never publishes and never edits policy. Commit the spec, index,
results, bundle and attestation in one closeout commit afterwards. The steps
below are the same flow by hand, for diagnosis.

## Steps

See `operating-practices.json` in the instance rules. Apply `batch-triage` and `batch-order` before closing eligible members. Consult `batch-finish` at integration and `closed-followup` for later work.

Before reviewing or closing a cross-project task, run `pose context --task <xref> --json` and use its current `context_revision`. Resolve redirects to the canonical authority; stop on ambiguity, unsupported metadata, stale binding or `transfer-in-progress`. Cross-project review writes and close require an explicit `POSE_PROJECT_ROOTS` binding plus `--expect-context <context_revision>`.

1. Confirm strict deterministic validation passed for affected modules (`pose validate --strict --module <affected-path>`).
2. Verify that all implementation commits modifying the spec's declared `### Artifacts` carry a `POSE-Spec: <slug>` trailer in their commit message. Commits lacking this trailer cannot be attributed during `pose close` or `pose artifact-check`.
3. Regenerate the evidence the bundle will seal, **before** sealing it, into
   the path `.pose/governance/policy/delivery.json` declares as `results_path`:
   ```bash
   pose validate --tolerant --json-out <results_path>
   pose index
   ```
   The engine reads that **one file** and nothing else under `.pose/delivery/results/`.
   Skipping this does not fail: the bundle silently seals the previous run's
   evidence, and the attestation then cites checks the bundle does not contain.
   In one adopting repository every sealed bundle carried the same two results
   from an unrelated component, whatever the spec covered, because the path
   named a file that nothing regenerated.

   Order matters. Generate, index, seal, attest, and commit **last**: the commit
   that stores a result moves the head and invalidates that result's provenance
   for a scope still open.
4. Run a separate review pass in the canonical project: prepare and seal via `pose review bundle <spec-ref> --seal [--expect-context <digest>]`, prepare the collected half via `pose review auto-attest <bundle-id> --reviewer agent:<id>` (no `--apply`), answer each `review_attestation.pending` criterion with `pose review attest <spec-ref> --reviewer <id> --decision <decision> --evidence <ref> --criterion ID|<outcome>|<evidence>|<conclusion> --apply [--expect-context <digest>]`, and verify with `pose review verify <spec-ref>` (or use `pose review record <spec-ref> ... --apply [--expect-context <digest>]` for legacy policies without review bundles). For cross-project writes, pass the qualified `xref:` as the attest/record scope, the latest context digest and an explicit project binding; a bundle ID alone does not select the authority project.
5. Require `pose review verify <spec-ref>` and `pose review-check <spec-ref>`; remediate, revalidate and supersede stale or rejected attempts.
6. Inspect `pose followups --all` and, if useful, lower `--similarity` to broaden candidates.
7. Propose each consequential disposition and verify applicable authorization before writing it.
8. Apply `pose close <spec-ref> [--expect-context <digest>]`; report legacy manual lifecycle requirements as a limitation and preserve the same gate. For an external authority, pass its qualified `xref:<project>/spec:<slug>` and the latest context digest.
   If it prints `close.next`, follow it: a milestone is closed when it is reached, not at the end of its roadmap. Seal and attest `milestone:<roadmap>/<id>`, then `pose close milestone:<roadmap>/<id>`; the close of the last milestone names `pose close roadmap:<roadmap>`. `pose state --attention` lists what is reached and open as `milestone-reached`.
   That applies to a milestone of several members. A milestone of one member has no review of its own: it stands once that spec is closed and approved, unless a review recorded on the milestone refused it or its edges do not hold, and the review of the spec answers for its exit gate. A roadmap may declare `unreviewed_milestones: <reason>` in its frontmatter for old milestones whose members are all terminal; the review of the roadmap seals and reads the reason.
9. Produce a **changelog fragment** for the delivered spec:
   ```bash
   cp .pose/governance/templates/changelog-fragment.md .pose/project/changelogs/unreleased/<slug>.md
   # fill category/breaking and the user-facing summary (derive from Intent, not implementation)
   ```
   Internal work with no user-facing effect: set `changelog: none` in the spec
   frontmatter instead of creating a fragment. `pose check` warns on done specs
   without a fragment (post-adoption).
10. Run `pose lint-spec <slug> --strict`.
11. Create any confirmed successor spec with `pose new-spec <slug>` (defaults to dated flat `.pose/project/specs/YYYY-MM-DD-<slug>.md`) and revalidate its intent instead of copying follow-up text verbatim.
12. Run `pose assess discover --if-stale --update-state` upon spec closure; unchanged components are reused, changed ones refreshed.
13. Inspect residual live backlog with `pose followups --open --json`.
14. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

## Output requirements

- `status: done` and populated `completed_at`.
- Changelog fragment in `.pose/project/changelogs/unreleased/<slug>.md` (or `changelog: none` in the spec frontmatter).
- Valid disposition on every Final Report follow-up.
- Valid user authorization before `spawned`, `covered`, or `duplicate`.
- Successful strict spec lint.
- Confirmed successor specs with independently validated intent.

## Anti-patterns

- Closing before deterministic validation.
- Editing `status: done` by hand instead of `pose review record`/`pose close`: `pose check --strict` then fails with `review closeout: record or remediate a fresh review`, and the cause is not obvious from the error.
- Reusing follow-ups automatically without confirmation.
- Treating lexical candidates as semantic verdicts.
- Deleting history instead of using `wont-do`.
- Using `open` as a dumping ground when no real intent remains.
- Writing ownership anywhere but the trailing `(owner:… crit:… review:…)` group.

## Choose the next action

Use the existing scope and its adopted gates. For an authorized trivial
change run the applicable local check. Reproduce a regression and add a
focused test. For a contract change record compatibility and affected
callers in the relevant spec. Ask a material question only when authority
is missing. Give options and consequences. A decision alone changes no policy.

Use `pose state --attention --actor <role>` for literal matching or
`pose state --attention --holder <principal>` for configured action roles.
Check coverage, target and phase. Group related requests for reading,
keeping each ID and outcome. On return recheck digest, revision, subject,
actor, effects and current policy. Reuse sufficient authority. Remediate a
decline before proposing any material replacement. Require evidence for
external work. Use `pose action fulfil` only with an eligible independent
run and recorded conclusion. Report missing capability or legacy manual
closeout as a limitation. Never infer approval or bypass a gate.
