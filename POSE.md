# POSE — Project Operating Standard for Engineering

**Find your next step** · [Structure](#3-structure) · [Flows](#5-flows-per-task-type) · [CLI](#6-the-pose-cli) · [CI](#7-ci-policy)

- **Resume.** Check `pose version`, `pose setup --no-input` and `pose state --attention`. Restore missing sources before interpreting an incomplete view as an empty queue.
- **Start.** Consult `pose suggest feature`, review the spec and run `pose lint-spec <slug> --ready-check`. Inspect `pose start spec:<slug>` before applying.
- **Review.** Read `pose settings`. With `gates.mode=full`, inspect `pose close spec:<slug> --plan` for each spec. With `deferred`, keep the work committed and `in-progress` until review. See [delivery modes](https://docs.harne8.com/POSE/review-and-trust/#delivery-modes).
- **Close.** For a paused individual plan, resume after any required attestation and review record commit. For a batch, follow `pose review batch status` and verify the outcome of each spec after `finish`.
- **Upgrade.** Inspect Git status, keep a recoverable snapshot and read `pose update --no-self --dry-run`. Investigate incomplete previews. Never force a reinstall to work around a refused migration.

## 1) What it is

POSE is the engineering governance framework for **{{PROJECT_NAME}}**. People,
AI agents and CI share a versioned contract for starting, checking and
closing work. The project's architecture decisions and security policies apply
throughout.

When taking over work, run `pose state --attention`. Check for missing sources
and open the decision or review record behind each relevant item. Resume the
existing spec when one governs the task. Consult `AGENTS.md` and the task
workflow before deciding whether to create a spec.

For work that requires a spec, use Spec-Driven Development (SDD) to define
requirements and acceptance criteria. Follow the workflow for the task, run
the applicable checks and link results to requirements. Record pending
decisions and obtain any review required by project policy before closing.

The short agent contract lives in [`AGENTS.md`](AGENTS.md); this document is
the operating manual (structure, CLI, per-type flows, CI, governance).

---

## 2) Principles

1. **Scope first**: read only the instructions and artifacts needed for the affected directories.
2. **Plan before implementing**: a change that adds or changes a requirement goes through a spec/plan; a small fix reuses the spec in progress it belongs to, or needs none (criteria in `AGENTS.md`).
3. **Incrementalism**: small, cohesive, auditable deliveries.
4. **Deterministic validation**: prefer reproducible commands (`test`, `lint`, `typecheck`, `build`, contract/security checks).
5. **Risk transparency**: always surface gaps and human-review points.

---

## 3) Structure

See the [instance map](.pose/README.md). Layout 2 groups records by purpose.
Layout 1 retains the earlier directories. Use `pose path <.pose/…>` with
this engine. Keep barrier files intact and leave generated indexes to POSE.

On a development build, run `pose storage status` to measure local files
and bytes committed at HEAD. Use `pose storage analyze --json` for groups by
producer, scope and age since closure. Check `complete` before comparing
results. The inventory shows the initial producer class and preserves
every file. Temporary and derived data may still carry obligations.
A null recovery estimate means the necessary checks are pending.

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

When POSE creates a result, the operation records its owner, class, byte
count, completion and recovery action in memory. A stream grows as it is
written. Completion describes the output, independently of the check verdict.

| Output | Class and recovery |
| --- | --- |
| Test listings, validation cache, live events, draft context, probes and profile staging | Private temporary data. Rerun the check when the listing or cache is unusable. Consult the final run record for live events. |
| Publication log | Private segments under the Git directory. Success clears the run's scratch files. Failure retains a local diagnostic. Inspect interrupted runs before retrying. |
| JSON, JUnit, SARIF and plan exports, CPU profiles, reports, generated assessments, projections and task diagnostics | Diagnostics. Regenerate from the inputs. Review sensitive data before sharing. |
| Canonical validation, curated assessments and feedback, history, review records and release evidence | Proof. Preserve the original. Inspect the latest history entry before retrying an uncertain append. |

An explicit export cannot replace `results_path`. A report stages only its
history on request. A class alone never authorizes removal or staging. CLI
and MCP use the same project writers. External checks own any files they
create outside the POSE output interfaces.

Use `pose storage disposition` to plan what happens to investigation findings.
Choose `keep`, `triage` or `consolidate`. Consolidation requires an existing
Markdown document in knowledge, reports, specs, rules or ADRs. The plan
identifies both versions by digest and preserves the original, even when
the destination has no backlink. A changed destination needs a new plan.

Storage status counts historical contracts and exact JSON path or digest
references to auxiliaries separately. Each candidate is limited to 1 MiB.
Above 16 MiB of eligible results, the inventory withholds inferred groups.
These observations grant no authority to reuse or delete any result.

Run `pose storage retention` to compare hypothetical minimum ages. Add
`--scope spec:slug` to trace obligations that protect a spec even after it
closes. Essential models 30 days for evidence and 7 for logs, Balanced
models 90 and 30, and Audit has no expiry. Check `complete` and `losses` in
JSON. The preview preserves originals and activates no profile or cleanup.

```text
.pose/
  project/       specs, roadmaps, adr, changelogs, assessments, capabilities
  governance/    policy, workflows, templates, rules, validation-matrix.json
  execution/     actions, starts, closeout-plans
  evidence/      review records
  delivery/      releases, public, results
  knowledge/     reports, state, feedback
  index/         pose index
  cache/         local
  project.json   project_id, layout_version
  schema-version

.agents/skills/  # skills (source of truth; Codex-native format)
.claude/skills/  # Claude Code-compatible symlinks
pose             # native Go binary available on PATH
AGENTS.md        # short operating contract
POSE.md          # this manual
```

---

## 4) Key files

- [`AGENTS.md`](AGENTS.md): short contract, precedence and entry points.
- Subproject `AGENTS.md` (when present): local guidance, applied only to that directory's scope.
- [`.pose/governance/workflows/*.md`](.pose/governance/workflows/): procedure per work type (`feature`, `bugfix`, `review`, `refactor`, `documentation-update`, `recurrence-escalation`).
- [`.pose/governance/rules/*.md`](.pose/governance/rules/): domain rules; recurring content lives in [`.pose/governance/rules/_base-recurrence.md`](.pose/governance/rules/_base-recurrence.md).
- [`.pose/governance/templates/spec.md`](.pose/governance/templates/spec.md): the single per-feature spec template.
- `.pose/project.json`: the project's declared identity, `{"schema_version":2,"layout_version":2,"project_id":"proj.<name>","name":"…"}`, written by `pose install` and seeded by `pose update` from the id an older instance declared in `.mcp.json` or `AGENTS.md`. Resolution reads `POSE_DEFAULT_PROJECT_ID`, then a `POSE_PROJECT_ROOTS` binding, then this file, then the directory name; a binding that disagrees with the file is refused as `conflicting-project-binding`, a malformed file as `invalid-project-id`, and `pose doctor` reports both under `project.identity`. Declared once, the id is the same in every checkout, under any directory name, for the CLI and the MCP server.
- [`.pose/governance/templates/roadmap.md`](.pose/governance/templates/roadmap.md): governed roadmap template.
- [`.pose/governance/templates/changelog-fragment.md`](.pose/governance/templates/changelog-fragment.md): user-facing fragment per spec (written at closeout).
- [`.pose/governance/workflows/release.md`](.pose/governance/workflows/release.md): immutable release preparation, publication reconciliation and verification.

Release cuts use `pose release plan`, `prepare`, `check`, `notes`, `record`,
`status`, `open-next` and `backfill`. A tag is not publication; terminal release
confidence comes only from provider and independent-verification evidence.
- [`.pose/governance/templates/doc-audit-report.md`](.pose/governance/templates/doc-audit-report.md): template for editorial reviews and documentation audits.
- `pose` binary: native scaffold/check/validate/report automation and MCP server.
- [`.pose/project/specs/YYYY-MM-DD-<slug>.md`](.pose/project/specs/): living specs per feature.
- Native project-state artifact, generated by `pose state init` (`pose state`/`pose_project_state`) — optional, absent on a freshly-installed project; configurable staleness policy (optional, defaults 7 days / 20 commits — see §6).
- [`.agents/skills/`](.agents/skills/): skills in Codex-native format (`name`/`description` frontmatter, body with Required reading + Steps + Output requirements, optional metadata in `agents/openai.yaml`). Use `description` as the single routing source; Claude Code consumes the symlinks in [`.claude/skills/`](.claude/skills/) without requiring `when_to_use`.

---

## 5) Flows per task type

The operational step-by-step lives in the workflows. Each workflow also
includes the relevant "Execution — planner/implementer/reviewer mode" sections.

- Feature: [`.pose/governance/workflows/feature.md`](.pose/governance/workflows/feature.md)
- Bugfix: [`.pose/governance/workflows/bugfix.md`](.pose/governance/workflows/bugfix.md)
- Review: [`.pose/governance/workflows/review.md`](.pose/governance/workflows/review.md)
- Refactor: [`.pose/governance/workflows/refactor.md`](.pose/governance/workflows/refactor.md)
- Documentation: [`.pose/governance/workflows/documentation-update.md`](.pose/governance/workflows/documentation-update.md)
- Recurrence escalation: [`.pose/governance/workflows/recurrence-escalation.md`](.pose/governance/workflows/recurrence-escalation.md)

The agent contract (precedence, spec/ADR/check obligations, verification,
don'ts) lives in [`AGENTS.md`](AGENTS.md) and is **not** repeated here.

**Git attribution.** The engine reads the `POSE-Spec:` line directly. Keep
the block contiguous for Git's parser. If `pose artifact-check --spec <slug>`
surprises you, compare `claims` and `observed` and check the range between
commits carrying that slug. Never reuse a closed spec's trailer.

### 5.1 Spec lifecycle

Every spec created by `pose new-spec`
carries frontmatter with state and dates, preventing specs that linger "open"
after completion and follow-ups that rot into dead text.

```yaml
---
slug: <feature-slug>
status: draft        # draft → in-progress → done | superseded | abandoned
created_at: 2026-01-15   # stamped by pose new-spec
completed_at:            # filled on the transition to done
supersedes:              # slug of the superseded spec (when applicable)
depends_on:              # prerequisites: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
priority:                # integer >= 0 (lower = higher priority)
---
```

- **`status`** evolves `draft` → `in-progress` → `done`. Alternative terminal
  states: `superseded` (use `supersedes:` on the successor) and `abandoned`.
  `blocked` is not terminal: it is an operational condition a spec can leave.
  Readiness keeps a blocked spec not ready, still resolves its `depends_on`
  and reports `cause: dependency` or `cause: unknown`; spec transfer also uses
  `blocked` while a destination is staged. It is never a delivery outcome, and
  no command rewrites a legacy `blocked` spec to `in-progress`.
- **`created_at`/`completed_at`** give the spec's real time window (file mtime
  is unreliable — it changes on every edit).
- **`depends_on`** declares prerequisites as an **inline comma-separated
  list** (POSE frontmatter is flat by contract — never a multi-line YAML
  list), with typed refs: a spec slug, `milestone:<roadmap>/<id>` or
  `roadmap:<slug>`. Spec refs are resolved by `check` (existence + graph
  acyclicity); `milestone:`/`roadmap:` refs resolve against the governed
  roadmaps in `.pose/project/roadmaps/` when they exist. `depends_on` expresses a real
  technical/logical prerequisite; scheduling preference is `priority`'s job.
  The aggregated graph lives in
  [`.pose/index/spec-graph.json`](.pose/index/) (generated by
  `pose index`; frontmatter stays authoritative) and a spec's eligibility is
  queryable via the pose-mcp tool `pose_spec_readiness`.
- **`priority`** (optional) orders attack preference among eligible specs; it
  creates no blocking.
- **Follow-ups with disposition:** the `Final Report > Follow-ups` section is
  not free text. Each item gets a bracketed disposition — `[open]`,
  `[spawned: <slug>]`, `[covered: <slug>]`, `[duplicate: <slug>]`, `[done]`,
  `[wont-do: <reason>]`. That answers, per follow-up, whether it seeded a new
  spec, is already covered elsewhere, was triaged before, or was discarded.
  Open items additionally declare ownership and a triage service level with a
  trailing `(owner:@alias crit:low|medium|high review:YYYY-MM-DD)` group —
  the SLA is a triage promise, not an implementation deadline. That group is
  the only format read: it must be the last thing on the bullet, in
  parentheses, and the bullet may wrap. Ownership written any other way is
  ignored, so the item reads as `unowned` and never becomes overdue;
  `pose lint-spec` warns about it. Legacy items without the group are reported
  as `unowned` (warning at closeout).
- **Requirement trace:** at closeout, the `Validation > Requirement trace`
  subsection maps every declared `R<N>` to its outcome — `[satisfied]` with
  evidence (free text plus structured refs `check:`, `test:`, `report:`,
  `commit:`), `[waived: <reason>]` or `[withdrawn: <reason>]`. Orphaned or
  missing IDs fail `lint-spec --strict`; the MCP tool
  `pose_requirement_trace` exposes the bidirectional projection. A `test:` ref
  must name a test that exists in the repository, its submodules or a nested
  module repository the validation matrix registers: a Go test function or
  subtest, a JavaScript/TypeScript test title (exact or in slug form), a Python
  `test_` or Rust `#[test]` function, a tracked test file, or a `go test -run`
  pattern that selects a test. An unresolved ref fails `lint-spec` and
  `pose close` while the spec is open, and is only reported on a closed spec.
  `lint-spec` reads the worktree, so a test file not yet added to Git already
  resolves there; `pose close` resolves only what is committed, so the file
  must be committed before the close.

Closeout is an explicit step (skill [`pose-spec-closeout`](.agents/skills/pose-spec-closeout/SKILL.md)):
set `status: done`, fill `completed_at`, triage every follow-up and pass the
gate `pose lint-spec <slug> --strict`,
which blocks "done without `completed_at`" and "done with an undispositioned
follow-up". The aggregated live backlog (`pose followups --open`) feeds the
planning of new specs.

Follow-up triage has **two layers**, by design, to keep the CLI deterministic
and avoid cascading drift:

1. **Deterministic (CLI):** `pose followups`
   proposes near-duplicate candidates by lexical similarity. Reproducible, no
   network, runs in CI.
2. **Semantic + confirmation (agent):** the `pose-spec-closeout` skill judges
   intent equivalence (what lexical heuristics miss) and **confirms with the
   user before writing** the consequential dispositions
   (`[spawned]`/`[covered]`/`[duplicate]`) — reusing a follow-up is a
   decision, not a default.

---

## 6) The `pose` CLI

```bash
pose help                          # show help

# Scaffold and specs
pose init [--wizard [--yes]]       # install here when no instance exists (installer
                                   # flags pass through), else confirm it is installed;
                                   # --wizard then detects stacks and seeds the matrix
pose specs [--visibility active|historical|all] [--storage any|tree|archived] [--recent [N]] [--status S] [--since YYYY-MM-DD|<days>d] [--components tags] [--json] [--envelope]
                                   # list and discover specs chronologically
pose spec-format <migrate <slug>|--all [--format folder|flat] [--dry-run]|status> [--json]
                                   # inspect and migrate specs to chronological layout
pose path <.pose/ path>... [--absolute]
pose storage status [--compare <commit>] [--json]
pose storage analyze [--limit N] [--cursor TOKEN] [--compare <commit>] [--json]
pose storage cleanup [--select PATH] [--restore] [--dry-run | --apply --expect-plan DIGEST] [--json]
pose storage disposition --findings PATH --choice keep|triage|consolidate [--destination PATH] [--json]
pose storage retention [--profile essential|balanced|audit] [--scope REF] [--json]
pose spec-transfer preview --source <xref> --destination <xref> --map R1=equivalent:R1 [--json]
pose spec-transfer apply --plan <file> --digest <sha256> --authorize-project <id>...
pose spec-transfer resume --operation <id> --project <id> --authorize-project <id>...
pose spec-transfer status --operation <id> [--project <id>]
                                   # explicit, digest-bound authority transfer across projects
pose context [--project-id <id>] [--task <artifact-ref>] [--json]
                                   # path-free selected project, authority and revision
pose new-spec <slug> [--folder|--legacy] [--task <xref>] [--expect-context <digest>]
                                   # reuse canonical authority or create in its explicit project
pose new-spec-qualified <slug> --task <xref> --expect-context <digest>
                                   # qualified creation; old engines reject the distinct verb
pose new-roadmap <slug>            # create a governed roadmap in .pose/project/roadmaps/
pose new-adr "<title>"             # create a dated ADR
pose new-knowledge <type> <slug>   # create handoff/note/decision-log
                                   # (options: --owner @x --ttl-days N --restricted)
# `pose lint-spec <slug> --design-check` projects structured Assumption/Decision
# basis nodes read-only; it is advisory and never changes lifecycle state.

# Deterministic gates
pose check [--strict|--tolerant]   # structural integrity + matrix schema +
                                   # task-map sync + spec graph + schema version
pose validate [--strict|--tolerant] [--stack s] [--module path] [--report] [--json-out f] [--junit f] [--sarif f]
              [--changed-from rev [--changed-to rev] | --carry] [--jobs n] [--explain] [--emit-plan f]
pose lint-spec <slug>|--all [--strict|--tolerant] [--required-only] [--ready-check] [--design-check]
pose knowledge-check [--strict|--tolerant] [--max-overdue N]
pose recurrence-check [--strict|--tolerant] [--window-days N] [--threshold T] [--flap-threshold N] [--include-pass]
pose history-check [--strict|--tolerant]
pose skills-check [--strict|--tolerant]
# For validate use --json-out <file>. Bare --json is refused.
pose public-claims [--strict|--tolerant] [--json]
                                   # public surfaces vs. the released fact:
                                   # stale version, evergreen surface that
                                   # gained one, non-canonical docs host
pose artifact-check --spec <slug> [--from <rev> --to <rev>] [--strict|--tolerant] [--json]
pose surface-check [--spec <slug>] [--results <path>] [--strict|--tolerant] [--json]
pose roadmap-check <slug> [--strict|--tolerant] [--json]
pose docs-check [--json] [--explain <rule>]

# Governed closeout and review
pose followups [--open|--all] [--json] [--owner <alias>] [--overdue] [--similarity N] [--fail-overdue]
pose settings [list|get <key>|set <key> <value> [--apply]|unset <key> [--apply]] [--json]
pose review-plan <scope|xref> [--json] [--explain]
pose review bundle <scope|xref> [--json] [--explain] [--seal [--lead <vendor>[/<model>]]] [--expect-context <digest>]
pose review attest <bundle-id> --reviewer <execution-id> --decision <decision> --evidence <ref>
                   [--criterion <c>] [--tool <t>] [--finding <f>] [--plan-digest <sha>] [--apply]
pose review attest --envelope <project-relative-path> [--apply]
pose review auto-attest <bundle-id|scope-ref> [--reviewer <id>] [--apply]
pose review verify <scope|xref|bundle-id|bundle-path> [--json]
pose review-check <scope|xref> [--json]
pose closeout-check <scope|xref> [--json]
pose review record <scope|xref> --reviewer <execution-id> --decision <decision> --evidence <ref> [--apply] [--expect-context <digest>]
pose close <scope|xref> [--expect-context <digest>]
pose continuous-closeout <start <scope> [--apply]|status [--json]|complete --apply>
pose artifact-backfill --from-git [--apply --confirm-spec-edits]

# Delegated executions
pose delegate review|adjudicate|smoke <scope|bundle-id> [--agent auto|<name>] [--independence vendor|model|session] [--label <name>] [--lead <vendor>] [--reason <text>] [--note-file <path>] [--dry-run] [--json]
pose delegate review --group <name> [--batch-head] <scope>... [--agent auto|<name>] [--reason <text>] [--json]
pose review groups [--json]
pose review self <spec:slug|xref> [--json] | --report [--json]
pose delegate task <prompt-file|-> --agent <name> [--cd <dir>] [--access read|sandboxed|write|full] [--effort <level>] [--detach] [--dry-run] [--json]
pose delegate ls [<run>|<bundle-id>] [--active] [--json]
pose delegate watch [<run>] [-v] [--no-follow]
pose delegate wait <run> [--timeout <d>] [--json]
pose delegate resume <run> [--wait-until-reset[=<max>]] [--dry-run] [--json]
pose delegate handoff <run> --to <agent|auto> [--dry-run] [--json]
pose delegate cancel <run> [--json]
pose delegate agents [--json]
pose runtime serve|start|attach|status|stop|restart [--idle <d>] [--drain <d>] [--json]  # optional per-worktree runtime; opt-in, standalone without it
pose runtime run [--envelope] [--timeout <d>] <review-check|closeout-check|artifact-check|surface-check|roadmap-check> [args...]  # runs the check in the runtime when there is one, else standalone

# Project state and docs governance
pose state [init|refresh [--if-stale]|diff]  # native project-state artifact; no subcommand = validate
pose state --governance [--scope <ref>] [--json]  # live: supported, configured, applicable and effective governance
pose state --attention [--scope <ref>] [--actor <id|role>] [--phase <p>] [--kind <c>] [--json]  # live: what is owed, by whom, restricting which phase
pose docs-init [--profile library|service|cli|monorepo]
pose docs-review <resolve <doc> [--no-change --reason <text>] [--commit <sha>]|request <doc>|--all-stale>
pose docs-sync [--dry-run]

# Discovery and metrics
pose suggest [<type>] [--domain <d>] [--path <p>] [--json]
pose suggest --changes [<range>] [--json]
pose publish [--spec <slug>] [--remote <name>] [--dry-run]
pose fixes start [--name <lane>] | pose fixes commit --spec <slug> -m <message> <path>... | pose fixes publish [--spec <slug>]
pose commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>...
pose stats [workflows|tasks|contexts] [--since-days N] [--json]
pose insights [...]                # alias of stats; includes delegated draft metrics
pose stats governance [--since-days N] [--maturity-days N] [--min-sample N] [--band baseline|elevated|critical|unknown] [--report-type standard|doc-audit|unknown] [--waits] [--rework] [--outcomes] [--json]
pose usage [--since-days N] [--tool NAME] [--surface cli|mcp] [--json]
pose stacks [--path dir] [--json]  # read-only catalog of detected profiles
pose recurrence-effect [--register ...] [--json] [--fail-ineffective]
pose record-deployment --environment <env> --deployment-kind <kind> [...]
pose record-incident --environment <env> [...]
pose dora-metrics [--application <app>] [--environment <env>] [--window-days N] [--json]
pose adoption-metrics [--json]
pose semantic-suggest <query> | pose knowledge-suggest <query>
pose suggest-feedback | pose portfolio-projection | pose reconcile-evidence

# Assessment and extensions
pose assess <discover|integrate|tech-debt|stale|request|snapshot> [--json] [--update-state]
pose activity ls [--spec <slug>] [--since <instant>] [--json]  # local journal of starts, seals, review runs, batch steps and closes; never committed
pose activity flush | pose activity status [--json]  # deliver to the sinks of activity.sinks (token from POSE_ACTIVITY_TOKEN_<NAME>, sent only to the origin in POSE_ACTIVITY_TOKEN_<NAME>_ORIGIN; POSE_ACTIVITY_DELIVERY=off disables)
pose extension <install|list|remove|verify> [...]

# Artifact generation and maintenance
pose index [--verify]              # regenerate indexes as one generation (--verify: read-only check)
pose report --task "..." [--outcome pass|fail|partial|skipped|unknown] [--since <ref>] [--git-stage] [...]
pose amend <slug> [...]            # record an append-only spec amendment
pose next <queue> [--claim --agent <id>] [--json]
pose estimate [project|roadmap:slug|milestone:slug/id] [--calibrate] [--implementers N] [--reviewers N] [--reduce-by N%] [--json]
pose trace-replay <slug> --commit <revision>  # run trusted code only
pose start spec:<slug> [--json|--apply --digest <sha256> [--json]|--status [--json]|--cancel|--recover-lock <owner digest> [--json]]  # atomic start of a draft spec
pose adopt --list | <capability> [--off|--decline|--defer --reason <text>] [--date YYYY-MM-DD] [--apply] | --request <act-id> [--apply]  # decide a capability from the catalog
pose setup [--json] [--no-input]  # what is in force, new and missing; the next step, confirmed one at a time
pose identity add [<principal>] --key <file.pub> [--role <role>] [--apply] | list [--json] | remove <principal> [--fingerprint <fp>] [--apply]  # keys that prove answers
pose action <open|list|show|statement|resolve|cancel|waive|invalidate|fulfil> ...  # open, read and resolve material requests to a person or an external system
pose issuer init <name> | pose issuer pin <name|name:public-key> [--attestations] [--human-authority] [--audience <id>] [--apply] | pose issuer list [--json]
                                   # native issuers that sign review attestations; keys live outside the project
pose migrate v7 --dry-run [--json]  # dry-run the legacy inventory a future major would convert, keep or refuse
pose migrate layout --dry-run [--json] | --apply --plan-digest <digest>  # move .pose/ to the layout by purpose; schema 2, with a barrier file at each layout-1 directory path, stops engines from before layout 2 (`pose update` completes a partial one)
pose migrate evidence --dry-run [--json] | --apply --plan-digest <digest>  # layout 2: move each review record into its bundle's directory in the evidence tree (by kind, scope slug and bundle id); one journal entry per ledger, seals untouched
pose knowledge-housekeeping <list-expired|archive-expired|purge-archived> [--dry-run|--apply]
pose knowledge-usage [--json]
pose reports-housekeeping <list-stale|archive-stale|purge-archived> [--older-than N] [--dry-run|--apply]
pose events-housekeeping <list-expired|purge> [--older-than-days N] [--apply]
pose hooks <install|uninstall|status> [--force]

# Installation, MCP, contributions and telemetry
pose version                       # binary and instance schema versions
pose install <dir> [--locale tag]  # install the embedded POSE without cloning
pose update [--dry-run] [--force] [--no-self] [--locale tag]
                                   # updates the binary, merges POSE.md/AGENTS.md,
                                   # delivers machinery, migrates the schema;
                                   # --force also resets the manuals wholesale
pose import <spec-kit|openspec> <path> [--dry-run]
pose serve-mcp --stdio             # local transport managed by the MCP client
pose serve-mcp                     # HTTP server; set the POSE_* variables first
pose cleanup [--json] [--apply]    # lists what the engine left under TMPDIR (review
                                   # and task runtimes, scratch directories) and
                                   # this repository's dangling worktree registrations;
                                   # --apply removes what no live run uses
pose doctor [--json] [--fix]       # diagnoses the binary, local configuration and
                                   # governance that would fail only downstream;
                                   # proves no live connection — use pose_mcp_context;
                                   # levels: ok, next (a recommended step, such as the
                                   # pre-commit hook or naming action roles — counted
                                   # apart, never a failure), warn, error
pose report-limitation --title "..." --kind limitation|bug|suggestion [--body "..."] [--submit]
                                   # writes local feedback and also stages a draft in contributor mode
pose contribute <enable|disable|status|stage|list|submit|mark-submitted|dismiss> [--target <dir>] [--json]
                                   # obtain separate approvals to stage and to submit
pose telemetry <enable|disable|status>

# Release lifecycle
pose release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw> --version vX.Y.Z
                                   # prepare freezes manifest/notes; record imports
                                   # provider evidence; status projects the state
pose release-notes --version vX.Y.Z  # compatibility alias for the immutable notes
pose changelog-fill [--apply]        # write the changelog fragments done specs owe
pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>  # package-manager manifests of a release
```

### Command reference

- `init` — ensures the minimal required `.pose` directory structure, policy files and indexes. Supports `--wizard` to auto-detect repository stacks and seed the initial validation matrix.
- `check` — validates POSE structural integrity (required paths and references in `AGENTS.md`/`POSE.md`), and that the published index set is whole (an error in strict mode, a warning in tolerant mode, naming `pose index`, when the generation descriptor does not describe its files; a stale index relative to the sources is not reported) **plus** the [`validation-matrix.json`](.pose/governance/validation-matrix.json) schema, [`task-map.json`](.pose/index/task-map.json) sync, the native spec dependency graph and the schema-version gate. It fails in `--strict` and warns where permitted in `--tolerant`.
- `specs` — shows active work by default, including blocked specs. Use `--visibility historical` for terminal specs or `--visibility all` for the complete listing from earlier versions. Without explicit visibility, `--status` infers the view from the requested states (mixed means `all`). Next, `--storage archived` implies historical, then `--recent` or `--since` alone include all states. The tree reader moves no files. Run `pose followups --open` for outstanding work including closed specs. Plain JSON retains the array. Use `--envelope` for selection, coverage and counts. MCP defaults to the complete list. To use the new view, send `discovery_contract=spec-discovery/v2` and verify the same contract in the response. An unknown flag, a missing value, an unparseable, negative or out-of-range `--since` and a non-positive `--recent` exit 2 before anything is listed (spec `pose-cli-mcp-operation-results`); a bare `--recent` means 10. `specs facts <slug>` takes `--json` in any position and refuses anything else. MCP `pose_list_specs` refuses the same values, an unknown argument, an explicit `0` for `recent` or `limit`, an explicit `null` and a `sort` other than `date` or `slug`. With `--json`, an operational failure of `specs`, `specs facts`, `start` or `close --plan` is one operation result with outcome `failed` and a typed cause, exit 1.
- `spec-format` — inspects and migrates specifications to the modern chronological date-prefixed format (`migrate <slug>|--all [--format folder|flat] [--dry-run]`, `status`). Enforces mandatory directory envelope preservation whenever companion artifacts (`amendments.jsonl`) exist.
- `path` — prints where the instance's layout keeps each `.pose/` path, written in either layout's vocabulary, one per line (`--absolute` for absolute paths). Scripts and CI steps read through it instead of spelling one layout.
- `spec-transfer` — explicit cross-project authority transfer. `preview` emits a deterministic digest-bound JSON plan without writing.
Requirement mappings are explicit (`R1=equivalent:R1`, `R2=withdrawn`, `-=pending:R3`); apply requires the same digest plus one `--authorize-project` for every affected repository, and resume verifies the saved plan copies and receipts.
Transfer is refused until both endpoints and every affected project adopt review-policy schema 4 (`qualified_artifact_refs_version: 1`, `spec_authority_transfer_version: 1`).
Current dependency/membership links follow the verified redirect; the MCP tool `pose_spec_transfer_status` reads the journal only within its authorized project. `--mode reconcile-terminal` retires a coordinator spec onto an executor that is already `done` with a terminal closeout in its own project: the executor file is never written (apply only verifies its digest), the map is N:M over every source requirement and may target another spec with `destination_ref`, `withdrawn` needs a `rationale`, and `pending` needs a `rationale` plus an open target spec, recorded in the schema-2 redirect as `open_obligations`; `--map-file` reads the map as JSON.
Engines without this mode refuse schema-2 plans and redirects.
No automatic commits, pushes or policy adoption occur.
Split-section specs without a single `spec.md` are reported as unsupported rather than rewritten.
- `new-spec` — creates a new spec with standard lifecycle frontmatter and 7 engineering sections. By default writes the dated flat file `.pose/project/specs/YYYY-MM-DD-<slug>.md`; `--folder` writes `YYYY-MM-DD-<slug>/spec.md` and `--legacy` writes `<slug>/spec.md`, all under [`.pose/project/specs/`](.pose/project/specs/).
- `new-adr` — creates an ADR with the standard template and a deterministic slug.
- `new-roadmap` — creates a governed roadmap in `.pose/project/roadmaps/` from [`.pose/governance/templates/roadmap.md`](.pose/governance/templates/roadmap.md): flat frontmatter (`status: draft|active|done|abandoned`, `depends_on:` between roadmaps) + milestones as `## Milestone: <id>` sections with flat bullets (`- after:`, `- target_start:`, `- target_due:`, `- specs:`). `check` validates single membership in active roadmaps, milestone/roadmap DAGs, dates and typed-ref resolution; `pose_spec_readiness` resolves those refs for real (milestone satisfied = its specs done; roadmap satisfied = status done). Dates are planning input; actuals derive from events.
- `new-knowledge` — creates an artifact in [`.pose/knowledge/`](.pose/knowledge/) from [`.pose/governance/templates/knowledge.md`](.pose/governance/templates/knowledge.md) with mandatory frontmatter (`type`, `owner`, `sensitivity`, `created_at`, `last_reviewed_at`, `expires_at`). Computes `expires_at` from the TTL (default 30d, max 90d).
- `validate` — runs the declarative matrix in [`validation-matrix.json`](.pose/governance/validation-matrix.json): per-stack checks, per-module overrides, severity (`required`/`optional`) and mode (`strict`/`tolerant`). `--json-out`/`--junit`/`--sarif <path>` (`--json <path>` still works as a deprecated alias of `--json-out <path>`) emit the versioned structured result (schema 1) from one canonical model: stable check IDs (`<module>/<stack>/<name>`), command metadata, timing, severity, distinguishable outcomes (`pass|fail|error|skipped` — infra failures never masquerade as check failures), deterministic skip reasons, bounded captured output and secret redaction (configured env values only; inherited environment never enters the result). Text output stays authoritative; machine formats are additive. POSE-specific semantics survive the JUnit/SARIF projections via documented extensions (classname suffix / `pose/*` properties).
  **Runtime guardrails:** every check runs under a timeout (`timeoutSeconds` per check, `defaults.timeoutSeconds`, safe default 600s) and an output ceiling (`defaults.maxOutputBytes`, default 1 MiB); breaching either terminates the process group and records the explicit state (`limit_state: timeout|output-limit`). Checks marked `isolation: "required"` never run locally — they are skipped with a machine-readable reason and exported by `--emit-plan <file>`: an execution-plan envelope binding project, spec, check plan, matrix digest, git HEAD and an approval slot to be stamped with an expiring execution identity before the Harness may run it.
  **Changed scope:** `--changed-from <rev> [--changed-to <rev>]` selects the minimum safe module set deterministically — modules containing changed files (tracked and untracked), transitive dependents via `dependsOn` edges in [`module-metadata.json`](.pose/governance/module-metadata.json), and policy widening (criticality `high` or `critical` always runs).

Changed names are read NUL-delimited and a rename names both its source and its destination.

Each changed file selects its most specific owning module, every module enclosing that owner (the root module encloses them all), every module beneath it (a gitlink or replaced directory changes what lies under it), and every module whose declared `dependsOn` contains it, lies beneath it or is the root `.`, even after that dependency is deleted.

A file no module owns selects the root module.

Module metadata that does not decode stops the selection (a full run under `--carry`, an error under `--changed-from`).

A change outside every module runs every module that does not declare `"selfContained": true` in its metadata (uncertainty prefers safe execution; the declaration states that the module's checks read only its own directory and its `dependsOn` modules); unselected checks are recorded as skipped with the selection reason and `--explain` prints every decision.

Revisions are confined to a safe grammar; without the flags, full validation is unchanged.

  **Carried checks:** `--carry --json-out <results_path>` refreshes the canonical result instead of rerunning the whole matrix.

It uses the current canonical result as its base when the base is comparable: same schema, mode, matrix digest and `engine_version` (the engine version plus the VCS revision the binary was built from; a build of a modified tree never carries), unfiltered, not cancelled (a signal cancels the whole run, even an all-carried one), recorded `material_clean` (it validated an unchanged working copy of its own head: no tracked or untracked unignored material changed and HEAD did not move while it ran, as its reflog and every submodule's reflog show; mode changes count whatever `core.fileMode` says, and every submodule must hold its recorded commit with no nested submodule, checked both before the plan is read and when the run ends; a spec whose material the engine cannot compute stays unavailable in any clean run and does not refuse the base), with its `git_head` an ancestor of `HEAD`, a clean material working copy now, a case-sensitive filesystem with no case-folded directory on the path to a module or a dependency, no module reached through a symlink or sharing its directory with another module, no tracked symlink whose path or target lies in a module other than the root or in a declared `dependsOn` (or whose target leaves the repository), every submodule's tree included (a submodule that is not checked out or has nested submodules refuses), no declared dependency outside the repository or written as an unclean path or resolving through a symlink (tracked or ignored), only ASCII module and dependency paths, no index entry marked assume-unchanged or skip-worktree, and no check id defined twice, and working module metadata equal to HEAD's.

Changed names are read with every gitlink shown, whatever the Git configuration.

The head is pinned before planning, and a run whose HEAD moved records its material bindings as unavailable.

It runs the modules the changed-scope rules select between the base head and `HEAD`; the canonical result file and the derived administrative records that material bindings ignore (data files that are still regular files in the derived-record directories under `.pose/`: indexes, results, state, assessments and review records; the validation matrix stays material) are not changes.

A module whose checks are not all in the base also runs.

Every other check keeps the base result, its outcome included, and records `carried_from` (the head it ran at, kept through chained carries) and `carried_generated_at`; the delivery index reads that head for the result, so evidence freshness judges the commit a carried check really observed.

A carried failure still fails the run.

Any unmet condition runs everything, and `carry.reason` says why. `carry` records the base, the number of changed files and each selected module's reason, and `counts.carried` the reused checks. `--carry` does not combine with `--module`, `--stack`, `--workspace`, `--root-only`, `--changed-from` or `--changed-to`.

With `--report`, the report lists carried checks under `## Carried Checks`, each with its outcome, the head and time it ran at, never among the executed commands or results; when every check was carried it says no command ran.

  **Checks answered by the slices:** a check that runs the Go tests in slices (any check that is not `go` itself) is given a file in `POSE_VALIDATE_TEST_RECORD` and may list there the tests it ran: the line `pose-validate-test-record 1`, then `shard <k> <n>` for a slice of one package, then the output of `go test -list` with its own selection and packages. A check that is exactly `go test <./packages> -run <pattern> -count=1` (packages of its module named by path, no other flag, no environment of its own, no `GOFLAGS`, no subtest in the pattern) waits for the other checks and is not run when every package it names was run whole by passing checks — all `n` slices of it, or a check that ran it whole — and its pattern selects at least one of their tests: it passes with `derived_from` naming those checks. Otherwise it runs as before. An unreadable record answers nothing.

  **Concurrency:** checks run up to `--jobs <n>` at a time (default: half the cores, bounded by available memory at about 1.5 GiB per check and by 8); results are reported and recorded in matrix order, whatever order they finish in, and the report records `jobs` and `wall_seconds`. `--jobs 1` and `--verbose` run one at a time. A check marked `exclusive: true` runs with nothing else running: earlier checks finish first, so its `when` can depend on them, which a concurrent check's cannot — a check's `when` is read as it starts. The run ends with its wall time beside the sum of its checks and the slowest checks. An interrupt or SIGTERM stops every running check's process group (on Windows, its process) and starts nothing more; those checks are recorded with `limit_state: cancelled`, the run is `fail` and exits 1, and a second signal acts at once. A default `--jobs` follows the cgroup's memory headroom and CPU quota where there is one.

  **Empty Go checks:** a `go test` check that selects tests with `-run` or `-skip` and exits 0 fails with `limit_state: no-tests` when Go's result lines report every package as having run nothing, since Go exits 0 when a pattern selects nothing. A check over several packages passes when any of them reports running tests. The rule reads Go's summary and is no proof that a test ran; only a plain form is judged — packages, then `-run`, `-skip`, `-count`, `-timeout`, `-parallel`, `-cpu`, `-outputdir`, `-v`, `-short`, `-failfast`, `-race`, `-cover`, `-covermode`, `-coverpkg`, `-tags` and `-p` — and any other flag, `-args`, `--`, a positional argument after the packages or quoted `GOFLAGS` leaves a check with Go's own outcome.
  **Evidence classes:** every check declares the `evidenceClass` it produces from one closed vocabulary — `build`, `unit`, `integration`, `e2e`, `reachability`, `a11y`, `design-system`, `contrast`, `visual-regression`, `lint`, `typecheck`, `security-scan`, `contract`, `structure`, `smoke` — the same vocabulary review profiles may demand; a check outside it is refused, and a check with no class contributes nothing when a review collects evidence. `--report` writes a report listing the commands this run executed and its result, and derives the outcome from them.
- `update` — single-command complete update: automatically checks and updates the `pose` binary executable to the latest GitHub release, refreshes scaffolds, rules, workflows and MCP config (`--force`), and migrates the repository instance schema (`.pose/schema-version`). A plain update merges `POSE.md`/`AGENTS.md` (instance-owned sections keep their content; an instance edit a merge cannot keep is saved to `<file>.pose-backup`, and a section that still matches what POSE last wrote is simply replaced), delivers machinery — backing up only files the instance edited since POSE delivered them, as recorded by digest in `.pose/knowledge/state/machinery-manifest.json` — and seeds absent instance config; `--force` additionally reruns `install` over the instance, which resets the manuals wholesale. Use `--dry-run` to preview or `--no-self` to skip the binary self-update. A run that delivered its files but finds the instance's own state invalid reports that through the final gate and does not roll back. Downgrade is always refused.
- `index` — generates `repo-map.json`, `services.json`, `packages.json`, `spec-graph.json` and `roadmaps.json` (the specs' `depends_on`/`priority` graph, cached for pose-mcp) in `.pose/index/`, including per-module operational metadata from [`module-metadata.json`](.pose/governance/module-metadata.json).
- `report` — generates a versionable report in `.pose/knowledge/reports/` with execution metadata, minimal per-task history (`.pose/knowledge/reports/history/`) and stable-field diffs.
- `knowledge-check` — double gate: (1) validates each artifact's frontmatter in [`.pose/knowledge/`](.pose/knowledge/) against the rule (`type`, `sensitivity`, `expires_at`, TTL ≤ 90d), and (2) counts the overdue backlog against `--max-overdue`. In `--strict` both gates exit 1.
- `recurrence-check` — scans [`history JSONL`](.pose/knowledge/reports/) for `task_slug`s with `≥ --threshold` occurrences in `--window-days` (default 3 in 14d). Ignores `outcome=pass` by default (problematic recurrence is repeated failure), but a `pass` settles the earlier failures of its own `stable_hash` cluster: only failures after a cluster's latest `pass`, or with no `pass` in the window, count, and a pass of another `stable_hash` settles nothing. Settled clusters are not flagged and are listed as `resolved` findings with `recurrence.resolved_clusters`; `--include-pass` counts every record as before. A task whose consecutive runs switch between passing and not passing at least `--flap-threshold` times in the window (default 4) is reported as a `flapping` warning with `recurrence.flapping_keys` (spec `pose-recurrence-flapping-signal`); it never changes the exit code, because an unstable outcome is a signal to investigate, not a recurrence. When flagged, points to [`recurrence-escalation.md`](.pose/governance/workflows/recurrence-escalation.md).
- `recurrence-effect` — closes the feedback edge: `--register` ties an escalation to its intervention (`rule:|workflow:|spec:<name>`) and observation window in append-only `interventions.jsonl`; the report compares recurrence rate (and optional `pose report --duration-seconds/--cost-usd` telemetry) before/after per intervention with data-quality warnings (sparse sample, incomplete window). `INEFFECTIVE` verdicts demand a governed follow-up; `--fail-ineffective` makes that blocking by policy. Aggregation is by task/context only — never individuals.
- `extension install|list|remove|verify` — signed extension lifecycle (spec pose-extension-catalog-lifecycle): a package is a directory with `extension.json` (id, version, kind: `skill|workflow|rule|import-adapter`, `pose_schema_range`, `files`, `permissions`, optional `conflicts_with`, `provenance`) plus `files/<repo-relative-target>` for every declared path.
Targets are confined to `.agents/skills/`, `.pose/governance/workflows/`, `.pose/governance/rules/`, `.pose/governance/templates/` and must fall inside the package's own declared `permissions`.
Extensions are **data only** — the lifecycle never executes anything from a package. `install`/`remove` are dry-runnable (`--dry-run`), require explicit consent (`--yes`) and are transactional: any mid-transaction failure rolls back every file already written.
A conflicting target (owned by another extension, or an existing untracked file) blocks the operation unless `--force`; a locally modified managed file blocks `remove` unless `--force` (user modifications are preserved by default).
Unsigned packages are rejected unless `--allow-unsigned` is passed explicitly; signature verification runs `cosign verify-blob` against the identity the package's own `provenance.signer`/`provenance.issuer` declare.
Installed extensions are recorded in `.pose/governance/extensions.lock.json` (id, version, per-file digest, provenance, signature status) — read-only over MCP via `pose_extension_list`; `install`/`remove` stay CLI-only by design (POSE never exposes general-purpose write tools over MCP).
A `revoked: true` manifest is always rejected.
- `skills-check` — Agent Skills conformance gate (spec pose-agent-skills-conformance): every `.agents/skills/<slug>/SKILL.md` must declare `name` (matching its directory), `description`, `when_to_use` plus POSE's additive compatibility metadata `pose_schema_range` (`"min-max"` against `.pose/schema-version`), `clients` and `capabilities` (comma-separated). Every relative markdown link must resolve inside the repository (no path escape); content is scanned offline for unsafe instructions (`curl | sh`-style, `--no-verify`, disabled TLS verification) and secret-shaped strings (defense in depth, not a replacement for the dedicated secret-scanning gate). Declaring the `claude-code` client requires a real `.claude/skills` symlink in `scaffold.ClaudeSkillLinks`. `--strict`/`--tolerant` mirror `check`.
- `lint-spec` — verifies each `spec.md` section has real content, not placeholders. **`--ready-check`** applies the **Definition of Ready** (ENTRY gate): Intent/Requirements/Technical Plan filled, acceptance criteria with stable IDs (`- R<N>:`) and syntactically valid `depends_on` — without requiring Validation/Final Report.
The Definition of Ready is opt-in: it applies to specs created on or after `adopted_at` in `.pose/governance/policy/dor.json` (shipped empty), and `task_type` in the spec's frontmatter selects which sections it requires; once adopted, `check` applies it on the `→ in-progress` transition.
Use `--all` to audit every spec; `--required-only` skips the optional `Decisions` section. **Lifecycle gate:** `status: done` requires `completed_at` and a valid disposition on every follow-up; for `spawned`/`covered`/`duplicate` the target must be an **existing** spec (and not itself).
A target in another project is written qualified, `[covered: xref:<project>/spec:<slug>]`: when that project is bound (`POSE_PROJECT_ROOTS`) the spec must exist there, and when it is not bound the target is accepted, because the other repository being absent is not evidence the spec is missing.
In any status it warns when an open follow-up's ownership is written outside the trailing `(owner:@alias crit:low|medium|high review:YYYY-MM-DD)` group, and it reads a wrapped follow-up bullet as one item, like `followups`.
- `followups` — aggregates all specs' follow-ups, derives the live (`--open`) or full (`--all`) backlog, projects ownership (`--owner <alias>`) and expired reviews (`--overdue`), and proposes near-duplicate candidates by deterministic lexical similarity (token Jaccard + `SequenceMatcher`, stdlib only; threshold via `--similarity 0..100`, default 60).
Exit 0 by default, no network; `--fail-overdue` turns expired reviews into a blocking, risk-based policy gate.
The candidates are mechanical hints — the **semantic judgement** and the **confirmation of reuse** live in the agent layer (skill `pose-spec-closeout`), never in this script.
Source coverage (spec `pose-source-coverage-integrity`): the read reports what it could not see. `--json` carries `coverage_complete` and `coverage` (each loss names the artifact, the kind, and the spec it belongs to when the file name or a readable header shows it), the human output prints `coverage=INCOMPLETE` and each unread file, and `--fail-overdue` fails instead of certifying "none overdue" over an incomplete read.
The backlog, `--candidates`, the project state and `pose state --attention` count one unresolved set: an explicit `[open]` and a bullet with no disposition (Attention projects the latter as `followup-undisposed`).
The same applies to `pose assess tech-debt`, whose report states the files scanned, the ones it could not read (incomplete) and the ones it leaves out on purpose (over the size limit, binary, generated), and finds a marker after a very long line; and to the review history: `pose review-check` and `pose review verify` do not take the latest readable attempt or attestation as the current one while an unreadable record that may be later exists, and `pose review record` refuses to choose the attempt it supersedes from a history with a hole.

Use `pose assess tech-debt --no-persist --json` to obtain a v2 occurrence ID.
In an in-progress spec, put a top-level list directly under
`### Debt commitments` with one `- covers: <id>` line per unique occurrence.
Replace the placeholder with the complete case-sensitive ID. This records
a commitment only. Check `candidate_refs`, `limitation` and `legacy_id` before
reconciling ambiguous markers or old references.

To track a specific follow-up across edits, write
`- [open] @id(cache-cleanup) Remove the cache`. Keys use 1–64 lowercase ASCII
letters, digits or hyphens and start with a letter or digit. Keep the spec
slug and key through layout changes. On rename, use
`- [open] @id(cleanup) @from(spec:old-work#cache-cleanup) Remove the cache`
only for the same intention. Check `alias` and `identity_limit` in
`pose followups --json`. See the [identity decision](https://github.com/oseiaspereira88/pose/blob/b080b4a4594a4510bc05b0f73fba2ed52917e12b/.pose/project/adr/2026-12-27-residual-identity.md).

Follow-up metadata v2 accepts one trailing group such as
`(owner:@core crit:high review:2028-02-29 by:@author)`. The owner is an
opaque ASCII alias beginning with @ or the explicit value `unowned`.
Criticality is low, medium or high. The optional by field records attribution.
The review day is an inclusive UTC triage date. No implementation deadline
is implied. Invalid groups retain a diagnostic and confer no ownership or
valid review date. A missing group leaves the review unknown.

`pose followups --json` keeps routing candidates separate from open counts.
For spawned, covered and duplicate routes it follows at most 16 specs through
the successor's supersedes field. A conflict, cycle, missing source or
abandoned destination calls for reconciliation. A successor does not inherit
the original commitment. To document a direct match in a completed target,
include `### Follow-up evidence` followed by a top-level list with entries like
`- addresses: spec:origin#cache TestCache`. The projection checks the exact
tracked key and the presence of a test declaration. Human judgment is still
needed to assess relevance and results. Queries never change dispositions.


**Preview residual triage**

Run `pose followups --triage <result.json> --json` or pass the same
filename as `triage` to `pose_get_followups`. Supply one JSON filename
from the selected instance's results directory, up to 8 MiB. Omit other
filters. Use snapshot schema 1 with a full `baseline_commit`, an
`inventory.open` count and a `triage` array. Give each row a unique positive
`snapshot_number`, a `spec`, matching `source_ref` such as `spec:work`,
the original `text` and `raw_disposition`. Include the original ownership
fields and qualified `tracked_id` when known.

Compare `historical` with `current` by occurrence ID. Inspect
`current_coverage` and the original sources for losses. The current list
includes all recorded spec dispositions. Its open count excludes synthetic
reminders. A text candidate needs manual confirmation. An unobserved item
can have been reworded. Verify the declared baseline independently.
This preview preserves dispositions, evaluates no authorization and
cannot accept risk. See the [preview decision](https://github.com/oseiaspereira88/pose/blob/b080b4a4594a4510bc05b0f73fba2ed52917e12b/.pose/project/adr/2026-12-27-residual-triage-preview.md).

**Residual work dimensions**

Keep triage dates separate from delivery scope. Declare the basis of a
classification in the owning spec, before the Final Report. Use one
top-level block per tracked follow-up or covered marker.

```pose-residual
subject=spec:work#cache
nature=technical-debt
decision=Keep a local cache
cost=Memory grows with tenant count
trigger=Measure at 100 tenants
implementer=@runtime
urgency=next capacity review
release=v2
consumer=mobile
```

Use an exact tracked key or verified former key. For a marker, use its
full v2 ID and an explicit debt commitment in the same spec. Use the
following fields for the declared nature.

| Nature | Required fields |
|---|---|
| technical-debt | decision, cost, trigger |
| defect | expected, observed, reproduction |
| incomplete-commitment | requirement, portion |
| evidence-gap | criterion, missing |
| adoption-operation | consumer, action, implementer |
| optional-improvement | value, trigger |

Link scope with `requirement=spec:work#R1` and `portion=retry on timeout`.
Quote a contiguous sequence of words from the first line of a unique,
outstanding requirement in an in-progress spec. Link a release
only together with the affected consumer. Keep the implementation owner
separate from the triage owner. Read the optional versioned `dimensions`
object in follow-ups, obligation observations and technical debt items.
Treat the basis as an author's declaration. Check the original evidence
before deciding adequacy. A missing basis yields `unknown`.

Use `attention.residual_groups` for obligation IDs by nature and tracked
intention. Open follow-ups, routing candidates, findings and marker counts
have different units. Inspect the original effects and coverage before
acting. See the [decision](https://github.com/oseiaspereira88/pose/blob/b080b4a4594a4510bc05b0f73fba2ed52917e12b/.pose/project/adr/2026-12-27-residual-dimensions.md).

The obligation report marks a producer `incomplete` when it lost an element (an obligation refused by validation, a spec or review record it could not read).
- `review-plan` / `review-check` / `closeout-check` — resolve a deterministic component-aware plan from governed metadata, typed overlays and a closed native-tool catalog, then validate immutable attempts against both scope and plan digests. Opt in explicitly with review-policy schema v2, `component_aware: true` and `component_aware_adopted_at`; preview the migration read-only with `pose review-plan <scope> --explain` before committing the policy. Completed attempts older than that component adoption date remain auditable, while open scopes require the new plan. `pose review record` is dry-run by default, accepts `--plan-digest` to reject drift and appends with `--apply`; recommended tools are never executed implicitly. Hierarchical closeout rolls approvals through `spec:`, `milestone:` and `roadmap:` scopes. Read-only MCP: `pose_review_plan`, `pose_closeout_state`. The JSON of `closeout-check` and `pose_closeout_state` types its blockers in `diagnostics` (code, domain, refs, satisfaction condition; text blockers the engine cannot type yet are carried as `opaque`) and its next action in `next_step`; readiness `waiting_on` entries carry a `code`, and auto-attest pendencies a `code`, `source` and `condition` (spec `pose-typed-producer-diagnostics`). The prose fields stay for people; consumers read the codes.
- `review bundle` / `review attest` / `review auto-attest` / `review verify` / `review record` — opt-in fixed-point review (`review_bundles: true` plus an adoption date).
Evaluation is a DAG, and each stage names the one before it: the implementation subject carries an `implementation_digest` over its classified content alone — not over change-set ids or refs, so a squash or rebase of the same content keeps its identity — and an observer of the implementation anchors there rather than on the bundle that will contain it.
Sealed evidence records `subject_observation` as `observed`, `carried-forward` or `unknown`; a result naming no commit is unknown, never current.
A change set's range observation reports how many commits `base..head` spans against how many it attributes, because paths resolved from trailers are attributed while the range between them is only provenance; it sits outside the sealed payload, so an unrelated commit never stales a review of content that did not move.
A criterion is `mechanical` when it names evidence classes a registered check emits, and `judgment` otherwise: `auto-attest` answers the first kind from the sealed evidence and reports the second as pending, refusing `--apply` until a reviewer records a conclusion for each.
A profile may declare `kind` explicitly to ask for judgment on a criterion a check also covers; it may not declare `mechanical` on one naming no evidence class.
A component-scoped tool whose component the validation matrix declares runs no check (`replaceDefaultChecks` with an empty list) is planned with `producer_coverage: none` and may be disposed `not-used` with a reason, because nothing in the repository can emit what it asks for; everywhere else a required tool must still pass.
Preparation hashes the semantic Intent, Requirements, Technical Plan and Decisions, attributed patch/tree content, consumed plan inputs, validation identities and child bundles.
Tasks, execution logs, Final Report, lifecycle metadata, attestations and derived state remain outside the review digest but retain their own gates. `--seal` persists immutable JSON in the review-bundles directory under an `rvb-` identity; attestations are separate append-only JSON in review-attestations under an `rva-` identity. `auto-attest` extracts matching evidence from validation results and resolves tool dispositions deterministically.
Semantic or source changes create a superseding bundle and typed delta; derived closeout changes do not cause rereview.
Local review stays offline.
Conductor may return an optional Ed25519 envelope only when its issuer/public-key pin is trusted by policy.
Human plan output groups repeated path warnings and separates active required, recommended and completion-deferred tools; JSON retains full provenance.
Sealing also records the governance contracts in force (`component-aware`, `review-bundles`, `evidence-vocabulary`) and the gates that decide the bundle (reservations, accepted-risk severities, criterion reuse); verification reads them from the bundle, and only `require_signed_attestations` is read live.
Sealing warns about evidence produced against a commit other than the approved head.
When the tree at the sealing head differs from the subject head's only in derived records (review records, indexes, results, state and assessments; never a link, a gitlink, whatever `.gitmodules` says, or authored governance such as a review profile, the component map or the module metadata), the bundle records that commit as `checkout_head`, outside its digest; a delegated run makes its sealed checkout there and records it as `sealed_commit`, and the dispatch checks the head again before using it.
An engine that predates the field refuses such a bundle.
Sealing also records the implementation identity: principal, vendor, model, a digest of the sealing session's reference (never the reference) and whether it was `detected` from the session's agent markers or `declared` with `--seal --lead <vendor>[/<model>]`.
The model comes from `--lead` or `routing.lead_models` and is `unknown` otherwise, which never establishes a model difference; markers of two vendors leave the vendor `unknown`.
Resealing content a sealed bundle already holds returns that bundle with the identity it recorded, so a reviewer closing out never becomes the implementation; only a `--lead` naming another identity than the governing bundle's seals anew, and that seal names the bundle it replaces, so it governs whatever the seal instants say; a run compared with a replaced identity stops governing.
The identity is sealed but is not content: a sealed bundle matches a preparation that differs from it only by the identity.
An attestation's `passed` criterion must cite evidence the bundle contains, of a class the criterion accepts (any one of its `evidence_classes`), from the component it is about — evidence from a directory inside a component does not answer for the component. `--criterion ID|disposition|evidence|rationale` records `passed`, `not-applicable` (rationale required) or `finding` (names a recorded finding); `--finding ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]` needs a severity and an action, `accepted-risk` or `wont-fix` needs a sealed accepted severity, an owner, a rationale and a review date, and `within-limit` needs the id of a sealed accepted limit as `limit` and a rationale.
Read-only MCP: `pose_review_bundle`. `pose_review_prepare` (read-only) returns the auto-attest draft and its pending judgment criteria; `pose_review_attest` (spec `pose-mcp-review-attest-signed-only`, `governance-write`) records an attestation over MCP only inside a trusted issuer's envelope, the proof `--envelope` verifies; its preview completes a draft for a sealed bundle (bundle digest, attested time, id and, when it names `confirmed_by`, the confirmation digest) and returns the exact bytes to sign.
A human confirmation is disclosed as verified only when the signed authority claim names that human.
  **Raw history:** every history reader of structural review and of the delivery graph ignores replace refs and grafts; a repository with either gets other review inputs than before, so rerun `pose index` and reseal. A trailer change set that starts at the repository's first commit resolves against the empty tree.
  **Removal witnesses:** a review subject path a later spec removed reads as that removal only while Git still shows it: the deleting commit on `HEAD`, read raw, with no later commit touching the path, in a clone that is not shallow. Otherwise preparation refuses and asks for `pose index`. A generation binds the change sets of `.pose/knowledge/reports/history` as `recorded-change-sets`, so one published earlier reads as unbound until the next `pose index`.
  **Children:** a milestone of one local member has no review of its own and stands on that spec's closed approval, and a roadmap may declare `unreviewed_milestones` for milestones whose members are all terminal, sealed by its own review. Otherwise a milestone or roadmap's approval stands only while the review of each child does: a child rejected, stale, with lost attestation history, or not closed under a done parent stops the parent verifying approved, in `review verify`, `review-check` and closeout, and the parent recovers with its child, with no reseal. Selection follows replacement lineage: a replacement of the same content comes before what it replaces whatever the seal times say, a `replaces` naming other content counts for nothing, and a replaced bundle's approval is not retained.
  **Closeout review policy (schema 5):** an instance that adopts `pose adopt closeout-review-policy` decides with `milestone_review_required` and `roadmap_review_required` (`never`, `when-justified`, `always`) whether the close of a milestone or a roadmap owes its own review. `when-justified` requires it for a milestone with more than two distinct specs, and for a roadmap with more than one distinct spec and at least one ADR association (`adrs: [adr:<file>.md]` on the roadmap, `roadmaps: [roadmap:<slug>]` on the ADR, or a local Markdown link either way, read as CommonMark reads it). `always` requires it even for a one-member milestone, and neither the singleton inheritance nor `unreviewed_milestones` weakens it.

Member reviews stay required; a review recorded on the scope anyway is verified as before and its rejection stands; a member or association that cannot be resolved never grants an exemption.

A milestone that closes without its own review keeps its exit gate: the gate is carried into the review plan of its only member, or of its last member (the one sealed once every other member is terminal), and the close is blocked until an approved member review judged the gate as it reads now, or the milestone is reviewed itself.

A member a transfer moved counts at its destination, and a milestone or roadmap named by `after:`, `consumes:` or a spec's `depends_on` satisfies the edge, and makes a dependent spec ready, only once closed under its project's adopted policy, not by its members' status; a done roadmap closed by its receipt keeps its milestones reachable again if their closure stops verifying.

Under the adopted policy `pose close milestone:<roadmap>/<id>` and `pose close roadmap:<slug>` stay explicit in every mode and publish a receipt (`review-closeouts/<milestone|roadmap>/…json` inside `.pose/`) with `review: required|not-required`, the key, the value, `closeout-review@1` and the reason (`members=1, threshold>2`); the scope is terminal only with it.

New instances adopt `never`/`never`; an existing policy keeps the legacy rule until it adopts, `pose setup` shows both, `pose doctor` lists open scopes that owe a review, and roadmaps closed before adoption are verified by the contract they were sealed under.

An approval of an in-progress spec is carried over when, since its bundle, only commits with another spec's trailer changed its paths and its attribution, scope projection, plan, change sets and base are unchanged: `review verify` reports `ready-to-close` with a warning that the approval was carried, and the approving run's proof still counts; a commit of the spec itself, or one without another spec's trailer, on a path attributed to it sends it back to review, unless the content is again exactly what a sealed approved bundle covers (a change undone, for example): that bundle is the approval of the current content, not a carry-over (spec `pose-review-approval-carries-over-other-scopes-changes`, D3).
- `close` — applies a review-gated lifecycle transition to complete a spec, milestone, or roadmap.
The transition is published only over the bytes its gates judged, under the spec's lifecycle lock that start and transfer also take (spec `pose-writer-coordination-and-atomic-publication`): an edit made while the gates ran is a `publish-conflict` that keeps the edit, the authorization is judged again inside the lock, and a start or transfer holding the spec refuses the close with the lock's owner (`start-in-progress` or `spec-lifecycle-in-progress`).
Git state (spec `pose-git-and-dispatch-snapshot-integrity`): a `git status`, HEAD or tree that cannot be read is unknown, not clean — the close plan blocks on it rather than sealing evidence over a working tree it could not see (a directory with no repository at all is a different fact and keeps its behaviour); the governed snapshot, the review-bundle path check and the obligation snapshot report an unreadable status as unknown too. `review dispatch` compares the review worktree with the sealed commit's own tree before and after the run, so `assume-unchanged`, `skip-worktree`, a replaced type or a link cannot hide an edit; native derived regeneration requires exact producer outputs that remain regular files; adapter output belongs on stdout or the external output path, and directory names grant no permission to modify the review worktree, and a run that finishes after its bundle was superseded or its policy changed is recorded `stale`, history and not the scope's current fulfilment.
- `continuous-closeout` — persists and projects continuous closeout terminal state for rapid-iteration workflows. `status --json` writes one operation result whose `data` holds `active` and `terminal`; the exit stays 1 while an active scope is not terminal.
- **Output channels** — the result (verdict, findings, data) goes to stdout and progress (steps, usage, the command's own failures) to stderr, so `pose x --json | jq` is safe and `2>/dev/null` never hides a finding. `--json` prints one document whose finding `severity` is the untranslated anchor; `--quiet` prints the verdict alone; `pose validate --verbose` streams a check's output instead of capturing it. Colour, symbols and the spinner exist only on a terminal, resolved per stream, and honour `--color`, `POSE_COLOR`, `NO_COLOR` and `TERM`; `COLUMNS` sets the wrap width and `POSE_LOCALE` (`en` or `pt-BR`) the language of every message POSE composes. Exit codes: 0 pass, 1 gate failure, 2 usage error.
- `artifact-check` — parses exact `### Artifacts` actions, resolves an explicit base/head range or `POSE-Spec: <slug>` commit trailers with safe structured Git arguments, and reports resolvability, existence, action mismatch, undeclared and orphan findings.
A claim on a changelog fragment that `pose release prepare` archived resolves through the release manifest, which records the fragment's spec and digest; prepare never edits a spec.
A file a later spec removes needs no longer exist for the earlier specs that declare it `created` or `modified`: their claim is satisfied — an edge `removed-by` in `delivery-integrity.json` — when the later spec declares `removed:` for the path, its attributed change sets contain a commit that deleted it (a rename is not a deletion), and every change the earlier spec made to the path — a merge, a root creation, a type change or a deletion included — is a Git ancestor of that commit; a change after the removal, a removal its spec never performed, a change set naming something other than an immutable commit, or history Git cannot read — a shallow clone included; replace refs and grafts are ignored — keeps the existence finding, and the finding says why.
Commits modifying artifacts declared by a spec must carry a `POSE-Spec: <slug>` trailer in their commit message for `artifact-check` and `pose close` to attribute the changes. `pose report --change-from/--change-to` persists immutable change-set evidence; `pose index` projects claims, observations, reverse provenance and findings into `delivery-integrity.json`.
The seven files `pose index` writes are one generation (spec `pose-index-generation-integrity`): their bytes are written under `generations/<id>/` in the indexes directory, the legacy names are published from the same bytes, and the descriptor `generation.json` there — SHA-256 of each file plus the digests of the inputs they were computed from — is published last and is the commit.
A reader fixes the generation the descriptor names and checks each file against it: a set that does not verify (a file missing, replaced, from another generation, or a descriptor it cannot read) is `unavailable`, with the reason, never an empty or mixed result; a repository that never ran `pose index` since this contract keeps working and is reported `legacy-unversioned`, with no claim of coherence.
A generated index edited by hand has no effect while the generation's copy exists (readers read the generation), and in a clone without the copy it makes the set unavailable; either way `pose index --verify` names the file. `pose index --verify` reads without writing and exits 1 unless the set is current, the legacy names are those of the generation and its inputs (specs, roadmaps, policy, module metadata, validation matrix) still hold.
A failed publication leaves the previous generation in force and a retry converges on the same identity; publishers hold a generation lock in the indexes directory (it never waits: a second `pose index` is refused with `index-generation-busy` and writes nothing, and a lock whose holder is proven dead is recovered), the first publication of a repository is marked pending so one that did not commit reads as `unavailable` and not as a mixture of two runs, an operation that reads several indexes (the review plan) fixes one generation for all of them, and a commit whose durability could not be confirmed is reported as committed; retention keeps the current generation and the newest others up to three, never anything younger than ten minutes, and a retention failure is a warning, not a failed publication.
Limits: Git history is read by the delivery graph but not pinned by the descriptor, and a clone without the git-ignored `generations/` directory verifies the legacy names against the descriptor.
MCP: `pose_delivery_integrity`.
- `artifact-backfill` — proposes explicit historical provenance from Git history (`--from-git`) and requires `--confirm-spec-edits` before applying unambiguous proposals to spec artifact claims.
- `surface-check` / `roadmap-check` — extend the same graph with typed `delivers` refs, production entrypoints, closed validation `evidenceClass` values and provenance-bound structured results. Surface profiles require reachability plus integration/e2e; composed capabilities require integration. Roadmap criteria may reference only registered delivery refs, checks or confined manual-review reports—raw commands are rejected. MCP: `pose_surface_assurance`.
- `state` (spec `pose-project-state-artifact`) — native project-state artifact: answers "what is the current state of this project?" in one read instead of scanning specs/roadmaps/follow-ups/capabilities/knowledge/reports every session. `curated` sections (executive summary, current direction — human prose, preserved verbatim) and `derived` sections (specs & roadmaps, follow-ups, capabilities, decisions & knowledge, validation & evidence, architecture — counts and typed pointers, never copied content). `init` scaffolds; `refresh` recomputes derived sections while preserving curated ones, stamping `generated_at`/`baseline_commit`, and publishes only over the state it read, so a curated edit made while it renders is a `publish-conflict`, never overwritten; a refresh that published the state and could not append its history says so (`state.published=`, refresh log `result: partial`), and the next refresh appends its own entry, while `pose state` reports it as `history-not-appended` (spec `pose-writer-coordination-and-atomic-publication`); `--if-stale` only redoes the work when the artifact is already `stale` (cheap to run on every CI build).
With no subcommand, validates schema, staleness (age/commits since the last refresh, configurable policy), **per-section hash** — a hand-edited derived section fails nominally (`[TAMPERED]`) — and `refresh_pending` (see below). `diff` compares the last two refreshes.
MCP equivalent: `pose_project_state` (`section` param fetches just one).
Additive: a project without the artifact generated yet stays valid everywhere.
The Architecture section reports `unavailable` in this version — no local GraphForge export producer exists yet.
- `state --governance [--scope <ref>] [--json]` (spec `pose-effective-governance-projection`) — live, read-only projection of what governance is in force here: for each registry contract, optional capability (atomic start, contract nodes, causality closeout, qualified references, spec transfer, criterion reuse, signed attestations, verified identity) and gate (Definition of Ready, delivery integrity), whether it is `supported`, `configured`, `applicable` and `effective`, with reason codes such as `not-adopted`, `no-readiness-cutoff`, `legacy-cutoff:<date>` or `identity-assurance-declared`. `--scope` compares the scope's newest sealed bundle — the contracts it stamped — with what the policy seals today. It reads the same functions the gates call and writes nothing. `pose_project_state` carries the same projection as `effective_governance` (optional `governance_scope`).
- `state --attention` (specs `pose-obligation-projection`, `pose-state-attention`) — live, read-only answer to "what is still owed, by whom, restricting which phase?".
Obligations are projected from the subsystems that own them — readiness (unmet `depends_on`, Definition of Ready, unexplained `blocked`), closeout and review of in-progress specs (an unapproved review, each judgment criterion a sealed bundle still owes, text blockers carried as `legacy-opaque`), start reconciliation when atomic start is adopted, and open follow-ups as advisory residual debt — never stored a second time.
Project-level sources are projected too (spec `pose-attention-projects-every-source`), originating on `xref:<project>/project:<project>`: an open docs review mark (owed by the doc's owner until `pose docs-review resolve`), a capability mechanism with a stale trigger, a release newer than the newest verified one that is not yet verified, and an accepted-risk or follow-up finding past its review date in the latest legacy review record.
Free-form investigation notes carry no state and are not a source.
The render shows coverage first: a producer that failed, or action requests until adopted, makes the answer `INCOMPLETE`, so an empty group never reads as nothing owed, and a fresh install, once committed, reads `complete`.
Then what needs `--actor` (or any person or role), then what restricts each phase (`start`, `execution`, `review`, `closeout`, `release`), then residual debt. `--json` returns the report — stable `obl-` ids, qualified refs, reason codes, conditions, recipients, effects, satisfaction, knowledge, waiting, a snapshot of revision/dirty tree/policy/contract/index digests, per-producer coverage — plus the `attention` grouping.
MCP: `pose_obligations` returns the same ids from the same function.
Attention is not a gate.
- Governance read views (spec `pose-governance-read-view-generation`) — inspect `snapshot.read_view` in `state --attention --json` and `pose_obligations`: its own `schema_version: 1`, observed-input ID, engine/parser versions and root bindings describe one operation. The enclosing report stays at schema version 1. Review and closeout JSON expose the same contract in `read_view`. The ID binds consumed bytes, directory observations, errors and absences; revision, dirty state, size and mtime alone do not prove equivalence. `current` describes the final audit instant only. Coherence, producer coverage and freshness are separate: `unknown` or incomplete coverage must never be read as nothing owed or as write authorization. A historical report without this binding remains readable and proves no current authorization.
  Reads retain at most 150,000 observations including retained directory entries, 512 MiB of retained input bytes, 8 GiB of streamed bytes (a Git object read whose bytes are only hashed is streamed, keeping its digest) and 48 MiB of metadata. A detected interleaving discards that attempt and retries the whole read once; another change leaves the affected coverage incomplete and freshness `unknown`. Unsupported readers and unbound federated inputs remain unknown. Participating writers acquire authorized root guards before reevaluation and hold them through publication; destination CAS and index descriptor checks remain in force. Writers outside that protocol, including an external change restored before audit, are outside this exclusion guarantee. No watcher, daemon or cross-operation cache is introduced.
  The global review-closeout check composes an audited selection/catalogue coordinator with independently bounded scope operations. A scope and its recursive children use one closure; workers share only the explicitly bound immutable catalogue. At most 16 scope closures are live, further limited by `POSE_CHECK_WORKERS` or the core count. Scope findings are buffered until their audits and the coordinator audit finish. This proves coherent selection and individually audited results, not a simultaneous snapshot across every completed scope; one exhausted scope cannot consume its sibling's capture budget, and any unresolved loss still fails the global gate.
- `action <open|list|show|resolve|cancel|waive|invalidate>` (specs `pose-action-requests`, `pose-action-request-resolution`) — material requests to a person or an external system that no other source records: a decision, an approval, an input, an external operation or an acceptance, with its question, options and consequences, recommendation, recipient (principal, role or `unassigned`), qualified targets (`requirement:R4` inside the origin spec, or `xref:…`), per-phase effects (`--effect closeout:block` lets implementation continue) and an optional subject (`--subject requirement:R4` or `path:<file>`) whose change invalidates an answer recorded for the old content.
Open one only when a different answer would materially change execution, scope, authority, risk acceptance, closeout or publication and no authorization already given covers it.
Each request is an append-only journal under `.pose/execution/actions/`, read whole: a line with a second value, a duplicate field (keys differing only in case included), an unknown event type, another schema, a sequence gap, an empty line or no terminator is never part of a view; `action show|list` and MCP locate it (line, byte offset, length, SHA-256) as an `interrupted-tail`, with a truncation proposal for a person to review, or as `corrupt`, to restore from version control — the engine repairs nothing (spec `pose-journal-checkpoint-and-lock-recovery`); `open` is a preview until `--apply`.
Targets are qualified with the current project id; when it is derived from the directory name (no `.pose/project.json`, `POSE_DEFAULT_PROJECT_ID` or `POSE_PROJECT_ROOTS` binding), `open --apply` says so (on stderr with `--json`), because a checkout under another name would record another project, and the obligation snapshot lists the same limitation.
A resolution names the `--request-digest` it answers and the `--expected-revision` it read, carries an `--idempotency-key` (a retry is a no-op, the same key with other content is refused, a second answer against the same revision is refused) and comes from an actor holding the recipient role in `.pose/governance/policy/actions.json` (`{"schema_version":1,"roles":{"maintainer":["human:<name>"]},"identity_assurance":"declared|verified"}`); under `verified` it needs `--claim <file>` with an Ed25519 claim from an issuer pinned in the review policy, bound to project, audience, request digest, principal and answer (a human principal also needs `human_authority_issuers`).
Answered is not satisfied: a declined approval, a rejected acceptance or a failed external operation leaves the condition unmet.
The requester may cancel its own question; a waiver needs the recipient authority and a reason.
Open requests are projected as `actor-action` obligations in `state --attention` and `pose_obligations`; MCP opens requests with `pose_action_open` (risk class `governance-write`, a preview unless `apply` is true) and reads them with `pose_action_requests`; `pose_action_resolve` (spec `pose-mcp-action-resolve-signed-only`, `governance-write`) records an answer only with the principal's proof — a signature by a key registered to it, or a trusted issuer's claim — and refuses a declared answer under any assurance; its preview returns the statement to sign and the `ssh-keygen` command.
- Action destination scoping (spec `pose-action-target-and-node-scoping`) — origin is provenance, targets select relevance, and effects select restrictions. An empty effect scope still means the whole source artifact; a roadmap or milestone expands its current members. Explicit scopes replace that default, so a request from alpha can restrict beta without blocking alpha. A named whole artifact is a whole restriction, not partial merely because it is qualified. Pending requests remain visible when their origin becomes terminal. Unknown membership or unreadable material is reported as limited coverage and never expands into every spec. CLI accepts `--effect-json '{"phase":"start","mode":"block","scope":["xref:project/spec:beta"]}'`; MCP `effects` accepts the same object alongside legacy `"start:block"` strings. Targets and subjects resolve by project/artifact/kind/ID, and a subject is re-read in its recorded artifact. Under adopted agency readiness, new approvals and acceptances require an explicit `--subject` / `subject`; legacy unbound requests retain their journal and report that answers have no content-change detection. Policy-off creation and transition defaults remain unchanged. This compatibility tightening requires release review; no policy adoption happens here.
- Signed answers (spec `pose-signed-action-answers`) — a principal proves an answer with an SSH key the project registered, with no external service. `pose identity add [<principal>] --key <file.pub> [--role <role>] --apply` records the key under `keys` in `.pose/governance/policy/actions.json` (only `ssh-ed25519` and `sk-ssh-ed25519@openssh.com`; a key belongs to one principal; a private key file is refused); without a principal it suggests `human:<name>` from the git identity, which is a name, not a proof. `pose identity list [--json]` shows principals, roles and fingerprints; `pose identity remove <principal> [--fingerprint <fp>] --apply` stops future answers by a key without touching roles or answers already recorded. `pose action resolve … --sign <private key>` signs with the user's own `ssh-keygen -Y sign -n pose-action-answer` (POSE never reads the key); `--signature <file>` attaches a signature made elsewhere over the exact bytes `pose action statement <act-id> --actor <p> --answer <a> --idempotency-key <k>` prints, which bind project, request id and digest, actor, answer and idempotency key.
POSE verifies the SSHSIG natively, records statement, signature and key on the answer, and `pose action show` verifies it again from the journal.
A signed answer is `verified` under any assurance; under `identity_assurance: verified` an answer needs a registered key's signature or a trusted issuer's claim — two emitters of identity proof, Harne8 being one issuer.
Presence follows the explicit channel contract below. `pose doctor` (`actions.keys`) warns when a human role holder under verified assurance can prove no answer, or signs only with keys that cannot prove presence (an error under `require_presence`).
- Policy scope validation (spec `pose-policy-scope-validation`) — `identity_assurance` and `reviewer_independence` accept only exact `spec`, `milestone` and `roadmap` keys in every supported review-policy schema, including disabled configuration. Empty keys, typos, whitespace, case variants and future kinds are refused with the field, quoted key and supported kinds; no key is normalized and no operator file is repaired automatically. Unknown top-level metadata remains permitted. This stricter refusal is breaking and requires major-release classification, without automatic migration or adoption. Current preparation, `state --governance` and MCP `pose_project_state` report invalid policy explicitly; no partial projection advertises protection. A protected Git baseline with an invalid selector stops new preparation instead of falling back to an unprotected warning. Global governance entries describe instance configuration and name the protected kinds; `--scope`/`governance_scope` adds historical bundle context, not per-scope capability evaluation. Malformed context selectors are refused. Historical sealed records and their stamped gates remain readable and unchanged; inability to evaluate current policy is not a retrospective invalidation of those records.
- Human presence (spec `pose-proof-presence-channel-parity`) — preserve roles and keys when explicitly migrating `.pose/governance/policy/actions.json` to `schema_version: 2`. Presence defaults to disabled; when `require_presence: true`, choose `presence_scope: "universal"` or `"sshsig"`. Universal requires a registered SK signature with an authenticated user-present assertion for every human answer, including issuer-backed answers. SSHSIG scope requires it when an SSH signature is supplied; issuer-only answers are explicitly outside that scope and establish no presence. An issuer claim may accompany an SK signature, but every supplied proof must verify. Identity grants, Portal authentication and user-verification alone are not presence. Agents do not acquire human-presence assurance. Enabled schema-1 policy requires migration before new human answers; unknown scopes are refused and older engines reject schema 2. This is a breaking change, requiring major-release classification, without automatic policy adoption. Previews disclose current policy as not-evaluated and never request a touch. Historical reads reverify recorded proof, disclose the key's assertion separately from identity, and leave historical presence requirements unrecorded; they never impose today's scope retrospectively. A verified assertion does not attest hardware provenance or who touched the key.
- Guided setup (spec `pose-setup-command`) — `pose setup` shows, in one place, the project identity, principals and keys (with the principal the git identity suggests, which is a name and not a proof), the pre-commit gate, capabilities in force, capabilities new since the last configuration review, what needs setup, whether the configuration is committed, and one next step with its command. At a terminal it offers each open step — the hook, registering a key with the `maintainer` role, each new capability (adopt, decline or defer with a reason) — and performs it only after an explicit yes; with `--json`, `--no-input` or no terminal it changes nothing. New means off, undecided and introduced after `reviewed_version` in `.pose/governance/policy/adoption-decisions.json` (every off, undecided capability when none is recorded); a fresh install records its engine version, deciding the last new capability advances it, and a deferral is asked again under a newer engine. `pose install` ends with `pose setup` as the next step, `pose update` names the pending decisions instead of "Nothing to do", and `pose doctor` reports them as a `next` step (`setup.capabilities`).
- Onboarding spec (spec `pose-onboarding-spec`) — a new instance starts with a governed first spec, `.pose/project/specs/<date>-pose-onboarding.md` (draft, in the install's locale): adopting POSE is the project's first piece of work, with requirements for the declared identity, a maintainer able to prove answers, the commit gate, the reviewed capability defaults and the committed instance, tasks that point to `pose setup`, a decision recording the defaults, and checks (`pose doctor`, `pose check --strict`). It passes lint, the strict check and the Definition of Ready as written. `pose setup` names `pose start spec:pose-onboarding` first and, once every other step is done, `pose close spec:pose-onboarding`. Only an install that creates the instance writes it; `pose update` and a reinstall never create or overwrite it.
- Configuration review (spec `pose-update-configuration-review`) — when `pose update` finds capabilities this project has not decided for the engine it runs, it writes `.pose/project/specs/<date>-pose-configuration-review-<version>.md` (draft, one requirement per capability with its effect, version and recommendation) and opens one decision request per capability (`adopt`, `decline`, `defer`; `adopt` recommended for a capability new instances get), addressed to the `maintainer` role and restricting only the review spec's closeout. Nothing is adopted by the update. The maintainer answers with `pose action resolve` (signed when the policy asks, or over MCP with `pose_action_resolve`) or at a `pose setup` prompt; `pose adopt --request <act-id> [--apply]` applies an answered request — adopt turns the capability on dated that day, decline and defer record the decision with the answer's reason and the request id — and refuses an open, cancelled or foreign request. A second update for the same version asks nothing again; `pose setup` lists open review requests with the resolve command and answered ones not yet applied.
- Phase readiness (spec `pose-phase-scoped-readiness`) — `pose_spec_readiness` with `phases: true`, and `state --attention --scope spec:<slug>`, report per phase (`start`, `execution`, `review`, `closeout`, `release`) whether it is `clear`, `restricted`, `partially-restricted` on named nodes or `unknown`. A phase is `clear` only when no obligation restricts it and every producer that could restrict it was read; a restriction on `R4` alone is reported as partial with the note that independence of the rest is not demonstrated. `ready` keeps its legacy meaning: partial eligibility never turns it true.
- Governed capabilities (spec `pose-governed-capabilities-default-on-new-instances`) — agency readiness, contract nodes, atomic start and causality closeout with the `structural-materiality@1` overlay.
A new instance adopts all four: when `pose install` creates `.pose/governance/policy/review.json` it sets their keys, dates atomic start, causality closeout and the overlay with the install day, and logs each adoption.
An instance that already has a review policy adopts nothing at install, and `pose update` never adopts, even when it seeds a missing policy. `pose adopt <capability>` previews the keys one capability needs and `--apply` writes them, dated today or `--date YYYY-MM-DD`, so work created before the date is not re-judged; adopting an adopted capability keeps its date, `--off` removes the same keys, and a result the review-policy reader would refuse is never written. `state --governance` names the command for each capability not adopted.
Every adoptable capability is in one catalog (spec `pose-capability-catalog`): the four above, criterion reuse, the Definition of Ready, the review overlays (`overlay:<profile>`), qualified references and spec authority transfer (which raise `schema_version` as their contract requires), signed attestations and verified identity. `pose adopt --list` shows each with its state — `on`, `off`, `declined`, `deferred` or `needs-setup` —, what it changes day to day, since which version and whether a new instance gets it (`--json` for the same data); a new instance adopts every capability the catalog marks as a default, the Definition of Ready and criterion reuse included.
A capability whose requirement is off, or whose prerequisite (a trusted issuer, an authority audience) is missing, is refused with what is missing; `--off` is refused while another adopted capability depends on it. `pose adopt <capability> --decline --reason <text>` or `--defer --reason <text>` records in `.pose/governance/policy/adoption-decisions.json` that the project looked and chose not to adopt it now, so it is not asked again; adopting later clears it, and the file is never shipped to another instance.
A new instance's role map in `.pose/governance/policy/actions.json` names nobody, and `pose doctor` lists naming them as a next step.
A fresh install reports no warning in `pose doctor`: milestone and roadmap profiles count only once the project has a roadmap, and evidence-class coverage reads only the required checks of the shipped stacks some module uses (every shipped test and build check declares its class).
- Governed effects (spec `pose-governed-effect-enforcement`) — opt-in with `agency_readiness_version: 1` in `.pose/governance/policy/review.json`. Once adopted, an unsatisfied action request refuses the transition it restricts at its write point: `pose close` refuses with `close.refused.action-request-pending` and the request's message, `closeout-check` / `pose_closeout_state` report the typed diagnostic and `next_step: answer-action-request`, continuous closeout cannot complete, `pose start --apply` refuses a plan restricted at start (a preview taken before a request was opened is stale at apply), and `pose release prepare` refuses — dry-run included — while a request restricts release of one of the release's specs. Each gate recomputes the restriction when it runs; a declined approval keeps refusing. Only action requests are enforced here: dependencies, review and evidence keep their own gates. Without adoption, requests are shown in Attention and restrict nothing, and `state --governance` reports the capability as supported and not adopted.
- Spec transfer and action requests (spec `pose-transfer-preserves-obligations`) — `spec-transfer preview` lists the source spec's action requests in `action_requests` with a disposition: `invalidate-in-source` for an open or answered request, `history-only` for one already closed. When the source is retired, each open or answered request receives an invalidation event keyed to the operation, so a resumed transfer records it once; a request opened after the preview makes the plan stale. Requests and answers are bound to their project and grant nothing in the destination, which re-opens a request if it still applies; a same slug and requirement id in two projects never share a request.
- `close spec:<slug> --plan|--apply|--resume` (spec `pose-recoverable-closeout-plan`) — the closeout as an ordered, recoverable plan computed from the repository: context (an in-progress spec, no uncommitted change outside the paths the plan writes), evidence and index (validate into `results_path`, then `pose index`, as a pair), seal, mechanical attestation (`--reviewer` names the reviewing execution; never invented), judgment, verify and the guarded transition. `--plan` previews (`--json` too); `--apply [--digest <plan digest>]` refuses a plan that no longer matches the repository, runs the mechanical steps and stops with exit 3 at a pending judgment, listing it with the sealed evidence refs (`closeout_plan.evidence`) and an attest command filled with them, one `--tool` per required tool and one `--criterion` per pending judgment (`closeout_plan.attest`, spec `pose-quickstart-real-lifecycle`); a requirement trace that is incomplete — a requirement with no entry, an orphan or malformed entry, or requirements with no `### Requirement trace` — blocks the plan at its `trace` step, before anything is sealed, and `pose close` refuses the transition for the same reason, so a closed spec never fails the lint that follows; `--resume` re-plans after an interruption, so done steps are not repeated and no bundle or attestation is duplicated.
A checkpoint under `.pose/execution/closeout-plans/` records progress and is removed on completion; a removal that fails is reported.
It is progress, never a receipt (spec `pose-journal-checkpoint-and-lock-recovery`): `--plan` shows it as `valid`, `corrupt`, `unsupported` or `unavailable`; an apply over one that does not read stops before any step, for a person to inspect and remove it; and one that records an evidence, index, seal, attestation or transition step the repository does not reflect is a conflict, until `--apply --digest <current plan>` starts a new run.
The plan never answers a judgment, publishes or edits policy, and promises a recoverable operation, not a transaction over Git and external processes.
Operation results (spec `pose-cli-mcp-operation-results`, ADR 2026-10-16): `--apply|--resume --json` writes exactly one JSON document — `operation`, `outcome` (`completed`, `already-satisfied`, `waiting`, `blocked`, `conflict`, `failed`), the `step` it stopped at, `steps_run`, `pending`, `next_action`, the `effects` the domain confirmed, the steps left `unconfirmed` after a failure, `resumable`, a typed `error.cause` and the plan in `data` — and the human output reads the same result.
A call that runs no step reports `already-satisfied`, not `closed`: it is not a fresh verification, and `pose closeout-check` is.
Two different modes, or `--digest`, `--reviewer` or `--skip-evidence` with `--plan`, exit 2 before anything runs; `pose start` refuses two of `--apply`, `--status` and `--cancel`, `--digest` outside `--apply` and `--cancel --json`; an apply that fails after recording its baseline reports the recorded phase as a confirmed effect and the same `--apply --digest` as its next action, which finishes from the start record a transition already published; a spec that has not moved is judged again by the current plan and its governed restrictions, and a baseline the repository has moved past is reported as a conflict to cancel and preview again, never as resumable; a failed apply lists every state it confirms as an effect (the baseline and, once published, the spec moved to `in-progress`) and in `steps_run` only the steps that call ran, and a start record left unreadable (a baseline write cut short) is reported with the `baseline` step unconfirmed and a next action to inspect and remove it, never repaired automatically. `pose close <scope>` without a plan mode refuses `--json`.
An MCP gate (`pose_check`, `pose_lint_spec`, `pose_skills_check`) stopped by its deadline or a cancellation returns `isError` with `error_code: execution_inconclusive`, its cause and partial output, never `passed=false`.
The usage journal records a stop on a reviewer as `waiting`, not `failed`, and never averages an unmeasured interval as 0 ms.
The plan modes are a spec's: `pose close <scope> --plan|--apply|--resume` on a milestone or a roadmap exits 2 and says so.
Any other scope closes with `pose close <scope>` and no plan flag (the guarded transition: it verifies the gate, which on a large repository takes minutes, and names the next closeout, `pose close roadmap:<slug>` once every milestone of a roadmap is closed); `pose closeout-check <scope>` reads whether it is terminal and is what `terminal=true` means for a milestone or a roadmap.
- Reuse by material equivalence (spec `pose-material-equivalence-reuse`) — a criterion's answer is reused only when every input it depends on is equal in the new bundle: its definition, the independence, the scope sections, the subject entries (all of them for a subject-sensitive criterion), the evidence of the classes it accepts, the governing inputs and its tools; judgment reuse also needs `allow_criterion_reuse`. When a bundle is superseded, `review verify` (`delta.criterion_reuse` in JSON) shows each criterion as `equivalent`, `changed` with the inputs that changed, or `new`, and each reused answer names the attestation it came from. Editing bookkeeping such as the Validation log changes no criterion; a code change names the changed subject.
- Assessment freshness (spec `pose-adaptive-assessment-freshness`) — a component assessment records its binding: the committed tree of the component, the engine version and the validation-matrix digest. `pose assess discover --if-stale [--component <dir>]` reuses an assessment whose binding is unchanged and refreshes it otherwise, printing `assess.freshness.<component>` with the reason (content changed, engine changed, matrix changed, uncommitted changes, or no binding on an older record). Age alone never stales an assessment. A missing or stale assessment of a component an in-progress spec declares appears as an advisory `evidence` obligation in `state --attention`; it gates nothing.
- `followups --candidates [--json]` (spec `pose-followup-reconciliation-candidates`) — lists open follow-ups with a reconciliation reason: `target-terminal` (a spec the follow-up names is done, superseded or abandoned), `evidence-present` (a test it names now exists), `overdue` (its review date passed), plus lexical near-duplicate clusters. Each candidate shows its evidence and its limits; nothing is dispositioned, similarity never becomes `duplicate` without judgment, and an open follow-up never leaves Attention without a disposition written in its spec. Attention shows the same reason on the residual-debt item.
- `action list --present [--actor <id|role>] [--json]` (spec `pose-action-request-presentation`) — groups the requests still waiting for an answer for one conversation: by origin and earliest restricted phase, the ones restricting start or execution first (`interrupt`), release-only ones marked as able to wait. Each request keeps its own id, request digest, revision and answer, and shows exactly the content a resolution binds to; satisfied requests are not asked again. MCP: `pose_action_requests` with `present: true`. Deciding when to interrupt a person is left to the consumer (Harne8).
- Progressive spec surface (spec `pose-progressive-spec-surface`) — `pose new-spec <slug> --surface minimal|standard|full` records `surface:` in the frontmatter.
A `minimal` spec keeps Intent, Requirements, the Technical Plan with its Artifacts, Validation with the requirement trace and the Final Report with its follow-ups; it drops the planner-local Tasks section and the report subsections that `pose specs facts <slug> [--json]` derives from the delivery index (paths of the attributed commits, checks that produced scoped evidence). `lint-spec` stops requiring Tasks for a minimal spec and relaxes nothing else: the trace, follow-up and amendment gates apply as before.
The facts never include intent, rationale or accepted risk.
Evidence binding (spec `pose-spec-facts-evidence-binding`): `specs facts` separates `checks` (results whose scope provenance names the spec, with their basis and whether they ran against the head of the spec's change sets) from `candidates` (results the index holds that nothing ties to the spec: a declared module or an empty `components` is not provenance); candidates are printed as `CANDIDATE, not evidence of this spec`. `freshness` reports `fresh`, `stale` (an input changed since the index was published), `unknown` (never published as a set) or `unavailable`, and a limitation says to run `pose index` when it cannot be established; reading the facts never rebuilds the index and never concludes that a requirement is satisfied.
- **Automatic project-state refresh** (spec `pose-project-state-refresh-contract`) — an internal post-event hook registry fires a **partial** `pose state refresh` (only the sections an event affects) at the points POSE already intercepts: a successful `pose lint-spec <slug> --strict` on a `status: done` spec (`spec_closeout` → Specs & Roadmaps, Follow-ups, Validation & Evidence), `pose amend` (`spec_amend` → Specs & Roadmaps, Decisions & Knowledge), `pose reconcile-evidence record` (`evidence_reconciled` → Validation & Evidence) and `pose assess snapshot` (`assessment_snapshot` → Capabilities).
When the event carries a commit and `POSE_GRAPHFORGE_MCP_URL` is configured, the consumer calls `components_hit` (spec `graphforge-components-hit-contract`) from the state's baseline to the event's commit and attaches the hit components to the Architecture section (**directed** refresh); without GraphForge configured, refresh stays full/undirected — zero build coupling.
No daemon, no filesystem watcher: it is a synchronous call at the exact point each event already happens. **Best-effort by default**: a failed refresh never blocks the command that fired the event — it marks `refresh_pending: <event>` in the state frontmatter instead (cleared by the next successful refresh, regardless of trigger).
Strict mode is opt-in via policy (`strict_refresh: true`) — there, a refresh failure fails the triggering command.
Every run (triggered or manual) is logged to the artifact's own append-only log (metadata only: trigger, target, result `ok|failed|skipped`, duration, changed-section hashes — never content).
Dedup key `hash(event+target+commit)`: the same event processed twice (retry/replay) does not repeat the refresh, result `skipped`; `manual`/`ci` refreshes are never deduped against each other (an explicit call always runs). `release_cut` is registered in the event→sections map but has no producer inside pose-mcp today — cutting a release belongs to Conductor (a separate service); the trigger is ready for when that integration exists.
- **Capability reassessment triggers** (spec `pose-capability-assessment-triggers`, same hook registry as the automatic project-state refresh above) — the `assessment-staleness` consumer, registered on `spec_closeout`, resolves which components a closeout reached (via `components_hit` when `POSE_GRAPHFORGE_MCP_URL` is configured; fallback: intersecting the event's touched files against each mechanism's manually declared `paths:` globs in the assessment) and marks every affected capability mechanism stale — never mutating a score, only recording `since`/`trigger`/`hits` and projecting a cobrável demand (origin `assessment-trigger`) into `pose followups --open`, with no duplicate storage. `pose assess snapshot` clears the marks on the mechanisms it reassesses and records the mark→snapshot link in the history.
On-demand: `pose assess stale [--json]` lists pending marks; `pose assess request --mechanism <id> [--reason <text>]` creates one manually (the same path a UI-driven "flag for reassessment" action would call over MCP).
MCP tool: `pose_capability_stale`.
Without GraphForge and without `paths:` declared, the event logs `capability_mapping_unavailable` to the refresh log — a visible signal, nothing marked silently.
Anti-noise threshold (`min_hits`, hit `level` `direct`/`any`, the demand's default owner/SLA) is configurable, sharing the same policy file already used for age/commit-based staleness (optional; absent means these same conservative defaults).
- **Docs governance** (spec `pose-docs-governance-contract`) — an opt-in, per-project contract for documentation, same mechanic as the capability assessment above: absent, every project stays valid everywhere. `pose docs-init [--profile library|service|cli|monorepo]` scaffolds a manifest declaring governed doc roots and, per doc, `path`/`doc_type` (Diátaxis `tutorial`/`howto`/`reference`/`explanation`, or a custom value)/`topics`/`owns`/`applies_to`/optional `review_after`. `pose docs-check [--json] [--explain <rule>]` runs seven deterministic, offline rules — a declared doc missing from disk, a file present but undeclared, missing minimal frontmatter (`title`/`doc_type`), a broken relative link, a broken typed reference (`spec:`/`adr:`/`knowledge:`/`doc:`/...), staleness (an entry's own review date, or the manifest's default review window counted from its last touching commit) and a security scan reusing the same deterministic unsafe-instruction/secret-shaped pattern check skills already run — each with a configurable severity (`error`/`warning`/`off`). `pose check --strict` incorporates `docs-check` when the manifest exists (opt-in by presence); only errors block, warnings surface without blocking. `pose docs-sync` synchronizes governance metadata.
Tool MCP: `pose_docs_state`.
Project-state gains an additive Docs section (manifest presence/profile/roots, declared/undeclared/stale/error/warning counts).
- **Docs review-pending triggers** (spec `pose-docs-assessment-followups`, third consumer of the same hook registry as the two entries above — reused unmodified) — a `docs-review` consumer, registered on `spec_closeout`, resolves which components/files a closeout reached (`components_hit` when configured, matched against `owns:` entries declared as `component:<id>`; otherwise the event's touched files matched against each doc's `owns:` paths/globs, where a directory like `"site"` covers every file under it) and marks every doc whose declared area was reached as review-pending — never editing the doc itself, never touching a score.
Marks accumulate in an append-only log outside the doc's own file and project a synthetic, owned demand into `pose followups --open` (origin `docs:<doc-path>`), reusing the manifest entry's own `owner` field when declared. `pose docs-review resolve <doc> [--no-change --reason <text>] [--commit <sha>]` closes every mark pending on a doc at once, recording `updated` (default, captures the current commit) or `no_change_needed` (reason required); `pose docs-review request <doc>`/`--all-stale` cover the on-demand path — the latter bridges every currently-stale doc into an active demand in one call. `docs-check`'s own output and `pose_docs_state` additively list what's still pending.
Without a component map and without `owns:` declared, the event logs a visible signal instead of marking anything silently — here the path fallback is the mechanism's full-strength path (`owns:` is expressed as paths by default), not a lesser one.
Anti-noise threshold (`min_hits`, hit `level`, default owner/SLA) is configurable, sharing the same policy shape as the capability triggers in its own file (optional; absent means these same conservative defaults).
- `history-check` — verifies every `.jsonl` under `reports/history/` is git-tracked. Without that, `recurrence-check` and `stats` diverge between machines. Strict blocks; tolerant warns.
- `fixes start|commit|publish` — a fix lane: `start` opens or resumes a worktree on `pose-fixes/<lane>` beside the publishing checkout, up to date with the remote's main; `commit` is `pose commit` in the lane, and a closed spec takes the commit with none of its trailer; `publish` merges the remote's main into the lane, fast-forwards the publishing checkout when no batch is preparing or running there, and runs `pose publish` in it.
- `publish [--spec <slug>]` — runs the build (from the engine source when the repository holds it), `pose validate --strict`, `pose lint-spec`, `pose index` and the commit of the changed index under `POSE-Index: <generation-id>` (no spec: an index commit is derived data, admitted only if it holds the index set alone), `pose check --strict` and the push of the current branch, and stops at the first step that fails, naming it.
- `commit --spec <slug>` — commits only the given paths and the spec file, with one contiguous trailer block (`POSE-Spec: <slug>`, then each `--trailer`); refuses a closed spec; declares in `### Artifacts` the paths the spec does not name yet; `--log` adds an execution-log entry in the same commit (spec `pose-operator-scripts-become-verbs`).
- `suggest --changes [<range>]` — measures whether a change needs a spec (spec `pose-spec-need-is-measured`): it reads the touched paths (the working tree against HEAD, untracked included, or the commits of the range), names for each one the in-progress and closed specs whose `### Artifacts` declares it and whether it is a contract surface (a glob of the `work.contract_surfaces` setting, or a provider the `pose assess integrate` detectors find), and recommends `spec`, `reuse:<slug>`, `closed:<slug>`, `none` or `choose`; outside `spec` it lists the three judgment questions. `pose check` warns about commits since the last release tag that touch a declared contract surface with no `POSE-Spec:` line, and fails on a commit, from the rule's adoption on, that carries the trailer of a spec already done before it (a commit of derived outputs only, the index a closeout regenerates, is exempt).
- `suggest` — reads [`task-map.json`](.pose/index/task-map.json) and prints the canonical trail (workflow + skill + rules + spec/ADR + knowledge) for a task type. With no arguments it lists every type. `--domain <d>` adds domain rules (frontend, backend-go, k8s); `--path <p>` infers the domain heuristically and via [`repo-map.json`](.pose/index/repo-map.json) (`language` → frontend/backend-go); `--json` for agents. Domains (spec `pose-distributed-instructions-parity`): `--domain` and the domain inferred from `--path` go through one taxonomy (`go`/`golang`/`backend-go` → `backend-go`; `react`/`frontend-react`/`frontend` → `frontend`; `kubernetes`/`helm`/`k8s` → `k8s`), the JSON discloses `domain_input` and `domain_source: alias`, and a domain the task map has no rules for is reported (`domain_status`) instead of borrowing another's; a `backend` module is the Go domain only when its language is Go. `rules_status` (and the human output) says for each rule whether it is `installed` (with its path), `extension-needed` (with `pose extension install <id>`) or `unavailable`; suggest announces no rule file that is not on disk and installs nothing.
- `stats` — aggregates history JSONL outcomes by workflow, task or context. Enables objective decisions (promoting a check from optional to required, spotting unstable workflows, comparing ci against manual). `--since-days N` filters the window; `--json` for machine consumption.
- `stats governance` — schema 2 read-only projection over report history, sealed review bundles, attestations and explicit remediation declarations. It keeps preparation, judgment, intervention, freshness, telemetry, provenance and coverage independent, never emits a quality score, and reports missing/invalid data explicitly. `--report-type` filters validation attempts; `--band` filters reviews and finding links. Replay identity is `(report_type, task_slug, sequence)`; identity-less rows remain visible in coverage. MCP `pose_governance_stats` accepts the same selectors and requires `project_id` when choosing a federated root. Explicit finding links contain only opaque IDs, spec slugs, category and source band, with at most 100 rows and truncation reported.
- `stats governance --waits --rework` (spec `pose-governance-wait-rework-observability`) — two more dimensions beside the outcomes, never folded into a score. With `--waits` or `--rework` only the requested dimensions are computed; `--outcomes` adds the outcomes, which read the whole history. `--waits` times action requests and keeps three measures apart: the age of each request, the interval attributed to waiting on an actor or an external system, and `known_blocking_seconds`, the union per spec of intervals in which a request restricted the whole spec's execution (simultaneous requests count once). None of them is inactivity; missing timestamps are counted as unknown. `--rework` classifies superseded sealed bundles by what changed (subject, intent or plan, review plan, evidence, or unknown) and extra attestations on one bundle by review disagreement or an earlier attestation invalid against today's policy, leaving other causes unknown. `scripts/bench-governance.sh [runs] [pose-binary]` times `state --attention`, `check --strict` and `index` on the same revision and reports time and the index size separately, with the corpus revision and engine version.
- Premise validity (spec `pose-assumption-validity-scope`) — a material `Assumption A<N>` may declare `Valid scope:` (the context it holds in) and `Stale trigger:` entries `<kind>:<value>@<pin>`, where kind is `doc`, `report`, `knowledge`, `adr` or `snapshot` and the pin is a prefix (8+ hex) of the sha256 of the content the premise was judged against. `lint-spec --design-check` reports an unpinned trigger with the pin to append, an unreadable one as unknown, and a calendar trigger (`date:`, `ttl:`, …) as not evaluated: validity is by context, not expiry, and trivial premises need neither field. When pinned content changes, the obligation projection (producer `premises`) emits a `premise-stale` judgment obligation for draft and in-progress specs, advisory on review and scoped to the assumption and the decisions based on it. The recorded evidence stays; it is described as judged against the pinned content and not valid for the current one, and nothing is invalidated automatically. Provider or remote contracts are not monitored by the core. Trigger state is projection only and never changes the design digest.
- Falsifier observation (spec `pose-falsifier-reconsideration`) — a material `Decision D<N>` may add `Expected effect:` and `Falsifier check: check:<module>/<check>`, naming the indexed validation check whose failure contradicts it. When the delivery index holds a `fail` result for that check, the obligation projection (producer `falsifiers`) emits a `falsifier-observed` judgment obligation, advisory on review and scoped to the decision, for any spec that is not superseded or abandoned (decisions stay in force after done). The engine infers no cause and judges no architecture: the failure is an observation, the decision and its rationale are never edited, and a person either records why it still holds or opens a superseding decision. A passing or absent result raises nothing. `lint-spec --design-check` warns on a malformed reference and on a falsifier check without a stated falsifier.
- `migrate v7 --dry-run [--json]` (spec `pose-v7-legacy-cleanup-plan`) — read-only inventory of what a future major would convert, keep or refuse: spec layouts, `blocked` specs, legacy and unknown review policy keys, sealed bundles, attestations by identity mode and attribution, and incomplete transfers on this project's side, each with its action and removal criterion. It writes nothing. Sealed bundles, attestations and signatures are never rewritten. `--apply` is refused with the current fact: no apply is available in this engine, the only mode is `--dry-run`, which writes nothing; no future apply is promised.
- `assess design --spec <slug>` — read-only bounded projection over the canonical sealed review subject. It observes dependency, component, delivery-metadata, governance-contract and public-contract deltas, keeps unknown/unsupported coverage explicit, and never computes a complexity or architecture score. The MCP equivalent is `pose_design_delta`.
- `usage` — aggregates automatic, project-scoped CLI and MCP usage events: calls, execution/semantic outcomes, latency, findings observed and stable finding lifecycle (`unique`, `new`, `resolved`, `reopened`). Agents never maintain counters. Events are best-effort, local-only and stored outside the tracked worktree; raw arguments, output, paths, project/user identity and finding IDs are never persisted. `--since-days 0` includes all history; filter with `--tool` or `--surface`; MCP equivalent: `pose_usage`. This is product-usage evidence, not a DORA delivery outcome or an individual productivity score.
- `record-deployment` / `record-incident` / `dora-metrics` / `adoption-metrics` — ingest identity-free schema-v2 delivery events and calculate metrics for explicit production environments (`--environment`, default `production`). Deployments require `--deployment-kind planned|rework`; incidents require an environment; recovery includes only resolved `--caused-by-deployment` incidents. `adoption-metrics` aggregates specifications, roadmaps, and validation lifecycle rates.
- `stacks [--path dir] [--json]` — read-only, offline catalog inspection (spec pose-stack-catalog-expansion). Matches directory entries against the maintained profile catalog (Node.js, Go, Rust, Java, **Python** — poetry/pipenv/pip/setuptools/pep517 — and **.NET**), reporting per profile: manager, marker, `winner`/`shadowed` (multiple managers present resolve by declared priority), `confidence` (`medium` under conflict), and whether the prerequisite native tool is on `PATH` — via `exec.LookPath`, never by executing a project file. Detected markers feed `discoverValidationModules`/`pose init --wizard` the same way Node/Go/Rust/Java already do; the actual checks run through [`validation-matrix.json`](.pose/governance/validation-matrix.json) `python`/`dotnet` stacks. Python manager priority is expressed with `when.fileNotExistsAny` (skip when any higher-priority lockfile/marker exists) alongside the existing `fileExists`/`fileNotExists` predicates.
- `assess discover|integrate|tech-debt|stale|request|snapshot` — native assessment engines for LOC, technical debt markers, component structures, inter-module contract integrity checks, and capability mechanism reassessment lifecycle. `discover`, `integrate` and `tech-debt` take `--no-persist` to print their result without writing `.pose/project/assessments/` or `.pose/knowledge/state/`; in the sealed checkout of a delegated review (`POSE_SEALED_CHECKOUT`) they never persist, `init`, `snapshot` and `request` refuse, and the review plan runs them with `--no-persist`, so a reviewer running a planned assessment does not fail its own run.
- `doctor [--fix]` — environment, dependency, native runtime, and POSE instance health diagnostics, plus governance that would otherwise fail only downstream: `review.evidence-vocabulary` (a selected profile demands a class no check may emit), `validate.class-producers` (a criterion accepts only classes no registered check produces), `validate.evidence-class-coverage` (checks with no `evidenceClass`), `review.profile-schema`, `review.contract-adoption`, `review.scope-change-set`, and `<policy>.policy-keys` for nine policies (keys the engine does not read, i.e. a misspelled setting that silently does nothing).
- `knowledge-housekeeping` / `reports-housekeeping` / `events-housekeeping` — idempotent maintenance (list/archive/purge). Mutations require `--apply`. Reports housekeeping **never touches `history/`**: the JSONL is the source of truth for `recurrence-check` and `report`'s temporal comparisons. Defaults: stale = 120d, archive purge = 365d.
- `amend` — append-only spec amendment history (`amendments.jsonl` beside a folder spec's `spec.md`, or `YYYY-MM-DD-<slug>.amendments.jsonl` beside a flat dated spec; the spec is resolved through the store, so both layouts amend alike). `--baseline` snapshots every R-ID hash; `--ids R2 --change added|withdrawn|semantic|editorial --rationale <text> --author @alias [--reviewer @alias]` acknowledges a material change; `--list` renders history and pending acknowledgments. On `done` specs with a history, `lint-spec` rejects any requirement whose current text is not acknowledged by an event — specs cannot be silently rewritten after evidence. `--nodes [--json]` prints the versioned contract-node projection: requirements, assumptions and decisions with namespace, content hash, state and relations. With `contract_nodes_version: 1` adopted in the review policy, `--baseline` writes a schema-2 R/A/D snapshot, `--ids` accepts A/D, `--change transition` acknowledges an allowed state change, `editorial` is refused when a node changed state or relations, and the gate also rejects an active decision resting on an invalidated or withdrawn assumption. Without the capability the gate stays requirement-only and a schema-2 event is refused; schema-1 logs keep their meaning.
- `start` — atomic start of a draft spec, journaled in a per-spec start record.
Without flags it is a read-only, digest-bound preview: readiness and dependencies, the declared review obligations (no future structural delta needed) and the R/A/D baseline. `--apply --digest <sha256>` records that baseline and moves the spec from `draft` to `in-progress` under a per-spec lock with compare-and-swap; it needs `atomic_start_version: 1` in the review policy, repeats idempotently, resumes an interrupted run and refuses another plan for a started spec. `--cancel` undoes a start that never moved the spec.
The per-spec lock records its owner (host, digests of the machine and boot IDs, PID namespace, PID and process start); a lock another call holds is reported, never broken by age, as `owner-active`, `owner-unknown` or `owner-dead` (spec `pose-journal-checkpoint-and-lock-recovery`).
Dead is proven only on the same Linux machine — another boot, or a PID that is not running or now belongs to another process — and `--recover-lock <owner digest>`, with the digest `--status` shows, removes that lock only if its bytes and its dead owner are unchanged, leaving the start record to resume; an unknown owner (another host, an older engine's empty lock, another platform) is checked and removed by a person.
The same lock is the spec's lifecycle lock: close and transfer take it too, so no two of them interleave on one spec (spec `pose-writer-coordination-and-atomic-publication`). `--status` classifies each node as `recorded-before-managed-execution`, `introduced-during-execution` or `legacy-unbaselined`, recomputes obligations and, under the capability, asks for reconciliation when status or the recorded baseline was edited by hand. `atomic_start_adopted_at: YYYY-MM-DD` (spec `pose-atomic-start-adoption-cutoff`) limits the capability to specs created on or after that date: an older spec in progress without a start is reported as `legacy-unbaselined` with a note and blocks nothing; without the date every such spec needs reconciliation.
A start records observable precedence, not when anything was decided; MCP exposes the read-only view as `pose_start_status`.
- `knowledge-usage` — projects `knowledge:<slug>` citations from specs per artifact (owner, expiry, citing specs). Usage signals inform the owner's review; TTL is never extended automatically. Dangling `knowledge:` refs fail `knowledge-check`.
- `knowledge-suggest <query>` / `semantic-suggest <query>` / `suggest-feedback` / `portfolio-projection` / `reconcile-evidence` — deterministic lexical ranking and advisory projections for knowledge, feedback clustering, multi-roadmap portfolio milestones, and delivery validation evidence reconciliation. Suggestions never gate or auto-apply without confirmation.
- `hooks` — links the native binary into `.git/hooks/`; invocation name selects `check --tolerant` for `pre-commit` and `index` for `post-merge`. `install --force` keeps a backup of pre-existing hooks. An instance that runs POSE through its own revision-bound CLI declares a runner in a `hooks.json` file of `.pose/governance/policy/` (`{"schema_version":1,"runner":"<project-relative executable>"}`): the hook then runs the runner with the hook's name and returns its exit code, and `hooks status` names it; a runner outside the project, not executable or under another schema is refused and nothing runs.
- `version` — displays compiled Go binary version, commit SHA, and compares the repository schema version with engine requirements.
- `context` — resolves a selected logical project and optional local or `xref:`-qualified task through the shared artifact resolver. The JSON result includes canonical authority, project/artifact revisions, resolution state, supported contracts and a `context_revision`; it never includes filesystem roots. Use this token to detect a changed checkout or revision before a cross-project write.
- Cross-project CLI writes require the target in `POSE_PROJECT_ROOTS` and the `context_revision` from a fresh `pose context` call. Use `new-spec-qualified` for qualified creation so older engines reject the command itself. A project found only by `HARNE8_PROJECTS_DIR` scan can be read but does not grant write access. Existing canonical specs are reused; redirects and incomplete transfers block shadow creation.
- `install <dir> [--locale tag] [--skip-mcp] [--force] [--no-backup] [--allow-non-git]` — installs the embedded POSE runtime, rules, workflows, templates, and documentation into a target project directory without cloning, stamps `adopted_at` in the changelog policy with the day the instance received it, and runs the strict gate.
- `import <spec-kit|openspec> <path> [--dry-run]` — imports foreign specification trees into canonical POSE specifications with standard frontmatter and section structure.
- `serve-mcp` — starts the POSE Model Context Protocol server over stdio (`--stdio`) or HTTP for native AI agent integration. The stdio server exits on SIGTERM; it resolves the `pose` CLI it runs once, at start, so a server started before `pose update` keeps working with the updated binary.
- `report-limitation` — records an engine limitation, defect, or enhancement proposal into `.pose/knowledge/feedback/` with optional submission (`--submit`).
- `contribute` — Ask before creating a draft. Inspect it and get separate approval to submit. `pose report-limitation` writes local feedback and, in contributor mode, also stages a draft. `--submit` can send it to GitHub.
- `telemetry <enable|disable|status>` — manages anonymous, opt-in platform telemetry settings.
- `changelog-fill [--apply]` — lists the done specs that owe a changelog fragment (the ones `pose check` warns about) and, with `--apply`, writes `.pose/project/changelogs/unreleased/<slug>.md` for each, with the category from the spec's `task_type` and its title as the entry, never over an existing file. `pose close` writes the same fragment for the spec it closes.
- `release` / `release-notes` — governed release lifecycle (`plan`, `prepare`, `check`, `notes`, `record`, `status`, `open-next`, `backfill`, `withdraw`) ensuring immutable release notes, manifest freezing, provider evidence importing, and reproducible release verification.
A release that introduces a governance contract carries a **Compatibility** section at the top of its notes, generated from the contract registry. `release-notes` provides a compatibility alias for viewing frozen notes.
The version a cut is compared with comes from `version_source` in `.pose/governance/policy/release.json` (`{"path": "VERSION", "kind": "text"}`, or `"kind": "json"` with a `key`): a project file holding `X.Y.Z`, with an optional `v` and `-dev` suffix.
Only the engine repository may omit it; every other project must declare one.
Manifest and tag integrity (spec `pose-release-manifest-tag-integrity`): a manifest is read through a strict contract (supported `schema_version`, no unknown fields, clean version and paths) that recomposes `specs`, `categories`, `breaking` and `release_input_digest` from the fragments it freezes, so an adulterated projection is refused instead of normalised.
A prepared cut the project's version passed, never tagged and with no event, can be withdrawn with `pose release withdraw --version vX.Y.Z --reason <text>`: `withdrawn.json` records why beside its manifest, which stays, and `pose check` no longer judges it. `check` and `status` verify a tag from its own tree: the tag (lightweight or annotated) is peeled to its commit, and the manifest, notes, frozen fragments and version source are read as blobs of that commit, never from the working tree.
A tag whose tree holds no manifest is refused whatever the working tree holds; a later commit, provider evidence or the next cycle does not make a correct cut stale; a version source that cannot be recomputed from the manifest is reported as a limit.

  **Query cursors:** paginated MCP list tools (`pose_list_specs`, `pose_list_roadmaps`, `pose_list_knowledge`, `pose_list_reports`, `pose_capability_history`) continue a query over the collection it was issued for. A cursor is signed, expires after 15 minutes and is bound to its tool, project, filters and the ordered collection with its index generation; a changed collection, another query, an expired token, a version 1 token or a server restart is refused with a `cursor-*` code and the caller restarts from the first page, never continued over a changed collection. A page is at most 500 items, discloses its `generation`, `collection` and `total`, and a missing `next_cursor` does not certify anything beyond that collection (spec `pose-generation-bound-query-cursors`).

### MCP connection contract

The `pose context --task <xref> --json` command and the `pose_mcp_context` tool
expose the current authority and revision without revealing paths. Cross-project
CLI writes require the target in `POSE_PROJECT_ROOTS` and the current
`context_revision` through `--expect-context`; discovering a project through
`HARNE8_PROJECTS_DIR` allows reading but does not grant write authorization.
For qualified creation, use `new-spec-qualified`: older engines refuse the
command before interpreting new options as ignored arguments.

- Treat `.mcp.json`, the connected server process and the selected project as
  separate states.
- Run `pose doctor --json` only for local static configuration; its
  `mcp.config` finding reports `connection_checked: false`.
- Call `pose_mcp_context` with an explicit `project_id` and optional qualified
  `task_ref` before the first governed read and after changing workspaces,
  configuration or binary version. Compare the returned server version,
  connection instance and path-free `project_context.context_revision`.
- Restart or reconnect the MCP client after changing `.mcp.json`; a running
  stdio process does not reload client configuration automatically.
- Enable `POSE_MCP_STRICT_PROJECT_SELECTION` for multi-project connections and
  stop on `project_unknown` or `project_ambiguous` instead of falling back.
- Use only authorized logical IDs returned by `pose_mcp_context`; the tool never
  exposes filesystem roots.

---

## 7) CI policy

- Run `pose check --strict` on every `pull_request` to `main`; treat failure as blocking.
- Run `pose validate --strict` on every `pull_request` to `main`; treat `required` check failure as blocking.
- Run the same workflow on `push` to `main` to detect post-merge drift.
- Publish versionable artifacts per run: `pose-check.log`, `pose-validate.latest.log` and the `pose report` output.
- Consume those artifacts during review instead of ephemeral job logs.

The `pose-action/` Action requires full Git history and the binary on PATH.
It runs check, lint-spec, recurrence-check and history-check. Run
`pose validate --strict` separately with the project toolchains and check the selected steps.

### Interpreting failures

- `POSE check (strict)` failure = structural break of the standard.
- `POSE validate (strict, required gate)` failure = objective quality block.
- `optional`-only failures = flagged technical risk; prioritize by criticality.

### Phased rollout (recommended)

1. Observability: PR workflow with artifacts, no new gates raised.
2. Enforcement on `main`: strict `check` and `validate` as blocking gates; adjust `moduleOverrides` for modules not ready.
3. Gradual expansion: promote mature checks from `optional` to `required` per domain.
4. Hardening: review the matrix periodically, remove temporary exceptions.

### Validation matrix per stack/module

- Single source: [`validation-matrix.json`](.pose/governance/validation-matrix.json).
- Base stacks: `node`, `go`, `rust`, `java` (Maven/Gradle).
- `moduleOverrides` adjusts stack, mode and extra checks per module
  (`pose init --wizard` seeds them from repository scan).
- `required` in a `strict` or `tolerant` module → exit 1; `optional` failures don't block.
- Logs use standardized `-> command` lines and a final summary, consumed by `pose report`.

---

## 8) `.pose/knowledge/` governance

The full loop (create → consult in workflows → schema validation → CI gate →
housekeeping) is available from installation; maturity comes from usage.

Write path: `pose new-knowledge <type> <slug>` generates an artifact from [`.pose/governance/templates/knowledge.md`](.pose/governance/templates/knowledge.md) with validated frontmatter.

Read path: the [feature](.pose/governance/workflows/feature.md), [bugfix](.pose/governance/workflows/bugfix.md) and [review](.pose/governance/workflows/review.md) workflows include "consult `.pose/knowledge/`" as a mandatory checklist step.

Gate: `pose knowledge-check --strict` validates the schema natively together with the overdue backlog; used in CI.

Criteria for considering the subsystem continuously "healthy":

- a dedicated knowledge-governance spec (create it with `pose new-spec` when activating the subsystem);
- a dedicated rule, [`knowledge-governance.md`](.pose/governance/rules/knowledge-governance.md);
- defined ownership (e.g. `@pose-maintainers`) with biweekly/monthly review;
- minimal housekeeping through `pose knowledge-housekeeping`.

On repeated neglect (overdue items untreated for 2 cycles), treat `knowledge`
as degraded and block functional expansion until it recovers.
The transition from "healthy" to "mature" requires two consecutive cycles with
`pose knowledge-check --strict` passing and at least one documented consultation
per feature in active specs.

---

## 9) Instance limitations

<!-- pose:instance-owned -->
<!-- Keep the REAL limitations of your repository instance here, with evidence:
     modules missing from module-metadata.json, stacks outside the matrix,
     gates still tolerant and why. Note: this tracks instance setup, NOT engine bugs. -->

- Document limitations as the instance evolves.

---

## 10) Instance next steps

<!-- pose:instance-owned -->
<!-- The operational backlog of POSE IN THIS repository (not product
     features). Each item with an owner and a done criterion. -->

1. Fill `.pose/governance/module-metadata.json` for critical modules.
2. Enable strict `check`/`validate` in CI (see §7).
3. Run knowledge housekeeping on a recurring cycle.

---

## 11) POSE engine limitations & community feedback

<!-- pose:instance-owned -->
<!-- Keep real limitations of the POSE CLI / Engine itself here.
     Report new engine limitations or proposals upstream via:
     - `pose report-limitation --title "..." --kind limitation|bug|suggestion [--submit]`
     - or directly on GitHub: https://github.com/oseiaspereira88/pose/issues -->

- Document engine-level boundaries or bugs discovered during repository maintenance.
- Feedback stays local. Obtain consent before drafting and separate consent before submission.

---

## 12) Executive summary

POSE is the operational layer that makes agent work reliable in the repository:

- short instructions in [`AGENTS.md`](AGENTS.md)
- operational depth in [`.pose/`](.pose/)
- assisted execution via `pose` (CLI)
- progressive maturity with skills in [`.agents/skills/`](.agents/skills/)

## Open-Source POSE Contributor Mode

<!-- pose:contributor-mode -->

This repository has enabled POSE Contributor Mode. Executing AI agents collaborate on improving POSE engine stability and developer experience under explicit user adjudication.

- **Continuous Opportunity Scouting**: On every issue resolution or task execution, proactively scout for related improvements, edge cases, root-level parity gaps, or complementary corrections across adjacent tools and commands.
- **User Consent & Explicit Adjudication**: Staging or submitting contributions upstream is ALWAYS an explicit user decision. Agents must ask the user for confirmation before staging drafts under `.pose/knowledge/contributions/` or opening GitHub issues.
- **Lifecycle & Status Integrity**: Track contribution states (`staged` -> `submitted` / `dismissed`) with `pose contribute list --status <staged|submitted|dismissed|all>`, `pose contribute submit <file>`, `pose contribute mark-submitted <file> [--issue-url <url>]`, or `pose contribute dismiss <file>`.
- Check contributor status: `pose contribute status`
- Stage a contribution manually: `pose contribute stage --type <bug|enhancement> --title <title>`
- Disable contributor mode: `pose contribute disable`
- Inspect all fields for sensitive data and use a synthetic example.
## Opt-in progressive review profiles (ABM)

Add `engineering-judgment@1` and/or `high-criticality-review@1` explicitly to
`overlay_profiles` in review policy schema v2 with component-aware review enabled.
Installation ships these profiles without activating them. Preview adoption with
`pose review-plan spec:<slug> --json --explain` in an isolated copy first.

Both profiles match declared surface, capability, contract, infrastructure or
governance delivery targets. The high-criticality profile additionally selects
`high` and `critical` explicitly and raises independence to `different-actor`;
an existing `mandatory-human` floor stays in force. They share three required
judgments: `assumption-integrity`, `design-causality`, `solution-proportionality`.
The last includes negative space and speculative extensibility. Matching both
profiles yields one instance of each judgment and adds no tools.

A target-free editorial scope receives no extra obligation, including in a high
component; a governance target with a Markdown entrypoint still matches. Missing
metadata remains diagnostic, not proof of low risk. See the authority contract
below for verified identities.

### Bands and the declared forecast

`review-plan` reports a `band` (`baseline`, `elevated`, `critical`) and one
`bands` entry per reason, each naming the `trigger` (the selector facts that
matched), the `basis` (`declared`, `observed`, `policy` or `unknown`), the
`source` where the fact is readable, the `policy` ref that made it consequential
and the `obligations` it produced. A criticality of `high`/`critical`, or a raise
of reviewer independence, makes an entry `critical`; another matched overlay makes
it `elevated`. An adopted overlay that could not decide a component — metadata
missing, or a selected field declared empty — yields a `band: unknown` entry with
no obligations: uncertainty is shown, never charged, and never read as low risk.

`projection` resolves the same plan over declared scope alone, labelled
`declared-forecast`. When delivery provenance attributes more scope than the spec
declared, `scope_expanded` is true and `observed_components`, `added_profiles`,
`added_criteria`, `added_tools`, `raised_independence` and `raised_band` say which
obligations only the observation produced. Each component also carries `origin`
(`declared`, `observed` or `declared+observed`).

Both are derived from the fields the plan already resolved, through the same
selectors and composer — there is no second policy engine — and neither enters
the plan digest. Publishing them therefore adds no obligation and supersedes no
sealed review.

### Observed structure and causal mapping

Declared metadata is the author's account of a change; it is a good first trigger
and a poor last one. Adopt `structural-materiality@1` and a profile also selects
on what the subject was observed to do, read from both sides of the sealed
subject. `structural_kinds` composes conjunctively with the other selectors, and
its vocabulary is closed to the kinds a detector can observe as material:
`dependency`, `component`, `delivery-metadata`, `governance-contract`,
`public-contract`, `submodule`.

Materiality is bounded on purpose. A transitive dependency, a lock file, a rename
and an unreadable manifest are all observed and all reported, and none is
material: the first two are consequences rather than decisions, a `component`
whose action is `changed` only restates the manifest edit beside it, and an
unknown reading is uncertainty, which `structure.unknown` shows and never charges.
The validation matrix is read by check: a change that only appends checks under
names the matrix did not carry is reported as one `validation-check` fact per
check and not charged, because registering a check strengthens what runs; any
other change to the matrix, including an added check that reuses an existing
name, stays a material `delivery-metadata` fact.
Each path is compared over what the scope's own commits did to it, not over the
subject's `base..head`: a range spans every commit between the first and the last
attributed one, so its diff also carries what other specs and releases changed in
between. The sealed subject records, per path, the blobs at the ends of each
uninterrupted run of attributed commits (`subject.attribution`), which keeps the
reading content-addressed. A run that includes a commit whose `POSE-Spec:`
trailers also name other specs cannot be split by commit; its facts carry
`shared_with`, and the plan warns that the reviewer should map the fact if this
scope made the change, or answer its mapping `not-applicable` with the reason.
A bundle sealed before this, or where Git cannot answer, is compared over its
range as before, and `range_observations` says whether that range is contaminated.
Nothing is resolved at all unless an adopted profile selects on structure, so a
repository that did not opt in pays nothing, not even the Git reads.

Unlike the band summary, the material set enters the plan digest: a criterion that
answers for observed structure owes one answer per fact, so gaining a fact makes a
sealed review stale instead of silently owing more.

A criterion declaring `requires_structural_mapping` carries that obligation, and
the profile — not the engine — says which one. Under the `structural-causality`
contract, passing it requires one `mappings` entry per material fact: either a
`basis` naming a requirement or constraint, or an assumption or decision that
reaches one, or an explicit `missing-evidence`, `not-applicable` or
`accepted-risk` with a rationale. Those three are kept apart because "we have no
evidence yet", "this does not apply" and "we accept this risk" are three
statements a single blank used to hide. Record them with
`pose review attest --mapping <criterion>|<delta>|<basis-or-disposition>|<why>`.
An approving attestation that verify would reject is refused before it is
written, and the refusal lives in the domain writer every channel shares: the
Store, `pose review attest` (preview, `--apply`, `--sign` and `--envelope`),
`pose review auto-attest --apply` and the MCP `pose_review_attest` tool all get
the same typed refusal, with each reason the verifier gives, and the attempt
writes no attestation, bundle, supplement or event. The writer completes the
canonical identity first, judges the bundle's sealed gates plus the live
signing and trust requirements and the time of the new operation, and refuses
the approval of a bundle that a newer seal superseded or that no longer
represents the current inputs. A trusted signature over invalid criteria still
verifies its identity, but is never written as an approval; the MCP preview of
an envelope returns `verify_blockers` and a refused apply returns
`error_code: review_approval_refused`. A `changes-requested` or `rejected`
attestation is an audit record: it is written without meeting the approval bar,
and still needs the proof its channel requires. Records persisted before this
are judged as they are, never rewritten.

The engine checks the namespace, the existence and the reach to a requirement —
pointing at a decision that reaches nothing states a choice without the
requirement that pays for it — and never checks whether the causal claim is true.
That is the reviewer's judgment. Disposing the criterion `not-applicable` while
the subject carries material facts is refused: an observed structural change is
not inapplicable, it is unmapped. Bundles sealed before the contract existed never
list it and keep their verdict.

Adopting `causality_closeout_version: 1` in the review policy stamps a further
contract, `causality-closeout`, on new bundles and seals the band and the
contract-node digest of each spec in scope, so a material R/A/D change makes the
review stale. Under it a mapping to an invalidated or withdrawn assumption, or to
a withdrawn decision, is refused; a `mapped` answer needs its own rationale, and
one reason pasted across three or more facts on the same basis is refused as
disproportionate; `accepted-risk` needs an owner and a review date
(`--mapping <criterion>|<delta>|accepted-risk|<why>|@owner|YYYY-MM-DD`) and never
waives a public or governance contract; `not-applicable` is refused while
structural coverage is unknown; and an elevated or critical band with material
facts but no criterion answering for them is refused, without requiring a human
reviewer. Bundles sealed without the stamp keep their verdict.

Adoption can be dated so it applies to the work that starts after it.
`causality_closeout_adopted_at: YYYY-MM-DD` stamps the contract only on a scope
with a spec created on or after the date; a scope whose specs are all older is
sealed without it and the bundle says why. `overlay_adopted_at` does the same per
overlay — `{"structural-materiality@1": "YYYY-MM-DD"}` — so adopting an overlay
does not charge its criteria, or a structural mapping, to work already under way;
a skipped overlay is named in the plan's explain trail and costs no Git read. A
spec without a creation date is never exempted, and an undated overlay applies to
every scope it selects.

### Protected policy baseline

A diff that changes the review contract cannot be the authority that approves
itself. When the reviewed scope touches `.pose/governance/policy/` or `.pose/governance/review-profiles/`,
the obligations are resolved a second time from the contract
as it stood at the change set's resolved base, and whatever the diff weakened is
restored for that review: the stricter reviewer independence, a criterion the diff
dropped (re-added with a `protected-baseline:` provenance), and a criterion the
diff softened from required to optional or from judged to collected. Restoration
is one-directional, so a baseline weaker than the diff changes nothing. Those
two directories are the contract — policy and profiles carry their own schema
versions — while rule bodies stay outside the gate, because it is the criterion
contract that is compared.

`policy_baseline` reports `protected`, the `revision`, the contract `paths`, the
`weakened` contract changes observed — including `allow_approved_with_reservations`,
`require_signed_attestations`, `identity_assurance` and `component_aware` — and the
`restored` obligations. A contract change whose base revision cannot be resolved is
reported unprotected, with a warning and an `unknown` band: POSE states that the
review is unprotected rather than implying it was protected.

Two cases used to make a contract change unreviewable, and no longer do: a diff
that sets `enabled: false`, and a diff that removes or breaks the profile the
policy points at. Both now resolve the plan from the protected contract and record
the weakening. Adopting a weaker contract stays possible; approving it under the
weaker contract does not. Restorations reach the plan digest through the criteria,
the independence and the explain trail, so a protected plan has its own identity.

## Verified review authority (ABM)

When a review policy sets `identity_assurance` to `verified` for a scope kind,
`agent:`/`human:` prefixes remain labels only. The attestation must carry a
`ReviewAuthorityClaim` signed by a trusted Ed25519 envelope, bound to the exact
bundle digest, project audience, reviewer principal and executions required by
the review plan. A human role also needs a dedicated authority grant. Existing
bundles without this sealed gate remain auditable in `declared` mode; POSE does
not infer cognitive independence or require Harne8 for offline review.

A claim carries two bindings, both read from the protected review policy and
never from the environment. `project` must equal `authority_project`, the project
id the decision governs; `audience` must equal `authority_audience`, the verifier
installation the claim is addressed to. One installation can serve several
projects, so the audience alone would let a claim issued for one of them satisfy
another; verified assurance therefore requires both keys, and each mismatch is
refused with its own reason. Action-request claims under `verified` follow the
same rule.

Every review surface discloses what its record proves. `review-plan` prints the
identity assurance in force; `review verify`, `review-check` and
`closeout-check` print one assurance line and carry an `assurance` object in
JSON with three separation readings kept apart: `separation_required` (the
plan), `separation_declared` (what the record's identity strings say) and
`separation_verified` (what a signed claim bound to the bundle established, or
`not-verified`). Under `declared`, `human:` and `agent:independent-` are shown
as declarations. `cognitive_independence` is always `not-observable`.

Attribution is recorded apart from identity. `pose review attest` accepts
`--prepared-by`, `--concluded-by`, `--confirmed-by` with
`--confirmation-mode adopted-conclusions|authorized-operation`, and
`--applied-by`; none of them is ever filled from `--reviewer`, and a
confirmation is bound to the digest of the exact decision, criteria, tools and
findings written. Adopting conclusions and authorizing an operation render
differently, and a confirmation is `verified` only when a verified authority
claim names that human. Records written before this carry no block and render
as `legacy-undifferentiated`. `pose review attribution-supplement` clarifies an
existing record by reference, append-only, and cannot add a confirmation.

### Historical review claims and criterion reuse

Review assurance discloses `temporal`: signed issuer-asserted `attested_at`,
claim validity at that historical time, current claim validity and current pin
trust. These fields never establish observed historical authorization. Expiry
is inclusive at equality, no TTL is imposed, and second-resolution historical
timestamps retain their bounded precision. New operations use their own time;
expired approving writes are refused before artifact creation. Current pins and
human grants remain the revocation boundary, including after key rotation.

`reused_from[].mode` can be `verified-source` or `current-reaffirmation`. The
former validates source proof, bundle bindings, sealed criteria, decision,
findings and recursive provenance. The latter records a current passed judgment
with a conclusion and keeps its source reference. An absent mode preserves
legacy behavior and is disclosed as `legacy-reaffirmation`, without a verified
historical-pass claim. Verify, review-check, closeout, CLI and MCP consume the
same domain result. Source traversal is operation-local: 16 levels, 32 distinct
attestations, 128 edges and 16 MiB of source files. A cycle, unreadable source or
exceeded budget is inconclusive and cannot satisfy verified-source.

This additive contract is classified for a minor release. It adopts no policy,
rewrites no historical record and creates no receipt retrospectively.

### Action lifecycle authority

An answer proof authorizes its answer only. New waiver, cancellation and supersession events carry `lifecycle_version: 1`. Under verified action policy they require an operation-bound SSHSIG (`pose-action-lifecycle`) or a trusted issuer's schema-2 action claim. MCP always requires this proof. Both supplied emitters must verify; human presence follows the current explicit channel scope.

Use `pose action waive` for a recipient/role authority's dispensation, and `pose action cancel` only to withdraw the requester's own question. Cancellation does not waive an independent producer's condition. With declared local policy, these operations remain declared and are disclosed as such. Unsigned legacy lifecycle events remain labeled legacy; they cannot dispense a condition under verified policy. Reads reverify signatures and issuer bindings at the recorded historical acceptance time, using current issuer trust pins. They do not prove historical role membership or hardware provenance.

Preview a lifecycle operation with the usual request digest, expected revision, idempotency key and reason. The JSON preview returns the exact statement. Sign it through `--sign` / `--signature`, or pass a schema-2 `--claim` file. Offline statements use `pose action statement <act-id> --operation waived|cancelled|superseded --actor <principal> --expected-revision <n> --idempotency-key <key> --reason <text>`. Supersession statements also need `--successor-id` and `--successor-digest` from the replacement preview. The signed claim binds `operation`, `expected_revision`, `idempotency_key`, `reason`, `successor_id` and `successor_digest`, in addition to the existing request/project/audience/principal/time fields; schema-1 answer claims cannot authorize retirement.

Preserve the preview's `requested_at` using `--requested-at` (CLI) or `requested_at` (MCP); it is validated as RFC3339 and keeps successor identity stable while signing. This timestamp is request metadata, not authenticated wall-clock provenance. Opening a replacement with `--supersedes` requires the predecessor's requester or recipient authority. With verified policy, pass `--authority <project-relative JSON>` containing actor, request_digest, expected_revision, idempotency_key, reason and signature or claim/envelope, plus the exact successor_id/successor_digest returned by the open preview. MCP `pose_action_open` accepts the same `authority` object, always with proof. Creation alone never grants authority to retire the predecessor. Authorization is checked before creation and again under the predecessor journal lock. An authorized replacement can be opened but not retire the predecessor if an intervening revision/policy change prevents the append; the error names the partial opening. Cross-journal recovery belongs to B10.

MCP `pose_action_resolve` defaults to `operation: answered`; `cancelled` and `waived` require a reason and return a lifecycle statement in preview. Arbitrary actor `invalidate` calls are refused. Subject-change invalidation is derived by the engine from the original and current material digests; transfer invalidation remains a governed engine path. These observations do not require a new human signature and never grant waiver authority. No policy, issuer or consumer pin is adopted automatically. The stricter authorization semantics require release compatibility review before publication.

### Action recovery and preflight

Preview `pose action resolve`, `cancel`, `waive` and replacement `open` through the same readonly domain admission as apply. Invalid actors, roles, options, request digests, revisions, projects and states are refused. Missing identity/presence proof is disclosed as `proof_pending: true` with `acceptance: not-certified`; no preview invokes a signer or certifies future acceptance. Apply repeats current authority, proof, state and revision checks under the journal lock. `pose action statement` checks answer admissibility before emitting bytes for an old material subject. An identical semantic idempotency key/payload records no second decision; a conflicting payload is refused. A renewed valid proof may acknowledge the same semantic decision without replacing its historical event.

`next_step` in request views, presentation, obligations, readiness restrictions and closeout diagnostics, and `next_steps` in Attention, distinguishes `answer`, `replace-request`, `repair-subject`, `remediate-or-waive`, `resume-supersession` and `repair`. These are instructions and requirements, never proof of authority or automatic effects. An invalidated request requires a materially updated replacement via `pose action open --supersedes`; missing material needs repair. Decline remains pending: remediate or obtain an authorized waiver with `pose action waive` / MCP `pose_action_resolve` (`operation: waived`). Repeating identical material with a new timestamp or lineage is refused. Material digests detect declared content changes; they do not judge whether rewritten text constitutes adequate semantic remediation. A satisfied answer is not asked again. Partial recovery offers the same prepared `open`, never an answer against an old digest.

Supersession reserves one immutable intent in `.pose/execution/actions/supersessions/<predecessor>.json`. Preserve `requested_at`, predecessor revision/digest, successor ID/digest, retirement idempotency key, actor and reason for retry. `pose action open` / MCP `pose_action_open` resumes the same intent, checking current authority/proof before the remaining retirement. A competing intent is refused. The predecessor journal lock is nonblocking and held through reservation, successor creation and retirement; the writer takes no second journal lock and makes one attempt per call. Recovery phases are `reserved`, `successor-opened`, `complete` or `repair-required`; incomplete incoming/outgoing links stay restrictive. A successor cannot become a new predecessor before its incoming retirement completes. Both records remain visible until convergence. Completed retries acknowledge recorded history rather than applying another effect.

Intent files are regular, project-local, schema-checked and bounded to 64 KiB. A partial intent or journal requires explicit inspection/repair, including the missing identity/revision/material data; no command silently truncates, discards a reservation or retries forever. Lock contention and append/Sync errors retain the phase and original journals. Command refusal has `audit_persisted: false`: it is a diagnostic, not a journal `refused` event, and changes no legitimate question revision or idempotency history. Existing historical events remain readable. Upgrade all writers sharing the journals before adoption; older writers cannot enforce the intent reservation. This breaking behavior needs compatibility review before release; no policy, issuer or consumer pin is adopted.

### Amendment history before close

The first non-baseline `pose amend` on an empty history copies the valid completed atomic start baseline before recording the requested change. It uses the recorded hashes/state/relations, not edited text; the new baseline event records the current declared author/time, not past approval. Schema 1 keeps R nodes only; schema 2 requires `contract_nodes_version: 1`. An invalid or incomplete start refuses the append. No start means legacy behavior; an existing journal is never silently repaired. Explicit `--baseline` continues to snapshot the current state.

Amend and close share the per-spec lifecycle lock. The append writes baseline then change and calls Sync; failures are reported without truncating or rewriting history. A partial or malformed journal requires explicit inspection/repair. `lint-spec` warns about pending amendment findings on `in-progress` specs and rejects them on `done`; `pose close` checks the same history before transition and under lock. No history remains opt-out; no policy is adopted automatically.

### Terminal closeout verification

Lifecycle `done` records the transition; terminal verification reads the applicable review contract and current opted-in amendment/action/federation gates. `pose closeout-check`, `pose close --plan` and MCP `pose_closeout_state(include_plan=true)` share that verifier.

A done plan exposes `lifecycle_done`, `verification` with `verification_basis` and `limitations`, and `next_action`; historical pipeline steps are `not-run`, not inferred as executed. `verify` reports the current query's verdict. `pose_closeout_state(include_plan=true)` also returns a typed `handoff` when the plan has steps left and nothing blocks it: the `pose close --apply --digest <full plan digest>` invocation as structured arguments, the arguments the performer still owes (`required_inputs`, the `--reviewer` identity when a mechanical attestation is pending), the project the caller selected (by its logical id and the digest of its root, never a path), the digests it was computed from, the authority it needs and when it stops being valid; it executes nothing and is not an approval (no handoff is returned for a plan that is terminal, blocked or on an unknown read view).

Every MCP tool has a declared route class (domain-direct, cli-wrapper, read-only-planning, admitted-write, external-handoff), and `pose_suggest` and `pose_get_followups` run the CLI command in process unless `POSE_EXECUTABLE` is set or the installed binary was replaced since the server started, in which case they are spawned.

Existing review cutoffs and sealed historical contracts remain applicable; a legacy exemption is disclosed without inventing an execution receipt.

For a done scope, `pose close --apply|--resume` is readonly: verified state returns `already-satisfied` with empty `steps_run` and `effects`, while missing required proof or invalid history returns blocked with a supported repair action. Neither outcome rewrites checkpoints, starts, amendments or lifecycle. Plain `pose close` also verifies instead of repeating the transition. An in-progress plan checks the existing amendment gate before sealing. No policy, review or historical receipt is created automatically.

### Adopt delegated review

Run `pose init` in a new project to receive an interactive delegation offer,
with yes as the default. Accepting it detects Codex and Claude CLIs on PATH
without executing them, creates their read-only profiles, and provisions a
project-specific native executor issuer outside the repository. Its pin grants
attestation signing only, never human authority. The decision is enabled last.
No supported CLI, a refusal, EOF or non-interactive init leaves an explicit
`delegated_review: false`, without an agent policy or signing key. Existing
instances are preserved; `pose update` only suggests adoption.

For an existing project, configure `.pose/governance/policy/delegation.json` with a
review-capable agent, an explicit executor, `provenance.trust` set to
`executor-attested` and `conclusions.issuer`. Pin that exact local issuer for
attestations and bind `authority_project` to the declared project and a nonempty
`authority_audience`. Inspect `pose adopt delegated-review`, then apply with
`--apply`. The command validates the signer and records the adoption date.
`pose adopt delegated-review --off --apply` records an explicit disabled
decision and date while preserving issuers, pins and execution history.
`--decline` and `--defer` record configuration decisions; they do not implicitly
change the review policy.

The B17 signed-run-proof barrier stays live: adoption can invalidate an old
prefix-only approval under current verification without rewriting its record.

An adopted capability requires a verified run at the plan's reviewer floor:
another vendor or model by default, or a separate session of the same model
where `reviewer_floor` in `.pose/governance/policy/review.json` sets `session` (see
**Reviewer independence levels**). When automatic routing cannot reach that
floor, the engine opens a maintainer action request instead of weakening the
plan. A mandatory-human plan also escalates. Besides a declared floor, an
explicit disabled decision lets new different-actor plans use
same-actor-separate-execution, disclosed as `delegated-review-disabled` in the
sealed plan, attestation, verification and closeout. Legacy omission retains its previous behavior; mandatory-human and a
stronger protected baseline remain stronger.

For an agent review of the change that disables an adopted baseline, the
sealed plan retains `delegated_run_proof_required`. Independent routing and
automatic verified conclusion remain available for that protected review only;
unrelated off-capability work stays off. A reviewer prefix alone cannot approve
the disabling change.

If init fails after saving the agent policy or key, preserve those artifacts,
inspect the reported publication state, finish pinning that issuer and retry
`pose adopt delegated-review --apply`. A durability-unconfirmed publication
requires inspection before retrying. An enabled decision never proves a vendor
receipt, human identity or cognitive independence. Use the
[pose-delegate skill](.agents/skills/pose-delegate/SKILL.md) to select review
versus task and follow native next actions.

### Delegated executions (`pose delegate`)

`pose review` governs the subject (bundle, brief, attestation, verify); `pose delegate` governs executions.

An **agent** is a CLI profile configured in `.pose/governance/policy/delegation.json`; a **run** is one execution; an **attempt** is a run and its continuations; a **thread** is the rounds of one scope. `pose delegate review`, `adjudicate` and `smoke` run the sealed bundle's generated brief on a disposable worktree at the sealed commit with read access only, under the attempt ledger and containment below; any other `--access` is refused.

The agent never records an attestation: the engine records the conclusion of a completed review run only as the conclusions of delegated reviews below describe.

Without `--agent` (or with `auto`) routing chooses among the agents of the purpose: first by `routing.prefer` (default `opposite-vendor-of-implementation`, in the order the policy declares its agents), then by the steps of `routing.on_unavailable` (default `same-vendor-other-model`, `wait`, `same-model`). `wait` applies only when every earlier candidate is limited with a known reset within `routing.max_wait` (default 5h) and starts the run after the first reset, without polling.

The implementation routed against is the identity the bundle sealed; for a bundle sealed before bundles recorded it, the policy's `provenance.implementation`, else `--lead`.

An agent named with `--agent` bypasses routing and warns when it shares the implementation's vendor.

Every run records the decision (`routing`: the candidates, why each was skipped, the step taken) and `independence_achieved` (`different-vendor`, `different-model` or `same-model`); with no agent available the run does not start and the error carries the decision. `--label` names the run, `--lead <vendor>[/<model>]` declares the implementation when the bundle records none, `--dry-run` prints the resolved agent, purpose, access, working directory and argv (authorized credential values redacted) and reserves nothing, and `--json` prints one versioned document (`pose.delegate.run/v1`, `plan/v1`, `ls/v1`, `cancel/v1`, `agents/v1`, `error/v1`), usage errors included.

On `ls`, `resume`, `cancel` and `agents` the same flags select: a run or an agent that does not match is not listed, or is refused when named; `--dry-run` changes nothing anywhere.

Messages follow `POSE_LOCALE` (`en` or `pt-BR`).

A run reference is a run id, an attempt id, a label or a session prefix of six characters or more; an ambiguous reference exits 2 and lists the candidates.

**Settings reference.** Every project setting — its values, limits, interactions with other keys and when to change it — is documented at <https://docs.harne8.com/POSE/settings/>, a page generated from the engine's settings registry; `pose settings` shows each key's current value.

**Implementer self-review.** `review.self_review` in `pose settings` (default `until-clean`; `off` skips it) makes the feature, bugfix and refactor workflows ask the implementer to review its own work and fix what it finds, before the seal or the wait for a batch and again after each correction a separate review asks for. `pose review self <spec>` lists what a pass answers with evidence: the requirements, the plan's criteria, the attributed files, the findings the previous round left open, the recurring defect classes and what a seal would already refuse. It needs no sealed bundle and writes nothing. Each cycle is recorded as one line of the spec's Execution log:

```
- self-review: at=2026-12-31T22:10:00Z session=same passes=3 findings=5 fixed=4 stop=clean
```

`session` is `same`, `new` or `unknown`; `stop` is `clean`, or `stalled` when the passes stopped converging and a person was asked. A cycle approves nothing: no seal, attestation or closeout reads it, and it leaves the review subject's digest unchanged. `pose review self --report` compares the delegated review rounds of the specs by session kind and with those that recorded none. A record made after the seal of the first round is reported apart.

**Reviewer independence levels.** A delegated review reaches one of three levels against the implementation, strongest first: `vendor` (another vendor), `model` (another model of the same vendor) and `session` (the same model in a session other than the one that sealed the bundle, proved by the run's session digest; pair review across sessions is allowed).

Another vendor is preferred, not required. `reviewer_floor` in `.pose/governance/policy/review.json` sets, per scope kind, the weakest level that approves; `review.independence_default` in `pose settings` (default `vendor`, refused below a declared floor) is the level routing tries first, descending one level at a time to the floor and never below it. `pose delegate review` and `pose review batch run` take `--independence vendor|model|session`, which only raises the level for that dispatch and is then its floor too. `pose delegate agents --json --lead <vendor>/<model>` shows the levels, the default, the floor and the level each agent reaches; the review assurance states the level a run reached.

A run-backed review attestation, at `schema_version` 2, states that level in its run reference (`reviewer_level`: `vendor`, `model`, `session` or `unproved`), signed with the rest, and verification refuses an attestation whose stated level differs from the level its run's proof establishes; version 1 attestations, which state none, are still read.

**Review groups.** `pose review groups` proposes groups of related scopes and the command for each; `pose delegate review --group <name> <scope>...` runs the scopes given, in order, as one group in that process.

From the second member on, each round continues the session of the member before it when the agent is the same and the session can be resumed; otherwise it opens a new session and the run says why.

A member whose continuation the agent refused is reviewed once more in a new session, within the attempt ceiling.

A session continued across scopes belongs to the invocation that runs the group: another process never continues it (an ordinary later round of a scope may still resume that scope's own session, which no other scope continued), a member run on its own with `--group` records the group and opens its own session, and an interrupted group is reviewed again by running its command again.

A signal stops the group: members not started are reported as such and the exit is 130.

Every proposed group, from `pose review groups` and from both forms of `review.batch_grouping`, holds at most `review.batch_group_max_members` members (integer, minimum 1, default 6); a cap that cannot be used is reported and the default applies.

When the run's resolved parallelism is larger than the number of groups, `pose review batch prepare` splits the largest group in two, members kept in order, until the groups reach the parallelism or none has more than one member; each part records `split to fit N workers`, shown in the batch record and in `pose review batch status`.

**Parallel batch groups.** `pose review batch run` dispatches up to `review.batch_parallel_groups` groups at once (default 1; `pose settings set review.batch_parallel_groups <n> --apply`, or `groups` for one dispatch per group the batch was divided into); `--parallel <n>` lowers it for one run and is refused above it. With more than one group at once, every group is prepared before the first starts, each dispatch is its own `pose` process in the batch worktree, and conclusions, record commits and closes happen after the dispatches end, one group at a time in group order. With one (the default), the groups go one at a time: each is prepared, dispatched, concluded and its records committed before the next is prepared. A usage limit in any group keeps the groups not yet started from starting; the ones under way run to their end. `pose review batch status` shows `parallel` and the groups `running`.

**Dispatch by policy.** `pose review batch dispatch` shows whether `flow.policy` asks for a review of the finished specs, and what it would do; only `--apply` does it, and nothing runs it on its own. `batched` is due at `gates.batch_ceiling` finished specs, past `flow.batch_max_age_days`, or for a spec with a priority at or under `flow.dispatch_priority`; `continuous` is due while any finished spec waits; `sequential` never is. An open batch is continued first. When its base moved and no reviewer has seen it, it is discarded and validated again on the current base; when a review had begun, that review is settled and nothing else of the batch is dispatched. Calling again after an interruption resumes the run and adds no attempt.

**Convergence rule.** Check `convergence.blocks` and `accepted_risk_severities` in the adopted policy. If `pose review batch status` returns `wait`, let the reviewer finish and check status before resuming.

A project opts into the rule by declaring `convergence` in its review policy; the shipped policy does not, and without it no rule is written into the brief.

Its `convergence.blocks` says what blocks an approval: `high-or-contract` (the default when `convergence` is declared without `blocks`: a high finding, or a medium one that breaks a stated requirement or a public contract with a concrete scenario), `high`, or `any`.

The rule is written into each reviewer's brief of a project that declares it, which also asks, for each follow-up, the change suggested and whether it is small and within the scope.

What the rule makes a follow-up must be accepted as risk: `pose check` refuses `high-or-contract` or `high` unless `accepted_risk_severities` holds `low` and `medium`, and `any` unless it holds `low`, since a low finding is never a blocker. `convergence.confirmation_after_round` (a round number; 0 or absent never confirms) opens confirmation rounds from that round on, in which a medium finding that is no regression is a follow-up under any rule: with it set, `pose check` refuses every rule, `any` included, unless `accepted_risk_severities` holds `low` and `medium`.

A non-blocking finding is not deferred for being low or for citing no requirement.

A follow-up never becomes a dismissal: the lead judges each one on its merit, fixes now the ones worth it whatever their severity, and decides the rest `wait` with a reason of its own; `pose review batch status` repeats this and names a member whose review asked for changes with no blocker.

A schema-2 agent may opt in to `review_profile.command` and `review_profile.resume_command` for governed review only. Omission preserves its existing read adapter; tasks, adjudication and smoke keep their commands. A resumable agent must declare the profile's resumed command with `{session}`. Once selected, failure never falls back to the read or task profile. The selected commands remain bound by policy/provenance verification. Older strict parsers reject the new field. The configured Claude event codec canonicalizes repeated typed init records only for the same parsed session identity before session recognition. Different identities and generic regex ambiguity are still refused; raw provenance/redaction and limit/reset channels retain the original bytes.

The sandboxed Claude review profile that pose-dist qualified for its own reviews uses safe/restricted mode, Read/Grep/Glob/Bash only, mandatory shell sandboxing (`failIfUnavailable:true`, `allowUnsandboxedCommands:false`), and a read-only sealed source tree.

Both fresh and resumed wrappers require bubblewrap, socat and jq on Linux (jq remains required on macOS), with installation advice on refusal.

Go cache/temp writes go to private operation-owned scratch outside the checkout; the existing module cache is read, and unavailable downloads/tests that write into source can fail.

The profile instructs the reviewer to run `go clean -cache` as its final Bash command inside the sandbox; the engine independently retains incomplete cleanup as a failed run under its unchanged limits.

Never clean an adapter-controlled cache outside the sandbox: a test can replace its path with a symlink.

This qualifies Claude's shell subprocess boundary, not isolation of the trusted Claude executable or arbitrary credential reads.

Checkout integrity checks still apply.

Installing engine code does not adopt the profile in another instance; copy and qualify its explicit policy block before use.

The wrapper also denies the resolved physical Git common directory, because Claude auto-allows it for worktrees.

For this opt-in profile, POSE prepares only empty `.claude/.cc-writes` directories at the disposable checkout root and declared components before taking its integrity snapshot; added files and all later mutations still fail.

Final sandboxed cleanup includes leftover `go-build*` directories directly under GOTMPDIR after all jobs finish.

`pose delegate ls` lists attempts by their latest run with state, purpose, agent, label, turns, age and last step — for an interrupted run also its cause, whether a partial draft exists, the reset instant and the time left — and the runs in progress with the liveness of their process. `pose delegate cancel <run>` stops a run in progress; it is recorded `failed` with the cause `cancelled`, and its attempt stays consumed. `pose delegate agents` lists each agent with vendor, model, whether its CLI is on the path, the reset instant of its last recorded usage limit and the state routing reads: `available`, `limited until <instant>` (its last run hit a usage limit whose reset is ahead), `missing` (its CLI is not on the path), `unknown` (the run history could not be read whole) or `probe-failed` (its optional `probe` failed within its bound).

Availability is read from the path and the recorded runs; only a configured probe runs anything. `pose delegate review|adjudicate|smoke --detach` starts the run as a process of its own, in a session of its own that survives the caller's terminal, and returns at once with the attempt (a run reference) and the path of its log; a run whose route must first wait for a usage-limit reset is not detached. `pose delegate wait <run> [--timeout <d>] [--json]` is a plain foreground process that ends when the run does and prints one line — run, state, decision, resumable flag, reset instant — with the exit code `0` approved, `10` changes requested or rejected, `20` failed (a completed run with no decision too), `30` interrupted, `40` stalled, `50` the wait timed out, and `2` for a usage error; every waiter is released, a run already ended returns at once, and killing a wait leaves the run running.

The process running an attempt rewrites a heartbeat in its marker every 10 seconds; a run whose heartbeat is older than three intervals and whose process is provably gone is recorded `stalled` by the first reader, through an exclusive claim every reader then agrees on, and `ls` shows each running run's heartbeat age. `pose delegate watch [<run>|<label>]` shows an attempt as one task: the runs it recorded are replayed with a marker where a run resumed another and the interrupted run naming the run that continued it, then a running attempt is followed through the normalized, redacted events its process writes as they come, until the record is published; `--no-follow` prints what exists and exits, `-v` adds the tail of each tool's output (`--lines <n>`, default 12) and `--json` prints NDJSON.

With no reference it follows the only running run; at a terminal it otherwise opens fzf with a preview of the run under the cursor refreshed every `--refresh <d>` (default 2s, 0 turns it off), or a numbered menu without fzf; outside a terminal an absent reference exits 2 and lists the candidates.

Colours appear only on a terminal and follow `NO_COLOR`.

A live event is redacted with the credentials and the session references the stream has declared so far; the events bound to the record are derived again from the whole transcript. `on_terminal` on an agent (or else on a purpose) is a command run once after a run ends, with only `POSE_DELEGATE_RUN` and `POSE_DELEGATE_STATE` in its environment, the run directory as working directory, its own process group and a bound (`timeout`, default 30s, at most 5m); its failure is recorded beside the run, shown by `ls`, and never changes the run's state. `pose delegate handoff <run> --to <agent|auto>` continues a run that stopped interrupted or failed, short of a conclusion, with another agent under the same attempt and its continuation budget, which is the `resume.max_resumes` and `max_wall_time` of the agent that opened the attempt (3 and 60 minutes by default) whichever agent continues it, so changing agents never widens it; a completed run, the same agent and a run already continued are refused, and a run handed off is no longer resumed.

Its brief is the predecessor's generated brief followed by a labelled section: the predecessor's partial final message and the commands it ran with their exit status, paired by the call identifier the agent's stream records and otherwise left unknown rather than guessed, each with its digest, quoted so no line of it reads as a decision, bounded at 16 KiB with the cut disclosed, and an instruction to re-verify.

Only the handoff run concludes.

The record binds the base brief digest and the section digest in `handoff_digest`, names its predecessor in `hands_off_from`, and a signed proof verifies the section against the predecessor's record. `--to auto` routes as the purpose does, the stopped agent excluded and unavailable ones skipped.

A foreground run or handoff that stops interrupted in a terminal offers waiting for its reset and resuming, handing off, or cancelling, which is offered even alone, and does nothing until answered; the stopping command's result, `ls --json` and `wait --json` carry the same ways forward as `next_actions`, each with its command, whether it is available now — judged by the planning its command runs, budget and wait bound included — and why not, and a `cancel` that leaves the run stopped. `watch` marks a handoff with `⇄` beside the `↻` of a resume. `pose delegate task <prompt-file|->` hands any task to another agent: the prompt goes on stdin in `--cd` (default: the current directory) with the agent's command for `--access read|sandboxed|write|full`; the default is `purposes.task.default_access` (read when unset), `full` is never a default and prints a warning naming what it disables.

A task's template places `{add_dirs}`, `{no_network}` and `{outside_git}`, filled from the agent's `add_dir_args` (with `{dir}`), `no_network_args` and `outside_git_args`; `--add-dir`, `--no-network` and `--effort` that the agent's template cannot carry are refused with exit 2, and `--no-network` with `write` or `full` too.

The final message goes to stdout and the agent's exit code is returned; `--json` replaces both with one document.

A task runs in the real directory: containment bounds its time and output, not its filesystem.

Its record (prompt, stream, error stream, normalized events, argv, removed variable names, exit code, label) is owner-only under the user's state directory (`$XDG_STATE_HOME/pose/delegate/`, where `XDG_STATE_HOME` counts only as an absolute path and `~/.local/state` is the default), or, with `--record`, in the `delegate-runs` directory of `.pose`.

The state directory may be reached through a link of the user's own; resolved, it and every directory above it must belong to the user or to root and be writable by no group or other user unless sticky, and `pose`, `pose/delegate` and the project's directory below it must be real directories of the user's that no group or other user can write; a task refuses to record or read anywhere else and names the directory (on Windows only links are refused). `--detach` starts a task as the review purposes start a detached run and returns its attempt, its log and the place of its record; a prompt piped to `task -` or `resume --prompt -` is read before detaching and written to the detached run through a pipe, never a file, and a refusal before the attempt is reserved returns the foreground's document and exit code.

A detached call keeps its log and hand-back in `.pose/review-private/supervisors`, which, with every directory up to the project root, must be the user's and writable by no group or other user, and whose root's ancestors must belong to the user or root and be writable by no one else unless sticky; the root is resolved once and only that resolved root is used, a caller whose current directory is gone is refused, and a project's private task history is keyed by its resolved root (records an earlier engine kept under a linked spelling are still read).

A detached call believes a hand-back only once a piped prompt is through and a run reserved the attempt it names.

A checkout that fails this can still run in the foreground; on Windows only links and non-directories are refused, and ACLs are not checked.

A task is never evidence: no review reader reads it, `pose review attest --run` refuses it by name, and `wait` returns 0 when the agent succeeded, with no decision. `ls`, `watch`, `wait`, `cancel`, `resume` and `handoff` work on tasks; `resume` without `--prompt` sends a default continuation message, with the agent's `resume.commands` for the task's access, and `--agent auto` routes against the launching session.

A task can also continue a session POSE never recorded, such as one a personal launcher opened, with `--session <id> --agent <name>`: the agent's resume command for the access runs with that session, the prompt optional, and the record says it continued a session without keeping it. `pose review dispatch`, `resume` and `status`, the aliases this surface deprecated, were removed: each exits 2 and names its `pose delegate` replacement.

`delegation.json` is schema 2: `agents` (vendor, model, `cli`, `events`, per-access `commands`, `effort`, `timeout`, `limit`, `session`, `resume`, `executor`, `containment`, `on_terminal`, `probe` — `command` and an optional `timeout` up to 60s, default 10s, with no placeholder), `routing` (`prefer`, `on_unavailable`, `lead_models` as `{vendor: model}` in lower case, `max_wait` up to 24h), per-purpose budgets (`purposes.<review|adjudicate|smoke|task>.max_runs_per_bundle`, `timeout`) and `env_unset`.

Command templates are argv arrays; `{output}`, `{session}` and `{effort}` are whole elements, never interpolated, and `{effort}` becomes the argv fragment of the agent's effort level.

An agent's own `max_runs_per_bundle` wins over the purpose's; a purpose's `timeout` wins over the agent's. `pose update` converts `reviewers.json` (schema 1) into `delegation.json` deterministically and removes it: each adapter becomes an agent whose `read` command is the adapter's command, a budget all adapters share moves to the review-path purposes, and every agent projects exactly the adapter it came from.

The converted file is archived outside `.pose/governance/policy` and named in `migrated_from`, so a run recorded before the conversion keeps its policy baseline while `delegation.json` is exactly that conversion; editing `delegation.json` ends that, as any policy change does.

The engine reads `reviewers.json` while `delegation.json` is absent and refuses when both exist.

A schema 1 adapter that interpolates `{output}` or `{session}` inside an argument (in `sh -c` code, for example) is not converted: `pose update` warns and keeps `reviewers.json` until the template passes the placeholder as a whole element.

```json
{
  "schema_version": 2,
  "agents": {
    "codex": {
      "vendor": "openai", "model": "gpt-6.1-sol", "cli": "codex", "events": "codex-jsonl", "timeout": "60m",
      "commands": {"read": ["codex", "exec", "-m", "gpt-6.1-sol", "{effort}", "-s", "read-only", "--json", "-o", "{output}", "-"]},
      "effort": {"default": "medium", "levels": {"medium": ["-c", "model_reasoning_effort=\"medium\""], "high": ["-c", "model_reasoning_effort=\"high\""]}}
    },
    "claude": {
      "vendor": "anthropic", "model": "claude-opus-5-5", "cli": "claude", "events": "claude-stream-json", "timeout": "60m",
      "commands": {"read": ["claude", "-p", "--model", "claude-opus-5-5", "--permission-mode", "plan", "--output-format", "stream-json", "--verbose"]}
    }
  },
  "purposes": {"review": {"max_runs_per_bundle": 3}}
}
```

The child process receives none of the parent agent's session variables (`CLAUDECODE`, `CLAUDE_CODE_*` session markers, `CODEX_THREAD_ID`, `CODEX_SESSION_ID` and the other names Claude Code and Codex set for their children), nor any name in `env_unset`, even when the containment allowlist names them; the run records the removed names in `env_removed`, never their values. An agent's `events` (`codex-jsonl`, `claude-stream-json` or `plain`) selects the parser that turns its redacted stream into normalized events — turn, message, tool call, tool output, usage limit, final message, error — kept beside the run's transcript as `<run>.events.ndjson` and bound to the record by `events_digest`. An agent that writes no `{output}` file has its draft taken from the final message its stream carries. A run in progress is known by a private marker under `.pose/review-private/active/`, which names its process the way a start lock does.

#### Retiring a personal launcher

A personal launcher — a script, skill or note of one person that runs another vendor's agent and follows its logs — retires once the parity check passes: `go test ./internal/cli -run 'LauncherParity|ActiveDocument' -count=1` in `pose-mcp`, registered as the `launcher-parity` check of the validation matrix. The distribution's parity matrix (`delegation-launchers.json`, in the POSE repository, not in an installed instance) maps every capability the delegation ADR lists for the launchers to the `pose delegate` command that replaces it and the tests that cover it; the check fails while a row has no command or test, names a test or a flag that does not exist, or the ADR lists a capability no row carries, and a second check fails while an active document, skill or help text names a replaced command or launcher outside a removal note. POSE never changes files outside the repository, so the operator retires the launcher:

1. Declare the agents in `.pose/governance/policy/delegation.json` from the launcher's own invocations: a command per access, `resume`, `limit`, `session`, `events`, `outside_git_args`, `add_dir_args` and `no_network_args`; `pose delegate agents` shows what was read.
2. Replace each use: a review with `pose delegate review`, an adjudication with `pose delegate adjudicate`, any other task with `pose delegate task`, a continuation of a run POSE recorded with `pose delegate resume` or `pose delegate handoff` (they reuse its agent, access and settings), a session the launcher left interrupted with `pose delegate task --session <id> --agent <name>` — passing the settings the launcher used (`--access`, `--cd`, `--add-dir`, `--effort`, `--no-network`), which POSE cannot recover from a session it never recorded; the run it records then resumes with `pose delegate resume`, reusing them — a background run with `--detach` and `pose delegate wait`, following with `pose delegate watch` and listing with `pose delegate ls`.
3. Remove the launcher from the `PATH`, and the skills, aliases and notes that tell a person or an agent to call it.
4. Keep its old run logs only as read-only history; POSE does not import them, and a review they hold stays what it was.

Historical records — ADRs, reports, roadmaps, changelogs, release manifests, done specs and knowledge — keep naming the launchers and the removed aliases as written.

### Delegated review attempts and history

`pose delegate review|adjudicate|smoke <scope|bundle>` reserves an immutable attempt before launching the configured agent. A completed run on the unchanged bundle requires an explicit `--reason <text>` for every further dispatch, including another agent or brief kind. Quota is re-read at execution and includes failed and reserved attempts; a preview is no future authorization. Concurrent calls compete for one ordinal slot and a loser refuses without launching or retrying. Reasons are one line, at most 2048 bytes; keep secrets and session identifiers out of them.

Reservations live in `.pose/execution/review-attempts/`, final receipts link the run, and the run's witness — kept beside its record in its bundle's directory, or in the run ledger of an instance not yet migrated with `pose migrate evidence` — witnesses exact run bytes and transcript digests. Every publication uses the exclusive synced publisher. New runs carry `ledger_version: 1`, `attempt_id` and the optional reason; legacy schema-1 runs retain their original identities, with no invented reservation or signature. An incomplete reservation, missing witness/run/transcript, inconsistent receipt, unknown record or exhausted read budget is explicitly incomplete. Inspect it; no automatic deletion, truncation, repair or retry occurs. Upgrade writers sharing these directories together. Run continuity and authenticated provenance remain separate deliveries.

`pose history-check --strict` detects missing or rewritten witnessed runs and Git modifications/deletions of tracked immutable run, ledger and attempt files, including staged or committed changes. History containing only delegated records is supported. Git/filesystem trust is required: erasing unanchored evidence and its witnesses cannot be proved from that same erased storage. No cryptographic append-only storage or vendor identity is claimed. Records are limited to 1 MiB, inventories to 10000 entries, run JSON reads to 32 MiB per operation, transcripts to 256 MiB each and 512 MiB per verification, and Git history observation to 8 MiB/30 seconds; exceeding a bound is unknown, never a clean truncated history.

`pose review verify` and MCP disclose scope-wide prior runs alongside the attestation, including earlier rejecting drafts. `pose insights` aliases `pose stats`; text, JSON, HTML and MCP `pose_insights` show runs per bundle, attempts, reruns and per-adapter declared draft approval rates. A time window limits counted events, while the full preceding history classifies reruns. Approval rate uses unambiguous completed, unsuperseded `decision: approved|changes-requested|rejected` drafts; ambiguous output, failures and stale runs are unknown. Legacy unreserved runs count as individual attempts without claiming a reservation existed. Draft labels and rates are not verified approvals and never apply an attestation or enable delegated-review automatically.

**Optional worktree runtime.** `pose runtime start` starts, detached, a runtime for this worktree; `attach` and `status` handshake with it, `stop` drains it (`--drain <d>`, default 5s) and says how many requests in flight finished and how many were abandoned, `restart` is stop then start, and `serve` runs it in the foreground (`--idle <d>`, default 30m, stops an idle runtime; 0 never does).

It is opt-in: no other command starts it, and every command runs standalone whether it runs or not.

The runtime is identified by the user, the canonical worktree (symlinks resolved) and the Git common directory, so two worktrees of one repository, or two users, never share one; the handshake compares the engine, build, protocol and schema as well and an attach from another engine is refused naming the field.

Its endpoint is a Unix domain socket (Linux, macOS) of mode 0600 in a 0700 directory owned by the user (`$XDG_RUNTIME_DIR/pose`, else `pose-runtime-<uid>` under the temporary directory, or `POSE_RUNTIME_DIR`), whose peer the operating system identifies before a byte is read; a link, a loose mode, another owner or a file that is not a socket is refused, and a socket nobody answers on is replaced.

There is no TCP and no token.

Slice 1 hosts no domain operation: it answers handshake, status and stop, confers no authority, signature or presence, and every restart has a new epoch, inheriting nothing.

On Windows, which has no named-pipe implementation here, `status` reports `unsupported` and every command runs standalone. `status` exits 0 for running, standalone and unsupported and 1 for an incompatible runtime; `attach` also exits 1 when there is nothing to attach to. `--json` prints the document `pose.runtime.status/1`.

**Hosted checks and the resident Git memo.** `pose runtime run [--envelope] [--timeout <d>] <command> [args...]` runs `review-check`, `closeout-check`, `artifact-check`, `surface-check` or `roadmap-check` in the runtime of the worktree when one is running, compatible and willing, and standalone in this process otherwise; the exit code and the output are the command's, and `--envelope` prints one document (`pose.runtime.run/1`) with them and with `via` (`runtime` or `standalone`), the `fallback_reason`, the typed `outcome` (`completed`; `error` when the command ran and ended but its output (over 2 MiB) is not sent back, with the command's exit code; or `unknown` for a deadline or a lost answer), the epoch and the memo hits.

The runtime refuses, before the command starts, one it does not host and a caller whose environment digest (the `POSE_`, `HARNE8_`, `GIT_`, `CLAUDE` and `CODEX` variables, `XDG_STATE_HOME`, `XDG_CONFIG_HOME` and `XDG_RUNTIME_DIR`, the locale, `HOME`, `NO_COLOR` and the user) differs from its own, so the caller runs standalone; a command that reached the runtime and whose answer did not come back whole, or whose `--timeout` passed, may have run and is never repeated standalone unasked: it exits 1 and says so.

The runtime runs hosted commands as the user that started it, in its worktree, with the output of a non-terminal, in the admission lanes described below; a command still waiting for its slot when its `--timeout` passes is refused, not started, so the caller runs it standalone.

A runtime also keeps, between commands, the output of the Git reads that are pure functions of object ids or of the commit HEAD named when they ran, keyed by that commit and the shallow state (256 MiB, least recently used first; not for a linked worktree): the second `review-check` of this repository took about 10 s against about 25 s standalone, with the same output.

The runtime admits hosted commands in two lanes, each with its own slots and a bounded queue: `short` (`surface-check`, about 10 ms on this repository) and `heavy` (the other hosted commands; `roadmap-check <slug>` takes minutes here), 2 and 1 slots by default and queues of 16 and 4; `pose runtime start|serve` take `--short-slots`, `--heavy-slots`, `--short-queue`, `--heavy-queue` and `--memo-mib` (default 256).

A short query is not queued behind a heavy check, and a command that finds every slot of its lane busy and the queue full is refused before it waits and runs standalone. `status` and the handshake carry, per lane, `<lane>_slots`, `_queue_limit`, `_queued`, `_running`, `_admitted`, `_refused`, `_wait_ms_total` and `_wait_ms_max` in `metrics`.

A measurement of the runtime on a real repository, with its thresholds fixed before the numbers, is `POSE_RUNTIME_MEASURE=<file> go test ./internal/cli -run TestMeasureTheRuntimeOnTheRealRepository`; its report is under `.pose/knowledge/reports/`.\n\n**Review rounds.** The rounds of a scope are its sealed bundles that a completed delegated review concluded on, in the order those runs ended; `pose review verify`, `pose delegate ls` and `pose insights` show the round.

From round 2, the generated brief (template `review-brief/2`; runs briefed with `review-brief/1` still verify) carries a `Previous round` section built from the ledger: every open finding with the identifier it keeps across rounds (`R<round>-<id>`), its severity, disposition and location, the previous run and its draft digest.

The reviewer's draft is the fenced code block whose info string is `pose-draft`: JSON with `schema` `pose.review.draft/v1`, `decision` and `findings` (`id`, `severity` high|medium|low, `disposition` blocker|follow-up, `file`, `line`, `summary`), and from round 2 `prior_findings` (`id`, `status` fixed|partial|not-fixed|superseded, `evidence`) and `sweep`.

A finding reported `partial` or `not-fixed` keeps its identifier in the next brief.

A round-2-or-later draft that leaves an open finding unaccounted, calls one `fixed` without evidence or states no sweep is recorded with `draft_problems`, `wait` reports it as `invalid`, and it is never accepted as an approval.

With `routing.rounds` `continue-thread` (the default) a round resumes the session the previous round ended with, through the agent's resume command; it opens a new session, recording why, when the agent or its vendor changes, the chain of drafts is broken, that session cannot be resumed, the previous round's checkout path is still there (a leftover or a live run), or the round reaches `routing.round_threshold` (5 by default), where `verify` also warns that the rounds are not converging.

When that path is taken only after the round was planned, the round keeps the continued session but works in its own directory, and the run records the move among its `safety.limitations`. `cold-session` opens a new session every round.

Each run records its `round` and `thread`; `pose insights` reports, per scope, findings per round, rounds to approval, and how prior findings were accounted for in continued and in cold rounds.

A previous round whose record is not intact makes the brief refuse.

Each run also records, as `brief_round`, what its brief said about the earlier rounds, open findings included; `verify`, resume, handoff and `review draft-check <run>` re-render the brief from that record, and the draft is judged against it at completion and at verification, never against the ledger again, so runs retained later, which can renumber the rounds, change neither.

A finding those runs carry is therefore not part of the judged run's rounds: it is visible in the ledger, not a reason to reopen an approval.

An engine that predates the field refuses such a run record, so it reads the run history as incomplete.

**Delegated runs over MCP.** `pose_delegate_start` (review, adjudicate or smoke), `pose_delegate_status`, `pose_delegate_wait`, `pose_delegate_resume` and `pose_delegate_handoff` run `pose delegate … --json` in the project the server resolved for the call, so every plan, refusal and run is the CLI's: a start, resume or handoff is always detached and returns once the run has reserved its attempt (without `apply` it previews), a status never blocks, and a wait blocks at most its `timeout_seconds` (300 at most), returning `still-running` when the bound passes. Refusals carry the same `reason_code` as the CLI's error document (`rerun-without-reason`, `budget-exhausted`, `containment-incompatible`, `agent-unavailable`, `no-agent`), and results carry the normalized summary only: no transcript, prompt, session reference or environment value. `pose delegate resume` and `handoff` take `--detach` as the purposes do. A task is not started over MCP.

### Keep delegated work proportional

Delegate a bounded question or change with named paths, acceptance criteria,
allowed access and a stopping condition. Give the worker relevant references
and excerpts; keep full transcripts and command output in files. Use the native
`task` purpose for implementation or investigation and the generated sealed brief
for governed review, adjudication or smoke conclusions.

- Keep coordination and mechanical CLI steps with the primary execution. Do not
  add a secondary coordinator merely to watch another worker or fill CLI forms.
- Inspect `agents` and preview the route once before starting. Record the chosen
  model, vendor, effort, access and attempt; preserve the independence required
  by the sealed plan.
- Use native `watch` or `wait` to follow a run. Report stage changes and findings;
  do not spend agent turns repeatedly reading unchanged logs.
- Resume or hand off the existing attempt when its state permits. Preserve failed
  and quota-limited records and respect their budgets. Do not start a fresh run
  to bypass a limit or invent a reset time the provider did not report.
- Before a detached review of a new scope, ensure the sealed checkout contains
  matching indexed attribution and structured validation for its source. Persist
  missing derived inputs before final validation; uncommitted results and indexes
  are unavailable in that checkout.
- Check provider authentication and output/capture framing when configuring an
  agent or after a setup failure. Availability and a routing preview do not prove
  a successful model request or a verifiable conclusion.
- Run focused regressions while changing code. Reuse current canonical evidence
  when native coverage and provenance support it, and repeat checks invalidated
  by a material change. Preserve required checks, controls and independent
  judgments; a task's success is not review approval.
- Reuse applicable corpus and fixtures. Add an extra experiment only for an
  identified risk, contract or finding, with a bounded scope. Qualification of a
  separate engine-wide pilot is not an automatic checklist for every spec.
- Track machine time and CPU/RAM separately from model input/output and cached
  tokens. Do not infer billed cost or unique context from cumulative token counts.

Use these practices within the existing review plan and task workflow. They do
not create another mandatory rehearsal, report or approval layer. Keep the
technical details of execution routing in the sections below.

### Bound delegated adapter execution

Declare an optional `containment` object on each agent in `.pose/governance/policy/delegation.json`. Use containment schema 1 and `trusted-process`. This backend runs a trusted local executable; a disposable worktree shares Git metadata and does not isolate filesystem, original repository, network, credential files, CPU or memory. Required guarantees that the host cannot enforce are refused before reserving an attempt or spawning a process. Linux process-group termination requires an observable process inventory and is checked after kill; descendants that escape the group remain outside its coverage. Windows/other ports do not qualify group containment from a cross-build.

**Sealed gitlinks in a dispatch.** A bundle that seals a gitlink is dispatched with that gitlink checked out at its sealed pin, read from the origin's own nested repository and never fetched. Before a dispatch, each nested repository the subject seals must be initialized in the origin, its own top level, with the pinned commit, its tree and every nested pin present locally; the dispatch worktree's checkout directory of each must be empty. A pin missing locally refuses the dispatch with the gitlink named and the remedy: fetch it into the origin's nested repository (`git -C <path> fetch`, or check the pin out there once) and dispatch again. The engine needs Git 2.31 or later (`--path-format`); a review dispatch needs a Git that never fetches a missing object (`GIT_NO_LAZY_FETCH`): 2.44.1, 2.45.1, or 2.46 and later.

```json
{
  "containment": {
    "schema_version": 1,
    "profile": "trusted-process",
    "required": ["bounded-capture", "environment-allowlist"],
    "environment": ["LANG"],
    "credentials": ["REVIEWER_API_KEY"],
    "stream_bytes": 8388608,
    "output_bytes": 65536,
    "retained_bytes": 16777216,
    "retention_ttl_seconds": 0
  }
}
```

Keep environment/credentials lists unique ignoring case (at most 128/32 names). Ambient token variables are excluded. Explicit profiles use a private disposable HOME; an omitted profile is disclosed as `legacy-trusted` and retains HOME compatibility. This is environment filtering, not protection against an executable reading same-user files. Authorize credential variable names explicitly; never put their values in policy, argv, brief or notes. Loader hooks and Git redirection variables cannot be allowlisted. Credential values and captured session references are redacted together in one bounded pass, longest match first; this is exact-value redaction, not general data-loss prevention or a guarantee against encoded secrets emitted by an untrusted adapter.

Use a positive timeout from 1ms to 24h (omitted: 60m). Omit `max_runs_per_bundle` for a finite default of three; explicit values must be 1..100, including on legacy adapters. Explicit zero/null is invalid. Omitted stream/output/retained limits are 8MiB/64KiB/16MiB; explicit ranges are 1..64MiB, 1..128KiB and 1..128MiB. Require retained bytes to cover `stream_bytes + 6*output_bytes + 1048576` for JSON escaping and metadata. The retained budget covers the run record plus transcript per execution; independent bounded ledger/proof inventories still apply. It is not an aggregate storage quota, an adapter memory quota or an OS disk limit. Memory/CPU settings, positive TTL and unknown enforcement fields are refused by this backend.

Bound setup to two minutes and 64KiB of discarded diagnostic capture; disable ambient checkout hooks. Bound concurrent stdout/stderr together during capture and read `{output}` through a root descriptor opened before spawn, refusing links, special files, identity changes and oversized files. Notes must be regular non-symlink UTF-8 files up to 16KiB. Do not interpolate brief/notes into shell code. Truncated, unsafe or unredactable channels make the execution failed/incomplete; withhold their bytes because a cutoff can split a credential. No such draft governs review authority. Caller cancellation and CLI interrupt/termination signals stop the covered process set; pipe wait is bounded.

Inspect `safety` on the immutable run, CLI dispatch/verify/resume and the existing MCP review-bundle projection. It reports profile/platform, available/unavailable capabilities, limits, capture completeness, execution cause, runtime resource identifier and the B12 cleanup OperationResult. Cleanup verifies operation ownership and removes only the captured workspace and its exact Git registration through confined descriptors, never a global Git prune. Inventory caps are 100000 workspace entries and the checked-out commit's tree bytes plus 256MiB (at least 256MiB, at most 4GiB), 1024 registration entries/256MiB and 4096 runtime entries/128MiB, depth 128. OS filesystem calls remain subject to I/O latency; no hard syscall deadline is claimed. Failure retains uncertain resources and is separate from the domain draft. It returns an operational error, blocks authority/continuation and remains an error on idempotent replay, without another spawn. Inspect the recorded runtime identifier and registration rather than rerunning the adapter to compensate.

Retain evidence without automatic expiry (`retention_ttl_seconds: 0`); newly written run/transcript files use mode 0600 and private sessions retain their existing 0700/0600 policy. Export retained redacted run/transcript, witness, attempt/continuation receipts and optional proof together, preserving inventory and digests; exclude private sessions and issuer keys. Raw-byte digests precede redaction; retained-byte digests, canonical run identity, witness and native signature follow. No retention operation removes rejection history or restores quota. Legacy records remain readable with no fabricated safety observations. No instance policy, sandbox backend or real vendor is activated by these examples.

### Continue interrupted delegated reviews

Configure optional `limit`, `session` and `resume` fields on an agent in `.pose/governance/policy/delegation.json`. Use RE2 patterns; session/reset patterns need exactly one capture group. Recognize limits by declared exit codes or output patterns. For a plain adapter the patterns read stdout/stderr and `{output}`; for one with a structured event stream they read what the vendor itself says (its error and limit events and the lines outside the stream's JSON), never the agent's messages, the output of commands it ran or `{output}`, which is its final message and quotes limit wording when it reviews limit handling. Parse reset captures as RFC3339 instants. The engine infers no vendor vocabulary beyond one form: when no reset is captured, a vendor's `try again at <time>` on a matched limit line is read as a local time. Example fields on an otherwise configured agent:

```json
{
  "limit": {"exit_codes": [75], "output_patterns": ["LIMIT"], "reset_pattern": "reset: (\\S+)"},
  "session": {"pattern": "session: (\\S+)"},
  "resume": {"command": ["reviewer", "resume", "{session}", "--output", "{output}"], "max_resumes": 3, "max_wall_time": "60m"}
}
```

Pass `{session}` as an entire argv element, never inside shell code. Captures from both output channels must agree. Session references are saved under `.pose/review-private/` (directory 0700/files 0600, self-ignored by Git); keep that runtime material private. Public records contain the session digest. The supervisor redacts the captured reference from both transcript and draft before publishing; ambiguous captures withhold the unredacted bytes. Losing private material makes a run not recoverable; no replacement session is invented.

Resume from the original worktree. Layout migration preserves the local `review-private/` and `private-evidence/` directories under `.pose/` when present. Keep both directories, keys and runtime locks out of Git and exports. If access is refused, check ownership, permissions and the local ignore rule before retrying. Preserve active and resumable sessions and any material with an unknown owner.

Run `pose delegate ls [--json]` to inspect interruptions, whether a partial draft exists, reset instants and remaining wait. `pose doctor` warns about interrupted attempt endpoints. Runs finish completed, failed or interrupted; legacy stale records remain readable. Undeclared interruptions are unknown and not resumable. An interrupted draft is partial evidence, never a rejection or a review.

Run `pose delegate resume <run>` (`--dry-run` previews it; repeating it returns the recorded continuation) to continue with the same agent, captured session, brief digest, sealed commit and reconstructed checkout digest. Every run of an attempt recreates its sealed checkout at the same path under the dispatcher's temporary directory, so the resumed session finds the checkout it worked in; resume from a shell with the same `TMPDIR`. When that directory is still there although the last run cleaned up (another process holds the path), resume and handoff refuse before they claim the run: when no run of the attempt is live, remove the directory, then resume. A run whose cleanup did not complete is not resumed at all. Resume uses the original attempt and does not spend another attempt quota. The default maximum is three resumes and 60 minutes of accumulated wall-clock; configure `resume.max_resumes`/`max_wall_time` to change these bounds. Policy changes, changed inputs, lost or rewritten predecessors, terminal predecessors and spent budgets refuse. An immutable predecessor claim permits only one continuation; repeated requests return the recorded result or expose its pending reservation without launching another process. A lost host before a result is published remains explicit incomplete evidence; this is not automatic recovery without a captured interrupted record.

A run is interrupted by a usage limit when the profile's `limit` patterns match its output or exit code, or when its decoded event stream says so. On the Claude stream (`claude-stream-json`) the signal is a `rate_limit_event` whose status is `rejected`, whether or not the profile declares patterns; a Claude failure without one stays a failure, whatever its wording. On other streams, a limit worded in an event counts only when the profile declares no `limit` patterns. The recorded reset is the one the profile's reset pattern captures, else the vendor event's own (`resetsAt`); a reset outside the years RFC 3339 spells is dropped, and the interruption is kept without one.

Use `--wait-until-reset[=<duration>]` to wait once for a recorded reset, plus at most one second of jitter, then revalidate and resume. Default and maximum wait are 24 hours; a missing or more distant reset refuses. No vendor polling or automatic fallback occurs. To choose another agent after a pending usage limit, run it explicitly with `--agent <name>`; this creates a new attempt with `limit-of:<run>` and discloses both runs. Insights reports resumes separately from attempts and reruns; declared draft approval rates use completed unsuperseded drafts only.

### Verify signed delegated run provenance

Once a scope is done, the approval a delegated run backed is verified as it was sealed: the proof's signature under an issuer that still holds its pin, the exact run record, transcript and bundle it binds, and that no later run superseded it. It is not re-verified against the repository as it is now, so a later change to a file the review sealed (the validation matrix, this manual) does not unseat it; revoking the issuer's pin, altering the record or reopening the scope does. An open scope keeps the live checks.

Declare the executor and implementation baseline before dispatch. A bundle that records its implementation identity is compared with that identity: `provenance.implementation` is read only for bundles sealed before bundles recorded it, and a dispatch warns when the policy still declares it for a later bundle. A run-backed different-actor attestation needs the sealed identity to name a known vendor and the sealing session's execution; seal from the implementing session, or with `--lead`, and read the seal's warnings. `verify` and the closeout disclose the identity's source and the independence the run achieved. Add `provenance` to the delegation policy and an `executor` agent principal to every agent. A schema 1 policy takes the same fields on its adapters, as below. The following identities are synthetic examples; record the real declared baseline rather than inferring it from a reviewer name:

```json
{
  "schema_version": 1,
  "provenance": {
    "trust": "executor-attested",
    "implementation": {"principal": "agent:implementer", "execution": "implementation-run-1", "vendor": "vendor-a", "model": "model-a"}
  },
  "adapters": {
    "reviewer": {"executor": "agent:reviewer", "command": ["reviewer", "--output", "{output}"], "vendor": "vendor-b", "model": "model-b"}
  }
}
```

Use the existing native issuer and its attestation pin. Set protected `authority_project` and `authority_audience` in review policy; a declared project identity must agree. Keep keys outside the project. Dispatch captures origin/worktree, bundle/commit/scope/kind, configuration/argv/executable, identities, brief template/body/notes, planned stdin and actual pipe-write digests, raw and retained redacted output/transcript digests and completeness. A pipe write does not prove the vendor consumed the prompt. Session references and private keys stay outside the public proof.

Preview `pose review run-sign <run-id> --issuer <name> [--ttl <duration>]`, then add `--apply` to publish an immutable proof in the run's proofs directory, beside its record in its bundle's directory (the run proofs ledger in an instance not yet migrated with `pose migrate evidence`).

TTL is optional (no expiry when absent), positive when supplied and at most 365 days.

Verify it with `pose review run-proof <run-id> <proof-id> [--json]`.

The proof signs the captured executor declaration; it is not an independent vendor receipt or human confirmation.

Failed or interrupted audit records disclose their state and `complete_review=false`.

Unknown or ambiguous draft decisions also keep that flag false.

A true flag describes completed delivery with one draft decision, not approval or complete typed-conclusion validation.

A completed run with incomplete stdin or truncated output cannot establish a completed review.

Legacy runs have no captured provenance and cannot be upgraded by signing today's configuration. `pose review run-proof` and the issuer lookups of the verdict readers ask the question the closeout asks: for a run whose scope is done, the proof as it was given (the record stands, the issuer still holds its pin; routine drift of the repository and the proof's expiry are not asked, because the expiry bounds when a proof may back a new attestation, not whether an attestation already given to a done scope stands); for an open scope, as the repository is now.

Attach `--run <run-id> --run-proof <proof-id> --sign <issuer>` to a complete `pose review attest` request. The native issuer derives authority principal/execution bindings from the run and signs the exact reference. Criteria, tools, evidence and all ordinary preflight checks still apply. A rejecting or ambiguous draft cannot support an approval; a run-backed attestation cannot predate its completed run or signed proof. Adjudication/smoke run proofs bind their kinds but cannot be used as review attestations. Automatic validation/application of complete typed conclusions belongs to the capability, not to run signing.

**Conclusions of delegated reviews.** `pose review conclude <run> [--issuer <name>] [--apply] [--json]` records the conclusion of a completed review run: the run's final message carries its typed conclusion in the pose-draft block — `criteria` (`id`, `disposition` passed|finding|not-applicable, `evidence` as `<class>:<ref>`, `rationale`, and `mappings` where the plan asks for structural mappings) and `tools` (`id`, `component`, `disposition`, `evidence`, `rationale`), the brief of template `review-brief/11` (the text a template version renders is frozen by a golden digest, so a change to it takes a new version) asks for them and states the rules the engine checks before it records one (a judgment criterion passed carries a rationale, its evidence is a ref the bundle sealed, a finding criterion names a finding of the draft, structural facts are answered as `mappings`; a draft that breaks one is refused whole; a round after the first also names the findings it accounts for by the identifiers the brief lists, with their round, never a bare F1) — and the engine signs the run's proof and the attestation with the native issuer, `--issuer` or `conclusions.issuer` in `.pose/governance/policy/delegation.json` (the key stays outside the project), and records it through the same domain writer and preflight as `pose review attest --run --run-proof --sign`.

A follow-up finding with `action`, `owner` and `review_by` becomes an accepted risk when its severity is one the sealed review policy accepts (low by default); any other finding stays open.

A rejecting conclusion is recorded too and blocks the scope until the bundle changes.

A run that is not a completed review, is superseded, captured no provenance, has an incomplete cleanup or record, carries no valid draft for its round, or whose bundle no longer governs, records no attestation: its conclusion record, in the `review-conclusions` directory of `.pose`, keeps the reasons.

A conclusion that requests changes or rejects is recorded even while the working tree already holds edits of the sealed subject, since it is a fact about the bundle it reviewed; an approval refused only because the working tree no longer holds its bundle's subject is reported without a record, and the same run concludes once the tree matches.

A run concludes once: a lock the system releases when the process ends is held from the first read to the last write, concluding it again returns its record, and a reservation an interrupted conclusion left is completed from the attestation it recorded only if that attestation verifies as the run's conclusion, otherwise the run is concluded in its place.

Whoever signs it, an attestation of a run briefed with `review-brief/3` to `/11` states that run's conclusion: criteria, tools or findings its draft did not declare are refused.

With review policy `delegated_review: true` and `conclusions.issuer` set, `pose delegate review` records the conclusion the moment the run completes; otherwise nothing is automatic.

An adjudication or a smoke run concludes the same way, under the same checks, lock and refusals, and never as an approval.

The brief of template `adjudication-brief/2` lists the questions the scope's spec records — each decision `D<n>` and requirement `R<n>` — and the pose-draft block answers each in `questions` (`id`, `verdict` holds|does-not-hold|cannot-determine, `evidence`, `rationale`); the verdict is recorded as an adjudication record of the spec in the `adjudications` directory of `.pose`, and `lint-spec` fails, and `close` refuses, on a question the current bundle's adjudication says does not hold and warns on one it cannot determine or on a record that does not verify.

The brief of template `smoke-brief/2` asks for `surfaces` (`ref`, `outcome` observed|not-observed|not-reachable, `commands`, `observed`), one per delivery target; the observations are recorded as validation results of evidence class `smoke`, one required check per target that passes when it was observed and is evidence of that target of that spec only, its head, time and provenance taken from the run and the current index, in the `results/smoke` directory of `.pose`, which `surface-check` reads beside the results path, so a delivery profile may demand `smoke`.

A verdict that does not answer exactly what its brief asked records nothing; every record is verified on read — its run's proof verifies and it is what the run's draft concludes — and one that does not yields nothing.

Runs briefed with `adjudication-brief/1` and `smoke-brief/1` keep verifying with their template.

**Review readiness before the seal.** A new seal of a spec scope refuses what `pose close` and the conclusion preflight would otherwise refuse only after a full review round: a change to a delivery root with no delivery declaration (`undeclared-delivery`) or to a governed path the artifacts do not declare (`undeclared`), read from the same index `pose close` reads, and, when a required criterion asks for structural mappings, a decision or assumption that reaches no requirement or constraint (give it a `- Basis:` line).

A bundle already sealed is returned as it was. `pose review draft-check [<bundle-id|run-id>] --draft <file|-> [--json]` reports every reason the conclusion step would refuse a draft (an unreadable block, a round it does not account for, a criterion, mapping, finding, evidence or tool the attestation preflight refuses) and writes nothing; inside a delegated review the run provides the bundle and the round through `POSE_REVIEW_DRAFT_CONTEXT` and names its own engine in `POSE_REVIEW_CLI`, and `-` reads the draft from standard input, so it works in a read-only sandbox.

The brief of template `review-brief/8` asks the reviewer to run it before finishing; `review-brief/9` also has every planned `pose` command run as `"$POSE_REVIEW_CLI"`, because the `pose` the reviewer's shell resolves may be an older engine. `pose delegate` names an oversized note file with its size and the limit, and a completed run that nothing concluded automatically prints the `pose review conclude <run>` command that records it.

**Accepted limits.** A spec may declare the residual limits of its guarantees under `### Accepted limits`, one `- L<N>: <assumption>.

Accepted because <reason>.` per limit, whose wrapped lines are indented under it; the section holds only limits, and any other line in it is reported and leaves the limit it belongs to unsealed; the spec is read as CommonMark (goldmark), so what a comment, a code block or a code span hides is never a limit; an HTML comment marker or raw HTML inside the section, or on its heading, refuses the whole section, a heading that is not an unindented `#` heading does not end it, a comment that raw HTML leaves open hides the Markdown after it and refuses every limit, and so does a section heading nested in another block (an opener inside a paragraph with no closer is text; comments outside the section are not read); `lint-spec --ready-check` refuses a limit that does not say why it is accepted, and, when an ADR cites the spec, one the ADR does not name.

The review plan and the bundle seal the limits (`accepted_limits`, part of the plan digest; in a scope with several specs each id is qualified as `<spec>#L<N>`), and the brief of template `review-brief/11` lists them: a finding that falls inside one is a follow-up with `limit` set to its id, recorded in the attestation with disposition `within-limit`, which does not block an approval whatever its severity and is counted apart in the governance outcomes; a limit the bundle did not seal, or a `within-limit` finding without a reason, is refused.

A reviewer who finds a limit unjustified reports a finding that disputes it, which blocks as any finding does.

A review converges by classifying what was declared out of scope, not by a cap on rounds.

The brief, from template `review-brief/15` on, states that a `validate` tool is answered by the sealed evidence of its component and is not run in the review, whose sandbox cannot run the matrix, and that a review unable to run the matrix is not a finding.

From `review-brief/18` on, it also says that `check:validate` passes only when a passing sealed result of the tool's component exists, that a `draft-check` refusal of the tool's disposition or citation is corrected by redoing it, and that each `draft-check` reason names the rule that refuses it.

**Runs that leave work behind.** On Linux the dispatch runs the adapter under a review run shim, the same executable re-entered, which is the subreaper of the run's subtree: after the adapter exits, on a timeout, and when its dispatcher ends, it ends and reaps every process left in that subtree, even one that started its own session and cleared its environment, and reports the ended pids through a pipe the reviewer does not inherit; the dispatch lists them in the run's `safety.limitations` before the cleanup inventory.

On Linux without the shim, a process outside the group can copy the sealed checkout path. A matching environment entry blocks cleanup and does not authorize a signal. On other Unix systems the dispatcher waits up to one second for the group to disappear. On Windows the dispatcher terminates the job object after the run or on timeout. Closing the last job handle also ends its processes. The record lists numeric members observed just before group or job termination. Processes can enter or leave between observation and termination.

The brief of template `review-brief/10` asks the reviewer to let its commands finish.

The dispatch marks an attempt active before it publishes its reservation, so a dispatch that ends before recording its run always leaves a stalled attempt, which `pose delegate ls` lists with its cause, and `pose delegate cancel <attempt>` releases it once its owner is proven gone, recording a failed run and its receipt; one release runs at a time, under a lock the system releases with its holder, and a release completes with any run the attempt already recorded instead of writing another.

A reservation an earlier engine left without a marker records no owner: `pose delegate ls` lists it once it is ten minutes old, and `pose delegate cancel <attempt> --confirm-abandoned` releases it on the operator's confirmation that no dispatch of it runs.

**Delegated-review requests.** `pose review request <scope|bundle> --kind delegated-review [--purpose review|adjudicate|smoke] [--agents <name,...>] [--note-file <path>] [--apply]` opens an action request of kind `delegated-review` that binds the project, the worktree, the scope, the sealed bundle, the brief, the notes, the policies, the accepted agents and the destination of the conclusion (an attestation, an adjudication record or smoke evidence).

No actor answers it: `pose action fulfil <act-id> --run <run-id> --runner agent:<id> --idempotency-key <key> --expected-revision <n> [--channel cli|ci|conductor] [--envelope <file>] [--apply]`, or the MCP tool `pose_action_fulfil`, submits a completed run, and the engine records the fulfilment only when the run is of the request's brief and bundle, of an accepted agent, completed with its containment, its signed proof verifies, its attempt ledger is intact and the engine recorded its conclusion at the request's destination; the fulfilment is verified again on every read. `pose delegate review <scope> --request <act-id>` runs the request's brief locally and submits the run once concluded.

A rejecting run fulfils the request without approving anything; a superseded bundle or changed policy invalidates it, even once fulfilled, and it is asked again with `--supersedes <act-id>`, which retires it under the supersession authority rules (`--authority <json>`, `--role <role>`, `--requested-at` from the preview), or, when the plan now reserves the review for a person, makes the person's escalation its successor; a retry with the same key and run is a no-op.

A person is asked by exception, as a decision request to the maintainer role: a plan that reserves the review for a person, a spent attempt budget, reviewers in conflict, and a `business_decision` a reviewer raised in its draft.

A run's proof verifies in any checkout of the project: the worktree it ran in is recorded, not required of the reader, so a CI job or the Conductor fulfils the request with the same envelope.

Opt in to the verification bar with `delegated_review: true` in review policy only when preparing adoption. This live bar requires a signed run reference for agent different-actor review and refuses a prefix-only identity; it does not enable or add the future catalog capability. Non-adopting instances keep declared behavior. Under explicit executor-attested trust, normalized vendor OR model difference satisfies different-actor (vendor difference preferred); unknown baselines and the same vendor/model refuse. A machine run never satisfies mandatory-human. Catalog adoption, cutoffs/rollback and automatic conclusion application remain separate capability work.

Read the same current assurance through verify, review-check, MCP and `pose state --attention`: `machine-attested` names the signed executor declaration, its source, run/proof and vendor/model comparisons. Current issuer pins, project/audience/time, sealed inputs, retained artifacts and original/continuation receipts are reverified. Revocation, missing receipts, rewritten data or stale inputs remove machine assurance. The one exception is an approval carried over other scopes' changes: when only commits with another spec's trailer moved the spec's paths, `review verify` carries the approval and the approving run's proof still counts (spec `pose-review-approval-carries-over-other-scopes-changes`). Signing does not reset quotas or erase earlier rejecting runs. The origin worktree is recorded with the run, not required of the reader: a proof verifies in any checkout of the project, so a run a CI job or the Conductor performed is verified like a local one; no universal containment is claimed.

### Decisões de triagem

A prévia de `pose followups --triage f05.json --json` fornece o digest
para a proposta. Consulte o [contrato de aceitação e sucessão](https://github.com/oseiaspereira88/pose/blob/b080b4a4594a4510bc05b0f73fba2ed52917e12b/.pose/project/adr/2026-12-27-residual-triage-preview.md).
Use `pose action triage ID ACTOR KEY --json` com os identificadores da
resposta verificada. Só `--apply` grava a decisão. No MCP, use
`pose_action_resolve` com `operation=triage`. Em caso de dúvida após uma
falha de disco, repita a consulta pelo mesmo ID. A validade temporal da
última decisão acompanha o histórico. Reavalie ao vencer ou quando mudar
a condição. Obrigações de entrega e a fonte continuam visíveis.

### Tempo de resposta e condição pendente

Use `pose stats governance --waits --json` ou `pose_governance_stats` com
`waits=true`. Em v2, consulte `conditions` para idade até a observação,
primeira resposta e intervalos pendentes em segundos UTC. O agregado
`age_seconds` preserva a janela legada até resposta, retirada ou observação.
Uma recusa pode encerrar a espera pela resposta e manter a condição pendente.
A ausência de data de reabertura deixa a duração exata nula e preserva limites.
O total de execução soma uniões por spec inteira. Evite somar escopos aninhados.
O inventário atual em `work` separa ocorrências, cobertura, intenções e
pares únicos de requisito ativo e parcela declarados incompletos. Confira
as perdas e exclusões antes de interpretar zeros. Nenhum volume comprova
produtividade, adoção ou eficácia.

## Escolher a próxima ação

Reutilize o escopo existente e os gates adotados. Para mudança trivial
autorizada, execute a verificação local aplicável. Reproduza a regressão
e acrescente um teste localizado. Para mudança de contrato, documente
compatibilidade e consumidores na spec pertinente. Só encaminhe uma
decisão material quando faltar autoridade. Apresente opções e consequências.
A resposta por si só não altera a política.

Use `pose state --attention --actor <role>` para busca literal ou
`pose state --attention --holder <principal>` para papéis configurados.
Confira cobertura, alvo e fase. Agrupe pedidos relacionados para leitura,
preservando IDs e resultados. Na retomada revalide digest, revisão,
objeto, ator, efeitos e política atual. Reutilize autorização suficiente.
Trate a recusa antes de propor substituição material. Exija evidência da
operação externa. Use `pose action fulfil` somente com execução independente
elegível e conclusão registrada. Relate a falta de capacidade ou o fechamento
manual legado como limite. Preserve os gates e não presuma aprovação.

### Release cut preview

Use `pose release plan --version vX.Y.Z --json` or `pose_release_status` with
`version` and `plan=true`. Check coverage and blockers. Pass the returned
`plan_digest` to `pose release prepare --version vX.Y.Z --expect-plan DIGEST`.
Apply reevaluates current sources. A delivery target requires a current
published graph and profile evidence. A manual reference on a roadmap only
locates a document. For the cut, use a verified approval with that path
as subject, the roadmap as origin and `roadmap:slug#C1` as context.

### Publication evidence

Status separates candidate freshness, tagged history and event assurance.
Use `release status --json` to preview the applicable evidence contract.
Legacy reports disclose declared identity only. A future cut can set
`evidence_contract` to 2 with distinct SSH publisher and verifier keys and
a verifier provider. Sign the engine's CanonicalJSON of the evidence without
signature under `pose-release-published` or `pose-release-verified`. Verification
names the workflow run and publication digest. Optional maps methods and
platforms describe reported coverage by asset. Partial verification remains
published. Supply supersedes on a replacement publication. No proof carries
over to the replacement and no provider artifact is modified.

### Interrupted release writes

Run `pose release status --json` to inspect pending preparation. The writer
persists a per-version intent under the instance releases directory before
moving anything. It derives progress from exact pending/archive bytes, notes,
manifest and a final receipt. Retry the identical command with its original
flags. Preserve both copies on conflict. An archive is never recursively
deleted to compensate for a failed move. Reconcile external edits before retry.
A historical manifest alone cannot authorize filling in a missing snapshot.

Both local writers accept `--json` for confirmed effects, uncertain writes
and next action. Record uses version, state and evidence digest as identity.
The journal entry is its own receipt. CAS publication preserves the old prefix
and refuses an unterminated tail with the affected byte range. Keep the raw
journal for reconciliation. The project guard covers cooperating local writers.
External editors and Git can still race a check. Process interruption tests do
not establish power-loss durability. MCP exposes status and preview only.

### Release selection

Omit `--scope` to preview the full pending queue. To inspect a subset use
`pose release plan --version v1.5.0 --scope spec:alpha,beta --json`.
Use `milestone:program/first` or `roadmap:program` to require the corresponding
acceptance report. MCP accepts the same scope on a plan. Each selected local
member needs a pending fragment. Review outside_cut, residuals, conditions,
sources and blockers. Pass the same scope and `--expect-plan` on prepare.
A queue edit invalidates that preview. An unselected fragment stays pending.
A selected spec already assigned since the policy cutoff blocks even with
`--allow-moved-claims`. Reconcile unreadable ownership before freezing.

An explicit cut adds selection schema 1 to the manifest and binds it into
the input digest. Upgrade readers before adopting it. Older manifests and
whole-queue digests remain unchanged. A scoped cut makes no delivery claim
for other outcomes. A verified maintainer or reviewer approval must bind
the current nonempty subject. For a residual commitment with a different
declared release, use the source spec file as subject and context
`spec:alpha#defer/v1.5.0/spec:alpha#item` for tracked item `spec:alpha#item`.
An inadequate successor or a separate release restriction still blocks.
