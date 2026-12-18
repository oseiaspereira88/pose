# Concepts

**Doc type:** Explanation &nbsp;·&nbsp; **Applies to:** POSE development branch · [compare with v7.4.1](command-compatibility.md)

## The closed loop

Engineering governance in POSE means keeping decisions, checks and evidence
connected across handoffs. **Spec-Driven Development (SDD)** supplies the
requirements when the project calls for a spec. Project policy defines how
the work proceeds and who can accept it.

```text
discover → specify → start → execute → prove → review → close → learn
```

1. **Define the change.** Inspect the existing project. For spec work, record
   intent, acceptance criteria, requirement IDs and dependencies.
2. **Start and execute.** Check readiness and select the task workflow, rules
   and skills. Use `pose state --attention` to find outstanding actions.
3. **Gather evidence.** `pose validate` runs the configured checks. Link the
   results to requirements and use `pose report` to preserve the record.
4. **Review and close.** Inspect the closeout plan. Resolve blocking decisions,
   record a disposition for follow-ups and obtain any [required review](review-and-trust.md).
5. **Learn.** `pose followups --open` surfaces residual work. Use
   `pose recurrence-check` to spot repeated failures and record reusable
   decisions and handoffs with an expiry date for the next contributor.

The loop separates deterministic enforcement from judgment. The engine can
prove that a requirement has a current check, that a surface is reachable or
that a finding reappeared. Humans and agents still decide intent, trade-offs,
waivers and whether an observed finding is valid or accepted debt.

You can enter the loop at a [handoff](product-vision.md). If an agent left
a decision open, find the request and the work it belongs to. Resume the
existing spec when there is one. For tasks the project allows without a spec,
follow the task workflow and run its applicable checks.

## Spec lifecycle

```
draft ──(DoR gate)──► in-progress ──(closeout gate)──► done
                │                          │
                └── superseded / abandoned (terminal)

blocked ⇄ in-progress   (operational condition, never an outcome)
```

- **Entry (Definition of Ready):** Intent/Requirements/Technical Plan filled,
  acceptance criteria with stable IDs (`- R<N>:`). A fresh installation stamps `adopted_at` in
  `.pose/governance/policy/dor.json`. The source template starts blank.
  Check `pose state --governance` on existing instances. The cutoff applies
  to specs created on or after adoption, and `taskTypes` names the sections each kind of spec must fill.
- **Exit (closeout):** `completed_at` stamped and every follow-up
  dispositioned — `[open]`, `[spawned: slug]`, `[covered: slug]`,
  `[duplicate: slug]`, `[done]`, `[wont-do: reason]`. For
  spawned/covered/duplicate the target spec must exist (no "covered" by a
  typo). Open follow-ups declare ownership and a triage SLA as the last thing
  on the bullet — `(owner:@alias crit:low|medium|high review:YYYY-MM-DD)`, the
  only format read; written any other way it is ignored — and every
  declared `R<N>` gets a trace entry (`[satisfied]` with evidence refs,
  `[waived: reason]` or `[withdrawn: reason]`) in the
  `Requirement trace` subsection; `pose followups --overdue` and the MCP
  tool `pose_requirement_trace` project both sides.

## Supported, adopted and effective

A capability can be shipped by the engine and still be inactive in an instance.
`pose adopt --list` shows decisions; `pose state --governance` explains which
contracts apply to a scope. Dated adoption can leave earlier work under its
original boundary. Inspect both when upgrading; a version number alone is not
proof of the policy a review enforces.

Action requests persist material questions with a recipient and per-phase
effects. Attention projects who owes what and where work waits, with source
coverage. A recorded answer, an authorized answer and a verified human
confirmation are distinct facts. See [Operate an instance](operate.md).

## Dependency graph and roadmaps

Specs declare `depends_on` (typed refs: spec slug, `milestone:<roadmap>/<id>`,
`roadmap:<slug>`) and `priority`. `pose check` validates existence and
acyclicity; `pose index` caches the graph (`spec-graph.json`); the MCP tool
`pose_spec_readiness` answers "is this spec eligible to start?" by resolving
the refs for real.

Roadmaps are governed artifacts: milestones form a DAG (`after:`), carry
planned dates (Gantt input — actuals derive from events) and own specs
exclusively (one active roadmap per spec).

## Validation matrix

`.pose/governance/validation-matrix.json` declares checks per stack (Node.js, Go,
Rust, Java, Python and .NET) with per-module overrides and two severities:
`required` failures block; `optional` failures inform. Modes `strict`/`tolerant`
decide whether structural warnings block. Each check declares the
`evidenceClass` it produces, from one closed vocabulary shared with review
profiles: `build`, `unit`, `integration`, `e2e`, `reachability`, `a11y`,
`design-system`, `contrast`, `visual-regression`, `lint`, `typecheck`,
`security-scan` and `contract`. A profile cannot demand a class no check may
emit, and a check with no class contributes nothing when a review collects
evidence — `pose doctor` reports both. `--changed-from/--changed-to` selects
the minimum safe check set from declared dependency edges and policy widening.
Per-check timeout/output-ceiling guardrails and an `isolation: "required"`
classification route untrusted execution to the Harness instead of running
locally. `pose init --wizard` seeds modules from a repository scan.

## Evidence has two levels

**Lifecycle evidence** lives with the spec: requirement trace, validation
results, immutable review bundles and separate attestations, follow-up
dispositions and Git history. The review bundle hashes semantic/source inputs
without hashing the attestation or closeout bookkeeping that follows, so the
approval cannot invalidate its own subject. It also seals the governance
contracts in force and the gates that judge it, so an approval is never
re-judged by a policy edited afterwards. An attestation may only cite evidence
the bundle contains, of a class the criterion accepts, from the component the
criterion is about — see [the CLI reference](cli.md#what-an-attestation-has-to-show).
It answers “why was this change accepted?”

**Delivery composition evidence** proves that an implementation claim reaches
a production entrypoint. `artifact-check` reconciles declared files against an
immutable Git change set; `surface-check` combines typed delivery targets with
fresh validation evidence and a composition path; `roadmap-check` applies the
same model to release-level criteria. It answers “is this capability really
delivered, rather than merely present in a file?”

## Three measurement planes

- `pose usage` observes local CLI/MCP usage, outcomes, latency and structured
  finding lifecycle without manual agent counters.
- `pose adoption-metrics` derives activation, time-to-first-gate, retention and
  task success from governed POSE history.
- `pose dora-metrics` derives five delivery metrics only from explicit
  deployment and incident events scoped to an application/environment.

The planes are intentionally independent. High tool usage is neither a deploy
nor proof of delivery performance. See [Analytics and delivery metrics](analytics.md).

## Operational memory

`.pose/knowledge/` holds three artifact types — **handoff** (context between
executions), **decision-log** (decisions with a review trigger), **note**
(reusable context) — all with mandatory frontmatter and TTL (max 90 days).
`pose knowledge-check` gates schema and overdue backlog; housekeeping
archives/purges expired entries.

## Schema versioning

The `.pose/` contract itself is versioned (`.pose/schema-version`). The engine
declares `POSE_SCHEMA_VERSION`; `pose check` detects drift and `pose update`
applies sequential idempotent migrations. An instance newer than its engine is
always an error — upgrade the engine, never downgrade the instance.

## Open-Source Contributor Protocol

When developers enable POSE Contributor Mode (`pose contribute enable`), agents identify workflow friction and engine limitations, then ask the developer before staging feedback, bug reports, or stack extension proposals under `.pose/knowledge/contributions/`.

The protocol enforces three core principles:
1. **Explicit Local Staging**: Agents ask for developer confirmation before recording a local draft.
2. **Strict Privacy Invariant**: Staged reports isolate POSE mechanics using generic, synthetic reproductions. Proprietary business logic, company hostnames, customer data, and secrets are strictly excluded.
3. **Developer Sovereignty**: Agents ask for a separate confirmation before submitting feedback or filing upstream issues (`oseiaspereira88/pose`).

## Words you meet in the lab

- **DoR** (Definition of Ready) sets the entry conditions for customer export.
- An **ADR** records an architectural decision and its consequences.
- **R/A/D** identifies requirements, assumptions and decisions so reviewers can trace changes.
- **ABM** review profiles describe the criteria and evidence expected for a subject.
- A **bundle** freezes the subject for review. An **attestation** records a reviewer's conclusion.
- Waiting for that conclusion is an operational pause. Check terminal state after resuming.
