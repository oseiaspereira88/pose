---
name: pose-delegate
description: Delegate a POSE review, adjudication, smoke run or implementation task through the native execution surface; follow its routing, conclusions and next actions.
when_to_use: Handing bounded work to another agent or continuing a recorded delegated execution. Use a review purpose for governance evidence and task for general work.
pose_schema_range: "1-1"
clients: agents-skills, mcp, claude-code
capabilities: read, execute
---

# Skill: pose-delegate

## Required reading

Read [AGENTS.md](../../../AGENTS.md) and the applicable module instructions.
Resolve the task with `pose context --task <ref> --json`; use its canonical
authority. Consult the delegation section of [POSE.md](../../../POSE.md) for
policy, containment and signing configuration.

## Steps

1. Choose `review`, `adjudicate` or `smoke` when the conclusion must satisfy a
   governed scope. Validate and commit the subject, seal its bundle from the
   implementing session, and inspect `pose review brief <bundle-id> --kind
   <purpose>`. Let POSE generate the reviewer's prompt from the sealed subject;
   do not replace it with a prompt written by the implementer. Put additional
   context in a labelled `--note-file`.
2. Choose `task` for implementation, investigation or other general work.
   Supply that task's prompt file, explicit directory and the access it needs.
   A task's success is never a review, attestation or evidence of delivery.
3. Inspect `pose delegate agents --json` and preview the chosen operation with
   `--dry-run --json`. Prefer automatic routing against the implementation
   identity sealed in the bundle. A manually chosen agent does not establish
   independence by its name; use the recorded vendor/model and proof.
   Choose the level: another vendor is preferred, not required. Routing
   starts at `review.independence_default` and descends to the policy's
   floor (`vendor`, `model`, then `session`, the same model in a session
   other than the sealing one); pass `--independence <level>` only to insist
   on a stronger level, and when the preferred reviewer is unavailable follow
   the `handoff` next action to the next level the floor allows instead of
   waiting.
4. Run `pose delegate <purpose> <bundle-id>` for a governed review. Use native
   `ls`, `watch`, `wait`, `resume` and `handoff` to follow its recorded execution.
   Respect recorded limits, resets, budgets and containment failures. Do not
   launch repeated fresh runs to hide a failed or rejecting attempt.
5. Read the run and its conclusion. A completed process alone is no approval.
   With delegated review adopted and its issuer configured, the engine records
   a complete verified conclusion automatically. Otherwise inspect the refusal
   and missing prerequisites. Never write the reviewer's attestation yourself
   or represent a local executor signature as a vendor receipt or a person.
   An approval with follow-ups does not settle them: judge each on its merit
   and fix now those clearly worth it, whatever their severity; the
   conclusion lists them as `follow_ups`.
   Review in-progress specs as a batch with `pose review batch prepare`,
   `run`, `status` and `finish`: it validates and seals once at the batch
   head, reviews one group at a time, records each conclusion and closes each
   approval as soon as its follow-ups are triaged (new evidence supersedes an
   approval that has not been closed), in a worktree whose commits reach the branch unrewritten. The
   rule on what blocks, and from which round a review only confirms, is the
   review policy's `convergence` (`blocks`, `confirmation_after_round`): the
   engine briefs it to the reviewer. Every follow-up takes a decision,
   whatever its severity: `pose review batch triage <slug> <follow-up>
   fix|wait --reason <why>` records it without editing the spec; an approval
   closes once all wait, a follow-up chosen to fix sends its scope back to the
   next round with the requested changes, and `finish` refuses while one has
   no decision. A review group stops at the agent's usage limit; resume the interrupted
   run in its own session before starting a new round, so its work is not
   thrown away: `pose delegate resume <attempt>` now when the agent is
   available again (another account, a renewed limit; the recorded reset was
   the limited account's); `--wait-until-reset` only when the run recorded a
   reset within 24 hours (it refuses a missing or more distant reset; then
   run the same `pose delegate resume <attempt>` once the agent is back).
   A member that continued the session of a scope before it in the group
   cannot be resumed on its own: its session is the group's, and the resume
   refuses it. Its interrupted work is not carried: `pose review batch run`
   seals it again at the batch head and reviews it in a group of its own;
   outside a batch, review that scope again in a session of its own, as the
   refusal names. Running the group again starts new sessions; it does not
   resume the member.
6. Answer a rejection with a change and current validation, then seal a new
   bundle for the next round. Do not seek an approval by rerunning an unchanged
   rejected subject with another reviewer. Keep the rejecting record.
7. Follow structured `next_actions` using the command and preconditions the
   engine returns. Preview actions before applying where supported. A business
   decision, mandatory-human criterion, unresolved disagreement, exhausted
   budget or unavailable independent agent goes to the native action request's
   authorized recipient. Do not answer for a person or weaken the policy.
8. Verify the scope with `pose review verify`, `pose review-check` and
   `pose closeout-check`. Close through the native command only when its gates
   pass. When delegation is explicitly off, preserve the disclosed
   `delegated-review-disabled` limitation; mandatory-human and a stronger
   protected baseline still apply.

## Output requirements

Report the scope/bundle, selected agent, achieved independence, run/attempt id,
verified conclusion and next action. Distinguish execution success, recorded
rejection, refused conclusion and approved review. Include an escalation's
request id when work needs the authorized person.
