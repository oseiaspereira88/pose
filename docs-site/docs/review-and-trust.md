# Review, judgment and trust

**Doc type:** How-to & explanation · **Applies to:** POSE development · [compare with v7.4.1](command-compatibility.md)

A sealed bundle fixes the subject and the contracts that judge it. An
append-only attestation records the reviewer's conclusions. The review plan
says which evidence, judgments and reviewer separation are owed. Signing
proves a binding to a trusted key; the reviewer still answers for the conclusion.

## Delivery modes

**Development branch · reviewed 2026-12-17.** On [v7.4.1](command-compatibility.md),
follow the [individual closeout lab](quickstart.md). For an existing development
instance, start with a read-only inspection.

```bash
pose version
pose settings
pose state --attention
pose specs --status in-progress
```

`gates.mode` determines **when** to review. `review.deferred_mode` determines
**which revision** to review when work has accumulated. A maintainer can
preview `pose settings set gates.mode deferred`, check the affected file,
then repeat with `--apply` and commit the change. Use the same sequence for
`review.deferred_mode`. These settings are shared project policy.

| Project setting | When the implementation is ready | When the reviewer returns |
|---|---|---|
| `full` (default) | Validate, inspect `pose close spec:<slug> --plan` and start the individual closeout. | Check the verdict and resume a stopped plan after the required records are committed. |
| `deferred` with `per-spec` | Keep the commit and trace on the open spec. At review time, validate and seal each scope separately. | Review at each scope's sealed commit and close it individually. |
| `deferred` with `batch` | Collect changes on one branch. Validate the combined revision and seal each eligible scope in a batch worktree. | Inspect the result for each member, triage follow-ups and integrate the batch. |
| `deferred` with `auto` (default while deferred) | Read `pose settings`. Confirm the proposal before dispatch. One waiting spec suggests `per-spec`, two or more suggest `batch`. | Follow the confirmed procedure and check the individual outcomes. |

For example, take an export and a download that depends on it. With `full`,
close the export, then start the download. With `deferred`, you can start the
download while the export awaits review. Once both are implemented, `per-spec`
gives each a separate review at its own sealed commit. A batch checks the
two changes together and still records a verdict for each. Under `auto`,
confirm the proposed approach **before** running either procedure.

**What counts as waiting?** Every `in-progress` spec counts, including work
still being implemented. Check the execution logs and requirement traces
before preparing a batch. Above `gates.batch_ceiling` (default 5), `pose check`
warns that closeout is due. You can review earlier. There is no automatic
dispatch when the count changes.

**What can start?** In `full`, finish prerequisite specs first. In `deferred`,
`pose start` may proceed when only `in-progress` spec dependencies are outstanding.
Other readiness checks and blocking action requests still apply. An approved
spec in either mode can close ahead of a prerequisite. `pose check` tracks it
with a warning until it is done and reports an error if it ends abandoned or
superseded. Check the recorded dependencies before declaring a larger delivery
complete.

### Individual closeout

1. Validate the current scope. Resolve the blockers reported by
   `pose close spec:<slug> --plan`. If changed index inputs prevent a current
   read, [refresh the index](troubleshooting.md#stale-index-before-closeout)
   and inspect the plan again. Run `pose close spec:<slug> --apply --reviewer <id>`.
   Follow the returned next action. If the plan already sealed a bundle, use
   its ID for review. [Prepare a subject manually](#prepare-the-subject) only
   when you need to seal outside the plan.
2. At a judgment pause, let an eligible person inspect and attest the evidence
   or [delegate](#delegate-a-review) the current bundle. Check
   `pose review verify spec:<slug>`. A rejection requires a correction and
   renewed review of the changed subject.
3. Record the approved review in Git before completing the transition. For a
   paused plan with uncommitted review records, one option is
   `pose close spec:<slug> --resume --commit-records <review-slug>`. Use a
   separate open scope authorized for the review. Reusing the implementation
   trailer would extend the change set being judged. With records already
   committed, follow the plan's resume command.
4. Check `closeout_plan.result` and the spec status. Commit any outstanding
   closeout files as directed. In `per-spec`, repeat for the next scope.

### Batch closeout

Before dispatch, [configure delegation](#adopt-delegated-review) and inspect
reviewer independence. Commit the work and traces on the branch that will
receive the batch. Keep another open scope for the batch commits.

| Step | Command | Inspect before continuing |
|---|---|---|
| Prepare | `pose review batch prepare --trailer <batch-slug> --lead <vendor/model>` | Identify the implementer with `--lead`. The trailer scope is skipped. Check sealed, skipped and failed members. |
| Review | `pose review batch run` | Resume interrupted work first. Read each verdict, including requests for changes. |
| Recover | `pose review batch status` | Follow `review_batch.next_action`. If it says to wait, respect the reset or live run. Resume with `run` when eligible. |
| Triage | `pose review batch triage <slug> <follow-up> fix --reason "<why>"` | Use `fix` for a correction or substitute `wait` with a concrete reason specific to that item. Decide every follow-up, including those on rejected changes. |
| Integrate | `pose review batch finish` | Use a clean origin checkout when status permits. Inspect remaining open specs after the merge. |

An approval with no outstanding follow-ups or only justified waits can close
during the batch. A `fix` keeps the spec open for a correction under its own
trailer and a new review. A missing requirement trace can fail sealing for one
member. Commit its trace and include it in the next batch. Finishing merges
the batch records and removes its worktree. Check each outcome separately.

[Grouping and dispatch](review-reference.md#delegated-review) describe the
lower-level commands. `pose review groups` previews affinities. The managed
`prepare` step groups the members it actually seals, even when
`review.batch_grouping` changes the proposal in `pose settings`. See
[settings](settings.md) for group sizes and worker limits.

## Review your own work first

By default the implementer reviews its own change before anyone else does.
Commit it, run `pose index`, then ask for the guide:

```bash
pose review self spec:customer-export
```

Answer each requirement, criterion, open finding and sweep with a file and
line, a test or a command. Fix what is worth fixing, validate and repeat until
a pass over the whole spec finds nothing. Do it again after each correction a
separate review asks for. If a finding returns after its fix, or two passes
in a row leave as many open, stop and ask a person.

Add the record line to the spec's Execution log. `pose review self --report`
then compares the delegated review rounds of specs reviewed in the implementing
session, in a new session and without a record. The groups are not equivalent,
so read a difference as an indication.

A self-review approves nothing. The separate review below is still
required. Turn the step off with
`pose settings set review.self_review off --apply`.

## Prepare the subject

```bash
pose review-plan spec:customer-export --json --explain
pose validate --strict
pose review bundle spec:customer-export --seal
pose review auto-attest spec:customer-export --reviewer agent:reviewer-a
```

Use the returned bundle id for subsequent operations. `auto-attest` prepares
mechanical answers from sealed evidence and reports pending judgments. It
cannot turn a successful test into an engineering conclusion. Evidence must
have an accepted class and belong to the component the plan names.

The opt-in engineering-judgment, high-criticality and structural-materiality
profiles add obligations according to scope. Observed material structural facts
can require mappings to requirements, assumptions or decisions (R/A/D), or an
explicit disposition with rationale. Invalidated assumptions and withdrawn
decisions cannot serve as active causal bases under adopted causal closeout.
The engine checks the relation; the reviewer judges whether it is convincing.

A policy change cannot authorize its own weakened review. The protected
baseline restores stronger obligations from the resolved base where supported;
an unresolved base is disclosed as unprotected. Read the plan's reasons and
coverage before recording a conclusion.

## Adopt delegated review

Run `pose init` in a new project for an interactive delegation offer (default
yes). Acceptance detects Codex and Claude CLIs on PATH without starting them,
creates read-only agent profiles, and provisions a project-specific native
executor issuer outside the repository. Its pin grants attestation signing,
never human authority. With no supported CLI, a refusal or a non-interactive
init, delegation is explicitly off and no agent policy or key is created.
An existing instance is preserved; `pose update` only suggests adoption.

For an existing project, configure `.pose/governance/policy/delegation.json`, including
review-capable agents with explicit executor principals, executor-attested
provenance and `conclusions.issuer`. Pin that exact local issuer for
attestations; bind the authority project to `.pose/project.json` and configure
its audience. Preview and apply:

```bash
pose adopt delegated-review
pose adopt delegated-review --apply
pose delegate agents --json
```

The B17 signed-run-proof barrier remains live: an old prefix-only approval
can stop satisfying current verification after adoption; its record is preserved.

With delegation on, a new plan requires the reviewer level its floor names
(see [Reviewer independence levels](#reviewer-independence-levels)): another
vendor at the vendor floor; another vendor or another model of the same vendor
at the model floor; any of those or a session other than the sealing one at
the session floor, which a legacy `same-actor-separate-execution` declares. Automatic routing that finds no agent
reaching the floor opens a maintainer action request; mandatory-human review
also escalates. Disable explicitly with
`pose adopt delegated-review --off --apply` to allow new different-actor
plans to use same-actor-separate-execution, disclosed as
`delegated-review-disabled` in the plan, attestation, verification and closeout.
Mandatory-human and a stronger protected baseline remain stronger. Absence of
the policy key retains legacy behavior; decline/defer record configuration
decisions without changing that policy. Disabling preserves pins and history.

For an agent review of the change that disables an adopted baseline, the
sealed plan retains `delegated_run_proof_required`. Independent routing and
automatic verified conclusion remain available for that protected review only;
unrelated off-capability work stays off. A reviewer prefix alone cannot approve
the disabling change.

If init saves the policy or key but cannot activate, retain those artifacts,
inspect the publication state, finish pinning the issuer and retry adoption.
Inspect a durability-unconfirmed publication before retrying.

## Delegate a review

```bash
pose review brief <bundle-id> --kind review
pose delegate review <bundle-id> --dry-run
# After configuring and inspecting the agent:
pose delegate review <bundle-id> --label <name>
pose delegate ls <name>
```

The brief is generated from the bundle. Implementer notes are labelled
separately. Dispatch runs a configured command in a disposable worktree at the
sealed commit and retains its outcome under `.pose/evidence/review-runs/`. File changes,
timeouts, budget overruns and execution failures are failed runs. A completed
run alone does not approve the spec. With delegation adopted and its issuer
configured, the engine signs and records the completed run's verified typed
conclusion automatically. An incomplete or invalid conclusion is refused with
its reasons; a rejecting conclusion is recorded and blocks approval until the
subject changes. The agent is a local command, not a host security sandbox.

The bundle records who implemented it when it is sealed: the vendor detected
from the sealing agent's session, or declared with `--seal --lead
<vendor>[/<model>]`, and labelled as detected or declared. Seal from the
implementing session; resealing the same content later, from a reviewer's
session, keeps the identity the bundle already recorded. Routing then prefers
an agent of another vendor, and every run records the independence it
achieved — another vendor, another model, or the same model, which never
satisfies a review that requires a different actor. A model nobody declared is
unknown and never counts as a difference.

## Reviewer independence levels

| Level | What differs | How it is proved | When to use it |
| --- | --- | --- | --- |
| vendor | Another vendor reviews. | The vendors the bundle sealed and the run recorded differ. | The default: whenever an agent of another vendor is available. |
| model | Another model of the same vendor reviews. | The models differ; a model nobody declared never counts. | When no other vendor is available or configured, at a floor of `model` or `session`. |
| session | The same model reviews in another session. | The run's session digest differs from the session that sealed the bundle; without either, it is not proved. | With one model only, at a floor of `session`; pair review across sessions is allowed. |

Another vendor is preferred, not required. `reviewer_floor` in
`.pose/governance/policy/review.json` sets the weakest level that approves per scope
kind; `review.independence_default` in `pose settings` is the level routing
tries first, descending one level at a time to the floor; `--independence`
raises it for one dispatch. `pose delegate agents --json --lead
<vendor>/<model>` shows them, and the review assurance states the level a run
reached.

Read the returned work and the engine's conclusion. Follow its `next_actions`;
answer a rejection with a change, current evidence and a new sealed bundle.
Preserve the rejection rather than rerunning the unchanged subject for a more
favorable verdict. Finish with `pose review verify`, `pose review-check` and
`pose closeout-check` for the scope. Use `pose delegate task <prompt-file>` for
general work; a task never supplies a review or delivery evidence. See the
[CLI reference](cli.md#component-aware-and-convergent-review) for explicit
attestations when automatic conclusions do not apply.

## Request a delegated review any runner can fulfil

A project can ask for a delegated review, adjudication or smoke run as an
action request, and let whichever runner it uses — a developer's machine, a
CI job or Harne8's Conductor — fulfil it through the same contract:

```bash
pose review request spec:<slug> --kind delegated-review [--purpose review|adjudicate|smoke] [--agents <name,...>] --apply
# Locally: run the request's brief with an accepted agent; with
# delegated_review and conclusions.issuer set, the engine concludes the run
# and the request is fulfilled.
pose delegate review spec:<slug> --request <act-id>
# From any runner: submit the completed, concluded run.
pose action fulfil <act-id> --run <run-id> --runner agent:<runner> --idempotency-key <key> --expected-revision <n> --channel ci --apply
```

The request binds the project, the worktree it was asked from, the scope,
the sealed bundle, the brief, the notes, the policies, the agents it accepts
and the destination of the conclusion — an attestation for a review, an
adjudication record of the spec for an adjudication, smoke evidence for a
smoke run. No actor answers it. A run fulfils it only when the engine reads,
of that run: the request's brief and bundle, an accepted agent, a completed
run whose containment completed, a signed proof that verifies, an intact
attempt ledger, and the conclusion the engine recorded at the request's
destination. A rejecting run fulfils the request — the review was performed —
and nothing is approved: approval stays the attestation's. A superseded
bundle or a policy change invalidates the request, even once fulfilled; it is
asked again with `pose review request ... --supersedes <act-id>`, which retires it.

The proof of a run verifies in any checkout of the project: the worktree it
ran in is recorded, not required of the reader — the project must be
declared in `.pose/project.json`, so every checkout is the same project.

### External runner boundary

1. In a trusted control job, validate a typed request, pinned project ID,
   immutable revision, bundle digest and allowlisted agent against policy.
   Reject stale inputs. Pass data as separate arguments, never interpolate
   workflow expressions into a shell script.
2. Run the reviewer on an isolated checkout with read-only access, no persisted
   Git credentials and no signing or publication secrets. Treat repository
   scripts and agent output as untrusted. Record the conclusion and evidence.
3. A separate trusted verifier checks containment, witness, attempt ledger,
   identity, independence and freshness against the sealed subject before
   authorizing a signature. Keep the issuer key outside the reviewer environment.
4. Inspect the exact journal and evidence diff. Publish only authorized records
   through a protected process. Reject changed roots, unexpected paths or
   stale revisions. Re-read the request **and** the review verdict before closeout.
   If the agent is ineligible, choose another eligible reviewer and preserve
   the first attempt. A changed subject needs a new bundle.

A runner that concludes a run itself — `pose review conclude <run> --issuer
<name> --apply` — submits it with `pose action fulfil`, from a file:

```json
{"request_id": "act-…", "request_digest": "sha256:…", "expected_revision": 1,
 "idempotency_key": "conductor-…", "run_id": "rrn-…", "runner": "agent:conductor", "channel": "conductor"}
```

`pose action fulfil --envelope <file> --apply` reads it, and the MCP tool
`pose_action_fulfil` takes the same object as `envelope` (or the fields
`id`, `run`, `runner`, `request_digest`, `expected_revision`,
`idempotency_key`, recorded on the `mcp` channel). The runner is an `agent:`
principal — a fulfilment records no person — and chooses neither the
authority nor the destination; a retry with the same key and run is a
no-op.

A person is asked only by exception, each time as a decision request to the
maintainer role with the question, its options and their consequences: a
scope whose plan reserves its review for a person, an attempt budget spent
without the review, delegated reviewers that disagree on one bundle, and a
business decision a reviewer raised in its draft (`business_decision`).

## Sign reviews without a hosted service

A native Ed25519 issuer stores its private key outside the repository. Inspect
the issuer and pin only the authority it should exercise:

```bash
pose issuer init local-review
pose issuer pin local-review --attestations --apply
pose issuer list
```

A key usable by agents on the account should not be granted human authority.
When verified human authority is required, configure a separately protected
issuer and an explicit authority grant. Native and external issuers coexist;
pinning or rotating one does not remove the others.

`pose review attest … --sign <issuer>` signs the attestation. `--authority`
adds the claim used by verified identity. The claim binds the project and the
verifier audience separately, the bundle digest, reviewer and required
executions. Review independence, identity assurance and attribution are
separate disclosures:

| Question | What the record establishes |
|---|---|
| Who prepared, concluded, confirmed or applied? | Explicit attribution, with confirmation bound to the exact conclusions. Authorizing an operation differs from adopting its conclusions. |
| Was another actor or execution required? | The review plan's independence floor. |
| Is identity declared or verified? | A declared label, or an authenticated claim under configured trust. |
| Is cognitive independence proven? | It remains not observable. |

The MCP `pose_review_attest` writer accepts a trusted signed envelope; it does
not provide an unsigned shortcut. See [MCP](mcp.md) for preview and apply.

## Adopt signing with existing history

Preview `pose adopt signed-attestations` before applying it. From v7.3.0,
adoption can seal existing unsigned attestations into a signed legacy ledger
under `.pose/evidence/review-ledgers/`. Their bytes remain unchanged. New or altered
attestations must satisfy signing requirements. Use `--issuer <name>` when
more than one local issuer is eligible. The ledger preserves attributable
history; it does not retrospectively establish verified human authorship.

## Development-only hardening

Pending changes strengthen shared approval preflight, proof disclosure,
historical trust, source reuse and incomplete-source handling. Additional
Git/dispatch snapshot work is still `in-progress` at this review. These are
separate from the behavior shipped in v7.4.1; see [development status](evolution.md#on-the-development-branch-not-in-v741)
before depending on their flags, schemas or refusal codes.
