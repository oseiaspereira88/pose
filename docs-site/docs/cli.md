# CLI reference

**Doc type:** Reference &nbsp;·&nbsp; **Applies to:** POSE development branch · [compare with v7.4.1](command-compatibility.md)

Use `pose help` and the [compatibility matrix](command-compatibility.md) first.
The binary runs locally. Updates, providers and submissions can use the network.
Checks can launch project programs. Review their commands and prerequisites.

| I want to… | Read |
|---|---|
| Start or resume | [Daily operations](operate.md) · [new artifacts](#scaffold) |
| Decide whether work can ship | [Gates](#deterministic-gates) · [review commands](review-reference.md) |
| Install or migrate | [Upgrade](upgrade.md) · [maintenance](maintenance.md) |
| Automate | [Output and exits](#output-two-channels-one-contract) · [CI](ci.md) |

## Alphabetical index

These selected **syntax forms** come from the [manual](https://github.com/oseiaspereira88/pose/blob/main/POSE.md).
Replace placeholders, select one alternative and check the effect before running.

<!-- generated:commands -->

### A

- `pose action <open|list|show|statement|resolve|cancel|waive|invalidate|fulfil> ...`
- `pose activity ls [--spec <slug>] [--since <instant>] [--json]`
- `pose activity flush`
- `pose activity status [--json]`
- `pose adopt --list | <capability> [--off|--decline|--defer --reason <text>] [--date YYYY-MM-DD] [--apply] | --request <act-id> [--apply]`
- `pose adoption-metrics [--json]`
- `pose amend <slug> [...]`
- `pose artifact-backfill --from-git [--apply --confirm-spec-edits]`
- `pose artifact-check --spec <slug> [--from <rev> --to <rev>] [--strict|--tolerant] [--json]`
- `pose assess <discover|integrate|tech-debt|stale|request|snapshot> [--json] [--update-state]`

### C

- `pose changelog-fill [--apply]`
- `pose check [--strict|--tolerant]`
- `pose cleanup [--json] [--apply]`
- `pose close <scope|xref> [--expect-context <digest>]`
- `pose closeout-check <scope|xref> [--json]`
- `pose commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>...`
- `pose context [--project-id <id>] [--task <artifact-ref>] [--json]`
- `pose continuous-closeout <start <scope> [--apply]|status [--json]|complete --apply>`
- `pose contribute <enable|disable|status|stage|list|submit|mark-submitted|dismiss> [--target <dir>] [--json]`

### D

- `pose delegate review|adjudicate|smoke <scope|bundle-id> [--agent auto|<name>] [--independence vendor|model|session] [--label <name>] [--lead <vendor>] [--reason <text>] [--note-file <path>] [--dry-run] [--json]`
- `pose delegate review --group <name> [--batch-head] <scope>... [--agent auto|<name>] [--reason <text>] [--json]`
- `pose delegate task <prompt-file|-> --agent <name> [--cd <dir>] [--access read|sandboxed|write|full] [--effort <level>] [--detach] [--dry-run] [--json]`
- `pose delegate ls [<run>|<bundle-id>] [--active] [--json]`
- `pose delegate watch [<run>] [-v] [--no-follow]`
- `pose delegate wait <run> [--timeout <d>] [--json]`
- `pose delegate resume <run> [--wait-until-reset[=<max>]] [--dry-run] [--json]`
- `pose delegate handoff <run> --to <agent|auto> [--dry-run] [--json]`
- `pose delegate cancel <run> [--json]`
- `pose delegate agents [--json]`
- `pose docs-check [--json] [--explain <rule>]`
- `pose docs-init [--profile library|service|cli|monorepo]`
- `pose docs-review <resolve <doc> [--no-change --reason <text>] [--commit <sha>]|request <doc>|--all-stale>`
- `pose docs-sync [--dry-run]`
- `pose doctor [--json] [--fix]`
- `pose dora-metrics [--application <app>] [--environment <env>] [--window-days N] [--json]`

### E

- `pose estimate [project|roadmap:slug|milestone:slug/id] [--calibrate] [--implementers N] [--reviewers N] [--reduce-by N%] [--json]`
- `pose events-housekeeping <list-expired|purge> [--older-than-days N] [--apply]`
- `pose extension <install|list|remove|verify> [...]`

### F

- `pose fixes start [--name <lane>]`
- `pose fixes commit --spec <slug> -m <message> <path>...`
- `pose fixes publish [--spec <slug>]`
- `pose followups [--open|--all] [--json] [--owner <alias>] [--overdue] [--similarity N] [--fail-overdue]`

### H

- `pose help`
- `pose history-check [--strict|--tolerant]`
- `pose hooks <install|uninstall|status> [--force]`

### I

- `pose identity add [<principal>] --key <file.pub> [--role <role>] [--apply] | list [--json] | remove <principal> [--fingerprint <fp>] [--apply]`
- `pose import <spec-kit|openspec> <path> [--dry-run]`
- `pose index [--verify]`
- `pose init [--wizard [--yes]]`
- `pose insights [...]`
- `pose install <dir> [--locale tag]`
- `pose issuer init <name>`
- `pose issuer pin <name|name:public-key> [--attestations] [--human-authority] [--audience <id>] [--apply]`
- `pose issuer list [--json]`

### K

- `pose knowledge-check [--strict|--tolerant] [--max-overdue N]`
- `pose knowledge-housekeeping <list-expired|archive-expired|purge-archived> [--dry-run|--apply]`
- `pose knowledge-suggest <query>`
- `pose knowledge-usage [--json]`

### L

- `pose lint-spec <slug>|--all [--strict|--tolerant] [--required-only] [--ready-check] [--design-check]`

### M

- `pose migrate v7 --dry-run [--json]`
- `pose migrate layout --dry-run [--json] | --apply --plan-digest <digest>`
- `pose migrate evidence --dry-run [--json] | --apply --plan-digest <digest>`

### N

- `pose new-adr "<title>"`
- `pose new-knowledge <type> <slug>`
- `pose new-roadmap <slug>`
- `pose new-spec <slug> [--folder|--legacy] [--task <xref>] [--expect-context <digest>]`
- `pose new-spec-qualified <slug> --task <xref> --expect-context <digest>`
- `pose next <queue> [--claim --agent <id>] [--json]`

### P

- `pose path <.pose/ path>... [--absolute]`
- `pose portfolio-projection`
- `pose public-claims [--strict|--tolerant] [--json]`
- `pose publish [--spec <slug>] [--remote <name>] [--dry-run]`

### R

- `pose reconcile-evidence`
- `pose record-deployment --environment <env> --deployment-kind <kind> [...]`
- `pose record-incident --environment <env> [...]`
- `pose recurrence-check [--strict|--tolerant] [--window-days N] [--threshold T] [--flap-threshold N] [--include-pass]`
- `pose recurrence-effect [--register ...] [--json] [--fail-ineffective]`
- `pose release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw> --version vX.Y.Z`
- `pose release-notes --version vX.Y.Z`
- `pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>`
- `pose report --task "..." [--outcome pass|fail|partial|skipped|unknown] [--since <ref>] [--git-stage] [...]`
- `pose report-limitation --title "..." --kind limitation|bug|suggestion [--body "..."] [--submit]`
- `pose reports-housekeeping <list-stale|archive-stale|purge-archived> [--older-than N] [--dry-run|--apply]`
- `pose review bundle <scope|xref> [--json] [--explain] [--seal [--lead <vendor>[/<model>]]] [--expect-context <digest>]`
- `pose review attest <bundle-id> --reviewer <execution-id> --decision <decision> --evidence <ref> [--criterion <c>] [--tool <t>] [--finding <f>] [--plan-digest <sha>] [--apply]`
- `pose review attest --envelope <project-relative-path> [--apply]`
- `pose review auto-attest <bundle-id|scope-ref> [--reviewer <id>] [--apply]`
- `pose review verify <scope|xref|bundle-id|bundle-path> [--json]`
- `pose review record <scope|xref> --reviewer <execution-id> --decision <decision> --evidence <ref> [--apply] [--expect-context <digest>]`
- `pose review groups [--json]`
- `pose review self <spec:slug|xref> [--json] | --report [--json]`
- `pose review-check <scope|xref> [--json]`
- `pose review-plan <scope|xref> [--json] [--explain]`
- `pose roadmap-check <slug> [--strict|--tolerant] [--json]`
- `pose runtime serve|start|attach|status|stop|restart [--idle <d>] [--drain <d>] [--json]`
- `pose runtime run [--envelope] [--timeout <d>] <review-check|closeout-check|artifact-check|surface-check|roadmap-check> [args...]`

### S

- `pose semantic-suggest <query>`
- `pose serve-mcp --stdio`
- `pose serve-mcp`
- `pose settings [list|get <key>|set <key> <value> [--apply]|unset <key> [--apply]] [--json]`
- `pose setup [--json] [--no-input]`
- `pose skills-check [--strict|--tolerant]`
- `pose spec-format <migrate <slug>|--all [--format folder|flat] [--dry-run]|status> [--json]`
- `pose spec-transfer preview --source <xref> --destination <xref> --map R1=equivalent:R1 [--json]`
- `pose spec-transfer apply --plan <file> --digest <sha256> --authorize-project <id>...`
- `pose spec-transfer resume --operation <id> --project <id> --authorize-project <id>...`
- `pose spec-transfer status --operation <id> [--project <id>]`
- `pose specs [--visibility active|historical|all] [--storage any|tree|archived] [--recent [N]] [--status S] [--since YYYY-MM-DD|<days>d] [--components tags] [--json] [--envelope]`
- `pose stacks [--path dir] [--json]`
- `pose start spec:<slug> [--json|--apply --digest <sha256> [--json]|--status [--json]|--cancel|--recover-lock <owner digest> [--json]]`
- `pose state [init|refresh [--if-stale]|diff]`
- `pose state --governance [--scope <ref>] [--json]`
- `pose state --attention [--scope <ref>] [--actor <id|role>] [--phase <p>] [--kind <c>] [--json]`
- `pose stats [workflows|tasks|contexts] [--since-days N] [--json]`
- `pose stats governance [--since-days N] [--maturity-days N] [--min-sample N] [--band baseline|elevated|critical|unknown] [--report-type standard|doc-audit|unknown] [--waits] [--rework] [--outcomes] [--json]`
- `pose storage status [--compare <commit>] [--json]`
- `pose storage analyze [--limit N] [--cursor TOKEN] [--compare <commit>] [--json]`
- `pose storage cleanup [--select PATH] [--restore] [--dry-run | --apply --expect-plan DIGEST] [--json]`
- `pose storage disposition --findings PATH --choice keep|triage|consolidate [--destination PATH] [--json]`
- `pose storage retention [--profile essential|balanced|audit] [--scope REF] [--json]`
- `pose suggest [<type>] [--domain <d>] [--path <p>] [--json]`
- `pose suggest --changes [<range>] [--json]`
- `pose suggest-feedback`
- `pose surface-check [--spec <slug>] [--results <path>] [--strict|--tolerant] [--json]`

### T

- `pose telemetry <enable|disable|status>`
- `pose trace-replay <slug> --commit <revision>`

### U

- `pose update [--dry-run] [--force] [--no-self] [--locale tag]`
- `pose usage [--since-days N] [--tool NAME] [--surface cli|mcp] [--json]`

### V

- `pose validate [--strict|--tolerant] [--stack s] [--module path] [--report] [--json-out f] [--junit f] [--sarif f] [--changed-from rev [--changed-to rev] | --carry] [--jobs n] [--explain] [--emit-plan f]`
- `pose version`

<!-- end:commands -->

## Setup, attention and authority

| Command | Purpose |
|---|---|
| `pose setup [--json] [--no-input]` | Inspect configuration; interactive setup offers confirmed steps |
| `pose adopt --list` | List supported capabilities, prerequisites and recorded decisions |
| `pose state --governance [--scope REF] [--json]` | Explain effective policy and legacy cutoffs |
| `pose state --attention [--scope REF] [--actor ID] [--phase P] [--json]` | Project obligations, coverage, recipients and phase restrictions |
| `pose action list --present` | Group open material requests for a conversation |
| `pose action show ID --json` | Inspect a request, its journal and answer assurance |
| `pose identity list` | Inspect registered principals and public signing keys |
| `pose issuer list` | Inspect local issuers and trusted pins |
| `pose context --project-id ID --task XREF --json` | Resolve canonical project authority before qualified writes |

## Scaffold

| Command | Purpose |
|---|---|
| `pose init [--wizard [--yes]]` | Install POSE in the current repository when no instance exists (the installer's flags pass through), otherwise confirm it is installed; the wizard then detects stacks and seeds the validation matrix |
| `pose specs [--recent N] [--status S] [--since D] [--json]` | List active specs, newest first. Use `--visibility all` to include history |
| `pose specs parallel-plan [<slug>...] [--max N] [--json]` | Group draft and ready specs into batches that can be implemented at once: no dependency between them and no overlap of declared artifacts (or of components, for a spec that declares none); at most `--max` specs per batch, or `work.max_parallel_specs` when `--max` is not given (1 by default); a spec whose prerequisite outside the plan is not done is listed as blocked, not scheduled |
| `pose specs worktree <slug> [--base <ref>] [--apply]` / `--list` | Create a worktree on branch `spec/<slug>` in `<project>-wt/<slug>` beside the main worktree (the same place from any linked checkout), or list them; without `--apply` it only prints the `git worktree add` it would run. The base commit must already hold the spec, the destination must not exist and its parent must be a plain directory, and the branch name must pass `git check-ref-format`. Merging back stays manual |
| `pose spec-format <migrate|status> [<slug>|--all] [--format folder|flat] [--dry-run]` | Inspect and migrate specifications to chronological layout with companion preservation |
| `pose new-spec <slug> [--folder|--legacy]` | Create `.pose/project/specs/YYYY-MM-DD-<slug>.md` from the template; `--folder` writes `YYYY-MM-DD-<slug>/spec.md`, `--legacy` writes `<slug>/spec.md` |
| `pose new-roadmap <slug>` | Create a governed roadmap in `.pose/project/roadmaps/` |
| `pose new-adr "<title>"` | Create a dated ADR |
| `pose new-knowledge <type> <slug>` | Create handoff/note/decision-log (`--owner`, `--ttl-days`, `--restricted`) |

## Find active work and history

In POSE 8, `pose specs` lists drafts, work in progress and blocked specs in either review mode.
**Scripts upgrading from the complete listing** should use `pose specs --visibility all --json`.

| Goal | Command |
|---|---|
| See the ten newest active specs | `pose specs --visibility active --recent` |
| See closed work, including abandoned and superseded specs | `pose specs --visibility historical` |
| Find completed specs in either component | `pose specs --status done --components api,web` |
| Check obligations even on closed specs | `pose followups --open` |
| Inspect selection and counts | `pose specs --envelope` |

Explicit visibility wins. A contradictory status is a usage error (exit 2).
Otherwise status determines the view, with mixed states selecting `all`.
Next, archived storage implies historical. Finally, `--since` or `--recent` alone
select all states. Components match any requested tag. The date window uses
`created_at`, falling back to `completed_at` if missing. Results sort by creation
date descending, then slug ascending, before applying the recent limit (default 10).

Storage defaults to `any`. A completed spec can still be in `tree`.
The current reader supports only tree storage. A valid historical request for
`archived` returns an empty list on a tree-only project. Active plus archived
is invalid. No query moves files.

Plain `--json` returns an array. The optional `--envelope` adds selection, coverage,
an exact count basis and storage per spec. The excluded terminal count measures
the visibility filter before component and date filters. An unreadable catalogue
or duplicate identity fails with exit 1, even if hidden by a filter.

## Managed execution and contract changes

| Command | Purpose |
|---|---|
| `pose start spec:<slug>` | Preview readiness, dependencies, obligations and the R/A/D baseline without writing |
| `pose start spec:<slug> --apply --digest <digest>` | Apply the reviewed start under the adopted atomic-start contract |
| `pose start spec:<slug> --status` | Inspect the recorded baseline and managed-execution state |
| `pose amend <slug> --nodes --json` | Project versioned requirement, assumption and decision nodes |
| `pose close spec:<slug> --plan` | Inspect ordered closeout steps and current blockers |
| `pose close spec:<slug> --apply --reviewer <id>` | Execute closeout; stop where a judgment or authorization remains owed |
| `pose close spec:<slug> --apply --commit-records <batch slug> --commit` | Commit the uncommitted review records under the batch's trailer first, then, once the spec transitioned, commit the closeout under the spec's own trailer; a close that does not transition commits no closeout, while the review records already committed under the batch's trailer stay in history; a stopped close shows a resume command that keeps `--commit` |
| `pose review batch prepare --trailer <slug> --lead <vendor/model> [--supersede-interrupted]` | Open a review batch in a worktree beside the repository: one validation (in a repository that holds the engine, run by the engine built from the batch head as `pose publish` builds it, so on Linux a validation publish kept for the same engine source carries; elsewhere it runs whole), the index and the seals at the batch head, committed under the batch's trailer; an approval whose follow-ups a batch decided, all as waits, is closed before the validation; one with a follow-up decided as a fix is not closed and stays out until the correction is reviewed again; an approval with undecided follow-ups comes in for triage, and resumable interrupted runs are skipped with the reason; a spec whose requirement trace is incomplete is not sealed and is listed `failed` with the declarations to add: commit them, finish the batch, and the next batch seals it. Refuses while an interrupted run can still resume, since the new validation would supersede its bundle; `--supersede-interrupted` seals those scopes anew |
| `pose review batch run [--agent <name>] [--parallel <n>] [--now]` | Resume the batch's interrupted runs first, then review the groups, up to `review.batch_parallel_groups` at once (default one; `groups` dispatches every group at once; `--parallel` lowers it), settling them one at a time in group order; record each conclusion and close each approval once its follow-ups are decided, all as waits, ahead of any spec dependency that is not done: the closeout records each such dependency and `pose check` warns about it until it is done (a follow-up decided as a fix sends the approval back for review); stop at a usage limit (`--now` resumes before a recorded reset). A member whose reviewer answered without any tool call is dispatched again in a fresh session, at most twice, and each of those three sessions may be asked once more for its review, so it costs at most six runs; the status lists the runs dispatched again under `unengaged_runs`, while a nudge, which resumes the same session, is not listed there, and a member still unengaged after the second retry is `failed` |
| `pose review batch triage <slug> <follow-up> fix|wait --reason <why>` / `pose review batch triage --from <file>` | Decide each follow-up of a reviewed scope, approved or with changes requested; `--from` reads tab-separated lines (slug, follow-up, fix or wait, reason), checks them all before recording any, commits each scope's decisions once and closes an approval when all its decisions are `wait`. A `fix` sends the scope back for review after the correction. A wait whose reason is shared with another follow-up of the batch, or only restates why it does not block without naming a dependency, a rollout or its cost, is refused |
| `pose review batch dispatch [--apply] [--trailer <spec slug>] [--lead <vendor/model>] [--agent <name>]` | Show whether `flow.policy` asks for a review now, and what would be done: open a batch, continue it, or validate it again because its base moved. Nothing changes without `--apply`. See [Dispatching by policy](#dispatching-by-policy) |
| `pose review batch status` / `finish [--abandon]` | Show each scope's state and the next command; bring the batch branch into its origin without rewriting history, then remove the worktree. `finish` refuses while a scope still waits (the worktree holds the interrupted runs' sessions); `--abandon` gives them up. On a batch still preparing, `--abandon` discards the worktree's uncommitted contents (its unsealed bundles) and deletes the branch without merging it |
| `pose close spec:<slug> --resume --reviewer <id>` | Resume a recoverable closeout from its checkpoint |

Use digests from the current preview rather than reusing a stale plan. The
baseline establishes observable ordering, not when a decision was actually
made. See [instance operation](operate.md) and [review and trust](review-and-trust.md).

## Deterministic gates

| Command | Purpose |
|---|---|
| `pose check [--strict|--tolerant] [--timings]` | Structural integrity + matrix schema + task-map sync + spec graph + schema version + the published index set is whole; `--timings` prints each phase's wall time and `--cpu-profile <path>` writes a CPU profile for `go tool pprof` to a new file (refused when the path exists, uses `..`, is the `--json-out` file, or names a directory the `--json-out` file is written into or the reverse), published only when the run ends, and a profile that cannot be published fails the run; a terminal closeout verdict is reused only from a local record authenticated by a private per-user key, while the engine, review policy, index and review-bundle catalogue are unchanged and every read it made, replayed inside the project, returns the same bytes, by the same running binary, and before the earliest expiry or issue time of a claim the verdict judged against the clock (an authority claim, a run proof), and never by a run whose clock reads earlier than the one the verdict was judged at (cache in the instance cache directory, `.pose/cache/closeout-verdicts.json` in the default layout, untracked); reuse is off on Windows, where the key's owner cannot be verified; anything else falls back to full verification, and each reused verdict is replayed twice — when it is chosen and once more at the end of the gate; `--no-reuse` verifies every scope and is the comparison mode; `--timings` says how many verdicts were reused, how many a changed read or the clock set aside, why none was, and why no record was kept |
| `pose validate --strict [--module p] [--explain]` | [Run selected checks](monorepo-recipes.md). Inspect counts and [output formats](#output-two-channels-one-contract). |
| `pose lint-spec <slug>|--all [--ready-check] [--design-check]` | Section content and lifecycle gates; `--design-check` projects structured Assumption/Decision basis read-only with objective diagnostics |
| `pose followups [--open|--all] [--overdue] [--owner @alias] [--fail-overdue] [--similarity N] [--json]` | Aggregate follow-ups, overdue triage dates and near-duplicate candidates |
| `pose settings list --json` | [Inspect effective settings, preview and apply changes](settings.md). |
| `pose knowledge-check [--max-overdue N]` | Knowledge schema + overdue backlog |
| `pose recurrence-check [--window-days N] [--threshold T]` | Recurring failing task slugs |
| `pose history-check` | All history JSONL must be git-tracked |
| `pose artifact-check --spec S [--from A --to B]` | Reconcile declared artifacts with an immutable Git change set |
| `pose surface-check [--spec S] [--results P]` | Prove composition/reachability with current typed validation evidence |
| `pose roadmap-check <slug>` | Evaluate member closeout, registered cut criteria and required delivery findings |

## Component-aware and convergent review

| Command | Purpose |
|---|---|
| `pose review-plan <scope> [--json] [--explain]` | Resolve the deterministic component-aware plan, provenance, criteria, safe native-tool guidance and plan digest |
| `pose review bundle <scope> [--json] [--explain] [--seal]` | Prepare the semantic review subject or persist it as an immutable `rvb-` bundle after required evidence is current |
| `pose review auto-attest <bundle-id|scope-ref> [--reviewer <id>] [--apply]` | Extract matching evidence from validation results, resolve tool dispositions and report which criteria still await a reviewer's judgment; `--apply` records only when none do |
| `pose review attest <bundle-id> --reviewer ID --decision D --evidence REF [--criterion C] [--tool DISPOSITION] [--finding F] [--plan-digest SHA] [--apply]` | Preview or append a local `rva-` attestation bound to the exact sealed bundle |
| `pose review attest --envelope <project-relative-path> [--apply]` | Verify and preview/import a policy-trusted external attestation envelope |
| `pose review verify <scope|bundle-id|bundle-path> [--json]` | Verify bundle freshness, attestation completeness and closeout readiness |
| `pose review record <scope> --reviewer ID --decision D --evidence REF [--finding F] [--tool DISPOSITION] [--plan-digest SHA] [--apply]` | Record a review against the scope's current plan; when review bundles are enabled it requires a current sealed bundle and binds to it |
| `pose review-check <scope> [--json]` | Enforce the current review plan and accepted attempt/attestation |
| `pose closeout-check <scope> [--json]` | Evaluate hierarchical spec, milestone or roadmap closure |

`<scope>` is `spec:<slug>`, `milestone:<roadmap>/<id>` or
`roadmap:<slug>`. Component-aware planning and sealed bundles are explicit
policy opt-ins; legacy policies and historical attempts remain readable. The
convergent path is:

```bash
pose review bundle spec:customer-export --explain
pose validate --strict
pose review bundle spec:customer-export --seal
```

**Pause for the reviewer.** Take the sealed ID from the previous step.
`pose review auto-attest <bundle-id> --reviewer agent:reviewer-a` prepares
mechanical answers. Inspect `review_attestation.pending`. An eligible reviewer
must judge each open criterion and record `pose review attest` with sealed
evidence and the required proof. Only if no judgments remain may the reviewer
use `auto-attest --apply`. A check for the wrong component cannot establish
coverage. Collect the required evidence and reseal if the subject changes.
[Check the attestation format](#what-an-attestation-has-to-show) before continuing.

```bash
pose review verify spec:customer-export
pose review-check spec:customer-export
pose closeout-check spec:customer-export
```

The bundle digest includes governed semantic inputs, attributed patch/tree
identity, consumed plan inputs and required evidence identities. Lifecycle
bookkeeping, generated state and the attestation itself stay outside that
digest, so approval does not invalidate its own subject. Semantic or source
changes create a superseding bundle with a typed delta; derived closeout
updates do not force a mechanical rereview. Plan resolution, bundle preview
and verification never execute recommended tools or widen caller authority.

### What a sealed bundle fixes

Sealing records, inside the bundle, everything later verification judges it
by, so an old approval is never re-judged by today's configuration:

- the attributed change sets and subject, the plan and the review profiles it
  selected per component, and the identities of the required evidence;
- the governance contracts in force when it was sealed — `component-aware`,
  `review-bundles`, `evidence-vocabulary` — so a contract adopted later never
  reaches it;
- the gates that decide it: whether `approved-with-reservations` closes, which
  severities an accepted risk may carry, and whether a prior criterion
  disposition may be reused.

The one setting read live is `require_signed_attestations`: tightening signing
deliberately applies to bundles sealed before the change. A bundle sealed by an
older engine carries none of these fields and is judged by the dated
`contract_adoptions` rule and conservative gates instead. Sealing warns about
evidence produced against a commit other than the head it approves — accepted
as current, but named so a reviewer can tell carried-forward evidence apart.

### What an attestation has to show

- A criterion recorded `passed` must cite evidence the sealed bundle contains,
  of a class the criterion accepts. `evidence_classes` is a disjunction: any one
  of the listed classes satisfies it.
- Evidence for a criterion or tool scoped to a component must come from that
  component. A result from a directory *inside* a component does not answer for
  the whole component; a module-wide run does answer for its subtree.
- `--criterion ID|disposition|evidence|rationale` records a disposition for a
  required criterion: `passed`, `not-applicable` (a rationale is required) or
  `finding` (the evidence slot names a finding this attestation records).
- `--finding ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]`
  records a finding. Every finding needs a severity and an action. `resolved`
  and `wont-fix` close it; `accepted-risk` closes it only for a severity the
  sealed gates accept and only with an owner, a rationale and a review date;
  `within-limit` closes it at any severity, only with the id of a limit the
  spec declares under `### Accepted limits` and the bundle sealed (the ninth
  field, `limit`) and a rationale; `open` and `changes-requested` block
  closeout. A reviewer records it from a follow-up whose `limit` names that
  sealed limit.
- The decision must be `approved`, or `approved-with-reservations` where the
  sealed gates allow it.

## Discovery, metrics, artifacts

| Command | Purpose |
|---|---|
| `pose suggest [<type>] [--domain d] [--path p] [--json]` | Canonical trail: workflow + skill + rules |
| `pose fixes start [--name <lane>]` · `pose fixes commit --spec <slug> ...` · `pose fixes publish [--spec <slug>]` | A fix lane beside the publishing checkout: open it up to date, commit under a spec (a closed spec takes no trailer), and publish through the checkout when no batch runs there |
| `pose publish [--spec <slug>] [--remote <name>] [--dry-run]` | Say the plan, then build, validate, lint the spec, commit the regenerated index, check and push one clean commit (`--dry-run` only says the plan); stops at the first failing step and names it. In a repository that holds the engine, the build is `go build -trimpath -buildvcs=false`, so one source gives one engine identity, the sha256 of the executable, wherever it is checked out; that identity is read on Linux only, and a development engine elsewhere is not comparable |
| `pose commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>...` | Commit only the paths and the spec under one contiguous trailer block; refuses a closed spec; declares new paths in `### Artifacts` and adds the log entry in the same commit |
| `pose suggest --changes [<range>] [--json]` | Whether the touched paths need a spec: the specs that declare them, contract surfaces, and a level (spec, reuse, closed, none, choose) |
| `pose stats [workflows|tasks|contexts] [--since-days N]` | Outcome aggregation from history |
| `pose stats governance [--since-days N] [--maturity-days N] [--min-sample N] [--waits] [--rework]` | Separate governance preparation, judgment, intervention, freshness and coverage dimensions, plus request waits (age, attributed wait, known blocking) and rework causes; no quality score |
| `pose migrate v7 --dry-run [--json]` | Read-only inventory of legacy representations a future major would convert, keep or refuse, with removal criteria; writes nothing |
| `pose migrate layout --dry-run [--json]` / `--apply --plan-digest <digest>` | Preview or apply the move of `.pose/` to the layout by purpose (ADR `instance-layout-by-purpose`); every move is recorded in the relocation journal and layout 2 is published only after the moves are verified; an interrupted apply resumes with the same digest; an engine whose readers are not yet ready (until the layout switch) previews but refuses `--apply`, and `pose update` migrates automatically only with an engine whose readers are ready; in a Git work tree the apply stages each moved tracked file at its new path with its committed content, so a later `git add` does not change its line endings; review evidence moves in a second step, `pose migrate evidence`, which the apply names when there are records to move |
| `pose migrate evidence --dry-run [--json]` / `--apply --plan-digest <digest>` | In layout 2, move each review record (bundle, attestation, run with its transcript, events, witness and proofs, conclusion) into the directory of its bundle, `.pose/evidence/<kind>/<slug>/<bundle-id>/`, so a scope reads only its own records; a record whose bundle is not known stays where it is and is listed; an interrupted apply resumes with the same digest; the relocation journal records one entry per ledger directory, and a path a sealed record names resolves by its id to where the record is now, so no seal is rewritten; in a Git work tree the apply stages the moves with their committed content; `--commit --spec <slug> [--trailer <Key: value>]...` also commits them: one structural commit of the moves and journal entries, naming the plan and carrying no `POSE-Spec` trailer, then the spec's execution log naming that commit under its trailer (an open spec and an otherwise empty index are checked before anything moves) |
| `pose assess design --spec S [--json] [--max-files N] [--max-bytes N]` | Bounded structural delta projection from the canonical review subject; no complexity score and no writes |
| `pose usage [--since-days N] [--tool NAME] [--surface cli|mcp] [--json]` | Automatic local tool calls, outcomes, finding lifecycle and latency by CLI/MCP surface |
| `pose usage adjudicate --tool NAME --finding ID --verdict valid|wont-fix|false-positive --reason TEXT --by ALIAS` | Append a reviewed finding verdict to `.pose/usage/verdicts.jsonl` |
| `pose index` | Regenerate all indexes (repo-map, spec-graph, roadmaps…). POSE never fetches a missing Git object: in a partial clone whose history it cannot read, it stops and says to fetch the history without the clone's filter (`git -c remote.origin.partialclonefilter= fetch --refetch origin`) or to use a clone made without `--filter`; with a Git that would fetch missing objects anyway — older than 2.44.1, or 2.45.0 — the index refuses a partial origin or partial submodule repository: update to 2.44.1, 2.45.1, 2.46 or later, or index from a full clone. A delegated review needs such a Git even from a full clone (see `pose delegate`) |
| `pose report --task "..." [--outcome pass|fail|partial|skipped|unknown] [--spec S] [--since ref] [--change-from A --change-to B] [--validate-output P] [--git-stage] [...]` | Versionable report + history JSONL; `pose report --help` lists the supported flags |
| `pose public-claims [--strict|--tolerant] [--json]` | Check that every surface a project declares (site, README, docs) claims the current candidate version, and report separately whether that candidate was prepared and which version has retained publication evidence, from `.pose/delivery/public/claims.json` (opt-in; start from `.pose/governance/templates/public-claims.json`) |

`pose usage` needs no counters from agents. POSE records recognized terminal
CLI commands and project-backed MCP tool calls at their execution boundaries;
the query itself is excluded. Exact structured gates contribute their stable
findings, so the report can distinguish total observations from unique, new,
resolved and reopened findings. Generic failures remain conservative instead
of parsing arbitrary terminal output.

The journal is best-effort and local-only, outside the tracked worktree. Its
allowlisted event schema never persists command arguments, output, repository
paths/names, source content, project/user identity or raw finding IDs; scope
and finding identities are project-local HMAC fingerprints. Recording failure
never changes the wrapped command's output or exit code. Use
`POSE_USAGE_DISABLED=1` to disable collection. These are POSE product-usage
signals, separate from DORA delivery metrics and unsuitable for individual
productivity scoring.
Set `POSE_USAGE_DIR` only when an operator needs an explicit absolute local
state directory (for example, a persistent container mount); the default Git
common-dir/user-cache resolution is preferred.

POSE does not infer human verdicts. `pose usage adjudicate` records an explicit
decision in a tracked, append-only project journal. The finding ID must be a
bounded stable identifier; relative slash-separated check IDs are accepted,
while absolute paths, traversal and free-form text are rejected. Reports show
`valid`, `wont-fix`, `false-positive` and unmatched totals separately from automatic
observations; the false-positive rate uses only matched adjudicated findings.
Review the identity and reason before committing the journal. See
[Analytics and delivery metrics](analytics.md) for interpretation.

## DORA and adoption metrics

| Command | Purpose |
|---|---|
| `pose record-deployment --application A --environment E --deployment-kind planned|rework --status success|failure --source manual|ci|webhook [--deployed-at RFC3339] [--lead-time-seconds N] [--change-ref R]` | Ingest one schema-v2 deployment event |
| `pose record-incident --application A --environment E --started-at RFC3339 --severity minor|major|critical --source manual|ci|webhook [--resolved-at RFC3339] [--caused-by-deployment]` | Ingest one schema-v2 incident event |
| `pose dora-metrics [--application A] [--environment E] [--window-days N] [--json]` | The current 5 DORA metrics for one production environment; `E` defaults to `production` |
| `pose adoption-metrics [--json]` | Activation, time-to-first-gate, retention, task success — derived from specs/history POSE already owns |
| `pose events-housekeeping <list-expired|purge> [--older-than-days N] [--apply]` | Retention/deletion for stored deployment/incident events |

Deployment and incident events are explicit input only — POSE never infers
them from commits — and carry no identity field beyond `application` and
`source`; every metric is a team/application aggregate, never an
individual score. The five metrics are deployment frequency, lead time for
changes, change failure rate, failed deployment recovery time and deployment
rework rate. Recovery includes only resolved incidents explicitly marked
`caused_by_deployment`; rework requires every scoped deployment to declare
`deployment_kind`, otherwise that metric reports `unavailable` instead of
guessing that legacy events were planned. Schema-v1 JSONL remains readable.
See [DORA metrics guide](https://dora.dev/guides/dora-metrics/).
For a side-by-side model of usage, adoption and delivery signals, see
[Analytics and delivery metrics](analytics.md).

## Semantic governance assist

| Command | Purpose |
|---|---|
| `pose semantic-suggest (--for <spec-slug>|--query "text") [--top N] [--provider lexical] [--json]` | Advisory suggestions: related follow-ups, recurrence patterns and knowledge, each cited with score/rationale/provider |
| `pose suggest-feedback --for <spec-slug> --ref <artifact-ref> --kind knowledge|followup|recurrence --decision accept|reject [--score N]` | Record a minimized accept/reject decision (never the candidate's content) |

Suggestions are advisory only — they never gate a check or mutate a spec.
`lexical` (deterministic, offline token/sequence similarity) is the only
approved provider today; sensitivity-restricted knowledge is filtered
before any retrieval, never suggested.

## Capability assessment

[Open Capability assessment in Maintenance and releases](maintenance.md#capability-assessment)

## Docs governance

[Open Docs governance in Maintenance and releases](maintenance.md#docs-governance)

## Cross-repository portfolio

[Open Cross-repository portfolio in Maintenance and releases](maintenance.md#cross-repository-portfolio)

## Harness evidence reconciliation

[Open Harness evidence reconciliation in Maintenance and releases](maintenance.md#harness-evidence-reconciliation)

## Import existing SDD specs

[Open Import existing SDD specs in Maintenance and releases](maintenance.md#import-existing-sdd-specs)

## Open-Source POSE Contributor Mode

[Open Open-Source POSE Contributor Mode in Maintenance and releases](maintenance.md#open-source-pose-contributor-mode)

## Measuring storage on development builds

Run `pose storage cleanup --select PATH --json` for a read-only plan.
Select one expired knowledge document or one report older than 120 days
using its project-relative path. Repeat the same selection with
`--apply --expect-plan DIGEST` to archive the selected document. A stale
plan or incomplete coverage blocks the move. Archiving retains the bytes
and records the relocation. No evidence is purged.

Without `--select`, the command plans every note, report, checkpoint and
investigation at once, and lists the bytes of each class it leaves alone. Each
item says its action, its reason and how it is applied. `--apply --expect-plan
DIGEST` runs the `batch` items, up to 64, and stops at the first one it cannot
confirm. A checkpoint or a cache needs its own selection, a consolidation needs
`pose storage disposition`, and a leftover under TMPDIR needs `pose cleanup`.

Only an archived report older than 365 days is ever removed, and only when the
current commit holds the same bytes, no recorded path resolves to it and no gap
is open. `git restore --source=COMMIT PATH` takes it back. Elsewhere a gap bound
to one scope blocks that scope alone; `coverage_gap` lists what is open.

An item with reason `interrupted-operation` is the original of a move or
removal that stopped halfway, under a `.pose-archiving-` name. Check its
contents and rename it back before a new preview.

The plan also lists the two reproducible caches, each removed by its own
selection, and the leftovers under TMPDIR, which `pose cleanup` removes.

### Automatic maintenance

After a review batch ends, POSE collects its own leftovers as
`housekeeping.auto_cleanup` allows. These variables bound each round:

| Variable | Default | Limits |
|---|---|---|
| `POSE_MAINTENANCE_MS` | 2000 | Time. A read that blocks is left behind when it runs out |
| `POSE_MAINTENANCE_ENTRIES` | 128 | Directories judged |
| `POSE_MAINTENANCE_TREE_ENTRIES` | 32768 | Files read inside them |
| `POSE_MAINTENANCE_LISTING_ENTRIES` | 32768 | Names listed in TMPDIR |
| `POSE_MAINTENANCE_BYTES` | 1073741824 | Logical bytes removed |
| `POSE_MAINTENANCE_INTERVAL_SECONDS` | none | Least time between rounds |

A round that reaches a limit says so, and the next one goes on from there. It
never changes the verdict of the batch. A removal already started runs to its
end. `pose doctor` shows the last round: its time, the logical bytes removed
and, where the system tells, the bytes released on disk.

For a terminal closeout checkpoint, select its exact project-relative path.
Only a complete plan with action `quarantine` permits recovery. Apply it
with the same selection and `--apply --expect-plan DIGEST`. Under the
governance lock POSE rechecks ownership, references and terminal verification.
One private slot in the instance cache (`storage-checkpoint-quarantine.json`)
holds the original bytes and plan. No space savings are claimed. A different
or invalid record blocks recovery. Preserve that slot for operator review.
After an interruption, repeat the same command. If the plan changed, inspect
the source and slot before requesting a new preview. Across a UTC date
change use a fresh plan. Other inputs must still match.

To reverse quarantine, preview `pose storage cleanup --restore --select PATH --json`.
Use the returned restore digest with the same flags and
`--apply --expect-plan DIGEST`. The original quarantine digest cannot
authorize restoration. The destination must be absent. POSE rechecks
the reference census and terminal verdict, publishes the original bytes
and verifies the restored checkpoint before removing the private copy.
If confirmation fails, inspect both locations and preview again. When the
original bytes are already in place, a fresh `finish-restore` plan can remove
the verified private copy without rewriting the destination.

To plan the disposition of findings, pass a project-relative investigation
file ending in `-findings.md`. Select `keep`, `triage` or `consolidate`.
Only consolidation takes an existing Markdown document under knowledge,
reports, specs, rules or ADRs. The plan rechecks both digests and preserves the source even when
no backlink is known. It neither changes the files nor records a decision.

```sh
pose storage disposition --findings .pose/execution/investigations/example/2026-10-01-findings.md --choice triage --json
```

Start with `pose storage status`. Use `pose storage analyze --limit 20 --json`
to find the largest groups by family, type, producer, public scope and age.
This local inspection keeps every artifact, including barriers and unknown
files. It creates no index, usage record or cleanup plan.

| Schema 1 field | How to read it |
|---|---|
| `logical`, `root_direct`, `families` | Bytes per regular path. Direct files are a subset of the total. Family rows partition the total. Links to other paths and special files are skipped. |
| `classes`, `details[].custody` | Initial producer class and its declared source, sensitivity, readers, Git policy, promotion, clock and release condition. Class totals partition logical paths. |
| `protected_outputs` | Optional totals for the declared results path, other results and supporting files, and investigation originals. Unresolved or relocated results remain protected. |
| `protected_unique`, `estimated_reclaimable_bytes` | Each identified object stays protected once, including temporary and unknown types. A null estimate means the necessary references and authorizations have yet to be established. |
| `unique`, `allocated_bytes` | Hardlinks count once by filesystem identity. Allocation measures file blocks. Unsupported measurements are omitted. |
| `git.head`, `git.compare` | Regular blob bytes per path at a commit. Pass a full local commit ID with `--compare`. Pack size and network transfer require separate measurements. |
| `git.changed_local`, `git.ignored_local`, `git.deleted_paths` | Current sizes of changed and untracked paths, ignored paths, and a separate count of deleted paths. These overlap the local totals. |
| `details`, `groups`, `next_cursor` | Logical bytes per group, total group count and optional continuation. Repeat the same analysis with `--cursor TOKEN` (1–500 rows per page, default 50). Restart on a stale revision. |
| `cohort`, `as_of_utc` | Days since a public scope's `completed_at` in UTC. Open scopes and missing dates have separate buckets. Age grants no permission to delete. |

Read `permanent` as durable project history and `probative` as evidence used
to verify decisions. `operational` supports work in progress or recovery,
`temporary` covers staging and `derived` describes projections and caches.
A file can acquire stronger obligations through a reference. This inventory
reports the producer's initial class. It grants no permission to delete.
An `unknown` type remains protected. Verification of a decision, auditing
its exact bytes and reproducing its execution require separate evidence.

Exit 0 means complete coverage. Exit 1 with `complete: false` includes a
cause and recovery action in `issues`. Keep partial results separate. Exit 2
means invalid input or a stale cursor. The scan allows 30 seconds, 250,000
entries, depth 48, 48 MiB of path names per pass, 16 KiB per scope header,
64 MiB of headers overall and 32 MiB per Git response. After reading Git,
the scan checks file metadata, the project declaration and the headers used
to group work by age. Blocked specs remain open. For consistent comparisons
use a quiet checkout.

### Preview retention and explain a protected scope

Run `pose storage retention` for the whole project. To investigate a particular
spec, replace the example slug with one from `pose specs --visibility all`.

```bash
pose storage retention --scope spec:example
pose storage retention --profile balanced --json
```

The same command accepts `roadmap:slug` and `milestone:roadmap/id`.
Follow each chain from the reason on the left to the selected scope.
For example, an active spec can depend on a closed spec. An open follow-up
on that closed spec independently protects it. Check `pose followups --open`
for outstanding work. Prose mentions confer no authority.

A `historical-result-claim` counts an observed result path declared in a
historical spec. A `release-result-claim` also links the declaring spec to a
release manifest. These counts can overlap. Both names of a rename count
when both exist. The link protects the path without certifying that its
current bytes match a past release.

| Simulation | Evidence minimum from spec closure | Log minimum from verified run end |
|---|---|---|
| Essential | 30 days | 7 days |
| Balanced | 90 days | 30 days |
| Audit | No expiry | No expiry |

These are scenarios. None is a default. Dates use UTC, never file timestamps.
`minimum_reached` counts specs or logs past the calendar minimum.
`next_utc` is the next such boundary. A reopened spec suspends the clock.
Missing, inconsistent or future events cannot establish eligibility. A later
verified consolidation or obligation release can extend protection.
The current engine preserves original commitments, knowledge and report
history. **Eligible files remain zero**, even when a minimum has passed.
`project_protected_unique` covers the entire project, counting hardlinks once.

An optional shared `policy/storage-retention.json` under the instance
(`governance/policy/storage-retention.json` in layout 2) can add protections.
The following version 1 example records a hold and an external reader.
Use `bytes` when the reader needs the content or `identity` for historical lookup.

```json
{
  "schema_version": 1,
  "holds": ["spec:example"],
  "readers": [{"scope": "spec:example", "requires": "bytes"}]
}
```

There is no profile write or expiry command. The preview reports the project,
revision, policy and reference digests. It checks public source content twice
within a 2 GiB budget per pass and a 16 MiB structured record limit. The
graph allows 250,000 edges, 256 remote identities, depth 64 and 512 reasons
per explanation. Private file names and evidence text stay out of the report.

Exit 1 and `complete: false` mean partial coverage. Check `losses` before
using any counts. Inspect follow-ups and references, verify declared project
roots and retry with writers stopped. A changed binding, an unavailable
project, a cycle or an unknown producer keeps the affected material protected.
An invalid option exits 2. A failed scope lookup or unavailable project
binding exits 1 without a forecast.

## Maintenance

[Open Maintenance in Maintenance and releases](maintenance.md#maintenance)

## Validation concurrency and timing

Use `pose validate --jobs 4` to allow up to four checks at once. An exclusive check waits for running checks and runs alone. Use `--jobs 1` for serial execution. Verbose mode also runs serially. Terminal progress reports active checks and elapsed time. Results remain in matrix order.

In the JSON report, `jobs` is an upper bound. `counts.executed` includes checks cancelled while waiting for a slot or an exclusive barrier, even if the command never started. Skipped and carried checks are counted separately. `wall_seconds` measures dispatch through ordered result collection, including waits and overlapping work, excluding setup and exports.

## Output: two channels, one contract

POSE prints for two readers and keeps them apart.

| Channel | Carries | Where |
|---|---|---|
| **Result** | the verdict, the findings, the data a command was asked for | stdout |
| **Progress** | steps, module headers, usage, and the command's own failures | stderr |

For example, `pose check --json | jq` consumes the result channel. Keep stderr
when diagnosing a failed invocation: progress and parser errors are not findings.

| Flag / variable | Effect |
|---|---|
| `--json` | On commands supporting stdout JSON, print the command's result. In v7.4.1, `validate` is an exception: use `--json-out <path>`. Gates using the shared renderer carry `schema_version`, `command`, `outcome`, `findings[]` and `counts`; domain projections such as plans and stats have their own schemas. |
| `--json-out <path>` | Write the JSON result to a confined project-relative path on commands supporting this flag, retaining the human report. Prefer it to the deprecated `validate --json <path>`. |
| `--quiet` | Print the verdict alone. |
| `--verbose` | `pose validate` only: stream each check's output as it runs instead of capturing it. |
| `--color auto|always|never` | Force or suppress colour. |
| `NO_COLOR`, `POSE_COLOR=auto|always|never` | The same choice from the environment; the flag wins. |
| `POSE_LOCALE=en|pt-BR` | The language of every message POSE composes. |
| `COLUMNS` | The width prose wraps to (80 by default). Contract lines are never wrapped. |

Colour, symbols and the spinner exist only when the stream is a terminal, and
the profile is resolved per stream: `pose validate 2>progress.log` keeps stdout
decorated and writes a clean log. `TERM=dumb`, a redirected stream and
`--quiet` all fall back to plain lines, and a terminal that cannot be trusted
with UTF-8 gets an ASCII profile (`[ok]`, `[x]`, `[!]`). Colour never carries
meaning alone: the state's word is printed in every profile.

A long run reports each step with its outcome and duration. On a terminal the
active step is one line that repaints with a spinner, a counter and the elapsed
time; anywhere else the same facts arrive one line per event, with no escape
sequences:

```text
[module] pose-mcp (go, mode=strict)
  -> test go test -count=1 ./...
  <- test pass 18.4s
  <- typecheck fail 2.1s exit=3
      internal/cli/x.go:42: unreachable code
      full output in .pose/delivery/results/validate.json
2 step(s) · 1 pass · 1 fail · 20.8s
Result: FAILURE — required check failed
```

**Gate exit codes.** `0` the gate passed, `1` the gate failed, `2` the command was
used wrongly (an unknown flag, a missing value, a path outside the project).

| Command (tag and development) | Machine output | Action |
|---|---|---|
| `pose check --strict --json` | JSON on stdout | Fix failed gates before retrying |
| `pose validate --strict --json-out result.json` | File with `schema_version`, `outcome`, `counts`, `checks` | Check exit and executed checks. Bare `--json` is invalid. |
| `pose close spec:<slug>` | Plan and review diagnostics | Exit 3 means waiting for review. Deliver the bundle, verify approval, then resume the indicated plan. |

Lines machines depend on — the `Result:`/`Resultado:` verdicts and the
`name.field=value` diagnostics — are enumerated in the engine's
`testdata/contract-lines.json` and pinned by tests. Everything else is prose
that may be restyled between releases; use the supported structured channel for each command.

## Release lifecycle

[Open Release lifecycle in Maintenance and releases](maintenance.md#release-lifecycle)

### Release version source

[Open Release version source in Maintenance and releases](maintenance.md#release-version-source)

## Verified review authority

[Open Verified review authority in Review commands](review-reference.md#verified-review-authority)

### Guided setup

[Open Guided setup in Review commands](review-reference.md#guided-setup)

### Delegated review

[Open Delegated review in Review commands](review-reference.md#delegated-review)

#### Development branch: dispatch snapshot integrity

[Open Development branch: dispatch snapshot integrity in Review commands](review-reference.md#development-branch-dispatch-snapshot-integrity)

### Signed action answers

[Open Signed action answers in Review commands](review-reference.md#signed-action-answers)

### Native attestation issuers

[Open Native attestation issuers in Review commands](review-reference.md#native-attestation-issuers)

### Retrospective ABM replay

[Open Retrospective ABM replay in Review commands](review-reference.md#retrospective-abm-replay)

## Development branch behavior

**Unreleased; reviewed 2026-10-20.** Do not assume these changes are present in
v7.4.1. Read [Releases and development](evolution.md) for source and status.

- `close … --apply|--resume --json` emits a single operation result: `operation`,
  `outcome`, steps run, confirmed effects, pending criteria, cause and next action.
  A no-op reports `already-satisfied`; it does not claim it reverified closeout.
- Invalid arguments to `specs`, `specs facts`, `start` and `close` are refused
  instead of ignored. Failed operations on the machine channel retain typed
  results; retries distinguish earlier effects from steps actually run now.
- `index --verify` checks one published generation and its inputs without writing.
  Missing, mixed or modified generation data is unavailable, not an empty graph.
- Invalid action journals disclose their location and a recovery proposal;
  the engine does not truncate them. Corrupt or mismatched closeout checkpoints
  stop execution before steps. `start --recover-lock <owner-digest>` only recovers
  an owner proven dead under the supported same-machine conditions.
- Shared approval preflight refuses approving records that verification would
  reject, including stale or superseded subjects, through every writer channel.
  Negative review decisions remain recordable audit history.

These are additive hardening and automation changes. They do not authorize an
agent to repair journals, remove unknown locks or accept incomplete proof.

### Spec phase timing

Run `pose stats phases [project|spec:slug|roadmap:slug|milestone:slug/id] [--json]`
to inspect local phase events and completed intervals. Scope totals sum observed
spec seconds, including overlapping work. Each interval has its own sample count.
A missing duration is unknown. A zero round count means no rounds were observed.
Activity is local and rotates, so another clone can have less coverage.
Group participation uses the membership recorded at review time.
For project or matching group queries, `external_participation` lists qualified
ownership references and revisions from verified sealed manifests. External
members do not contribute to local durations or local round counts. A prerequisite
alone does not establish participation.

With all task boxes checked, the last reachable POSE-Spec commit before the
first review round supplies an estimated implementation date. Later commits
correct findings or close the spec. Without a recorded close, the last
POSE-Spec commit on the day in `completed_at` dates it. Dates taken from a
commit carry `inferred` in the JSON. To correct that metric in the local journal,
use `pose activity mark-ready SLUG 2026-12-02T14:00:00Z` with the actual instant.
This neither grants approval nor changes spec status.

### Weekly estimates

`pose estimate project --json` selects in-progress work and its local dependencies.
Use `roadmap:slug` or `milestone:slug/id` for explicitly planned work, including
draft members and prerequisites. Unresolved dependencies stop the estimate.
Use `--previous-json` with a prior JSON result from the same project and scope
to compare membership and the distributions of weekly capacity and review
rounds. An older file without distribution digests is compared by distribution
when today's evidence still gives its sample, and by averages otherwise.
`comparison` says which one was used. In JSON,
each forecast includes a prior_observation for a nonempty previous work list.
Percentile comparisons require dated observations for every previous member.
No baseline is written.

Without a saved forecast, use `--previous-checkout DIR` with a clean,
trusted checkout of an earlier ancestor declaring the same project ID.
The commit timestamp sets the cutoff. The JSON field `reconstructed`
reports its revision, work list and forecasts. Only available history can
be replayed. Missing event dates keep percentile comparisons unknown.
The command checks both revisions again before returning.

Each distribution uses completed project specs with a dated observation of
the corresponding milestone. The fallback is project-wide for all items.
One thousand reproducible trials sample weekly totals back to the earliest
sample within 52 weeks, including empty weeks. For acceptance the model draws
rounds per item and weekly round capacity from observed approvals. The two
forecasts are independent. They cannot establish the order of individual tasks.
A question mark or JSON null means there were fewer than two observations
or the percentile exceeded ten years. Zero remaining items use the reference date.
Backtests measure the next observed item at up to twelve prior weekly cutoffs.
They use the current surviving history and cannot reconstruct deleted records.

Add `--calibrate` to recreate the forecast of the whole scope at twelve weekly
origins and compare each percentile with what happened. The members of each
origin come from the specs and roadmaps Git had on the mainline at that time,
and the training stops there. Nothing is checked out. `late` means a percentile
date passed with a member still open. `bounded` means an undated member closed
early enough, or a dated one late enough, to settle a percentile. `pending`,
`unknown` and `unforecastable` origins do not count in the score.
An implemented spec without a recorded date is not remaining implementation.

#### Capacity scenarios

Add `--implementers N` or `--reviewers N` to simulate the remaining graph with
that many slots for each role. An omitted role takes the number usually busy at
once in the last 52 weeks. The simulation follows spec dependencies and, for a
roadmap or milestone, its declared order. Each trial draws the time to
implement, the number of review rounds and the time of each review and
correction from the project's own records. Implementation and correction are
elapsed times with idle hours included, and corrections go before new starts.
A spec already in progress is drawn from its beginning.

`flow.policy` decides the waiting. `sequential` starts nothing while a spec is
in review. `continuous` does so above `flow.review_wip`. `batched` sends a batch
to review at `gates.batch_ceiling` specs, when its oldest implementation passes
`flow.batch_max_age_days`, or when no implementation is left. Dependents then
wait for the implementation alone, as a deferred start does.

`kind=forecast` means the project sustained that concurrency for at least a
twentieth of its busy time, counting implementations and reviews but no
corrections, which may only be waiting. Any other answer is a `scenario`, which no history
supports. The output shows the usual and sustained numbers. Compare the dates
with the weekly forecast above them, since `--calibrate` checks that one only.

`--reduce-by 30%` looks for the fewest added slots that cut the time to the last
acceptance by 30%, at P50 and at P85. With `reached=false` no capacity does, and
`best` is the earliest date any reaches. The search takes an added slot never to
delay the work. `driver` lines name the activities most often on the chain of
steps that set the last acceptance, and `waits` what those steps waited for.

### Dispatching by policy

`pose review batch dispatch` reads `flow.policy` and the finished specs, which
are the in-progress ones with every task done and every requirement traced. It
prints the action it would take and changes nothing. `--apply` takes it. The
command is the only thing that dispatches, and no schedule runs it for you.

| Policy | Due when |
| --- | --- |
| `sequential` | Never. Each spec is reviewed by its own closeout |
| `batched` | The finished specs reach `gates.batch_ceiling`, the oldest passes `flow.batch_max_age_days`, or one has a priority at or under `flow.dispatch_priority` (`0` turns that trigger off) |
| `continuous` | Any finished spec waits |

A spec leaves the count, and the batch, while a review of it runs, or after a
review when none of its commits changed it since. `dispatch_held` lines give
the reason.

An open batch is continued first, whatever the policy:

- `run` resumes its interrupted reviews and dispatches the ones left. Calling
  again after a usage limit repeats no attempt.
- `revalidate` means that the origin branch moved and no reviewer has seen the
  batch, or that its preparation did not finish. The batch is discarded and
  another is validated and sealed on the current base.
- `settle` means that the origin moved after a review began. What began is
  concluded and nothing else of that batch is dispatched.
- `handoff` leaves the rest to you: follow-ups to decide, a correction, or
  `pose review batch finish`.

Opening a batch needs `--trailer` and `--lead`, as `prepare` does, and runs in
the session that implemented the specs, because the seals name it.

### Next work

Use `pose next implementation --json` or `pose next review --json` for a
suggestion. Use `pose next spec:slug` or `pose next review:spec:slug` to
inspect a scope.

The requirement trace decides when an implementation is finished. A
requirement without an entry, or deferred to a reason, keeps the spec in the
implementation queue, and `open_requirements` lists it. A deferral to another
spec is settled. A spec whose only open task is its review belongs to the
review queue. Without a trace section the task list decides, and the scoped
query asks for the trace after the tasks.

A spec goes through `start`, `implement`, `validate`, `write-trace` and
`write-report`. Its review then goes through `validate` while the sealed
subject has no structured evidence, `seal`, `dispatch`, `wait-run`,
`conclude-run`, `fix-findings` and `close`. An interrupted or failed run
answers `resume-run` or another `dispatch`. `resolve-blockers` comes with the
first `reasons`. When deferred gates review in batch, a finished spec answers
`await-batch`. Ask for `review:spec:slug` to follow its own review. Each
command checks again, and the answer approves nothing.

Read limitations before acting. The first selection may
be an older in-progress spec without a recorded owner. Verify ownership
before working on it. A completed start records history. An
interrupted start requires normal start recovery.

Use `pose next implementation --claim --agent id` or
`pose next review --claim --agent id`. Each call selects again under
the governance lock. A ready draft also goes through atomic start.
One reservation covers the whole review group and lasts ten minutes. It is
kept in the common Git directory, so every worktree of the repository on this
machine sees it and deleting the cache does not release it. Another clone or
machine does not see it. An interrupted start may leave a reservation until
expiry. The implementation queue also skips a spec whose `spec/slug` branch is
checked out in another worktree, and the review queue a review that is running
from one. If the ledger is damaged, the error names the
file to remove. The agent label conveys no authority. Dispatch still requires its own bundle,
plan and attempt ledger. MCP exposes read-only `pose_next` and preview or
apply through `pose_next_claim`.

### Briefings

`pose new-knowledge --type briefing pilot` creates five questions covering
the problem, evidence, options, success measure and decision. Exploration
requires no promotion. To record a decision, set `decided_by` to the decision
maker's handle and `promoted_to` to a comma-separated list of targets such
as `spec:feature`, `roadmap:delivery` or `adr:2026-12-02-choice.md`.
Each target declares `origin_briefing: knowledge:pilot` in its frontmatter.
Run `pose knowledge-check --strict` to check both directions. Attribution
does not grant authority or approve the target.

### Project vision

Read `.pose/project/vision.json` for the project's declared fronts. Each
front has an id, owner, desired outcome and roadmap slugs. Evidence pairs
a reported observation with its source. The file records declarations only.
It adds no commitments to the estimate. A roadmap can set `vision_front`
to its front id. The roadmap checks flag missing or inconsistent links.
