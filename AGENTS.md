# AGENTS.md — {{PROJECT_NAME}}

This repository uses **POSE** (Project Operating Standard for Engineering) to
govern agent work. This file is the short contract. For the operating manual
(structure, CLI, per-task-type flows, CI policy), see [`POSE.md`](POSE.md).

## Project context

<!-- pose:instance-owned -->

<!-- Describe here, in 3-6 lines, what this repository is: components,
     high-level architecture, and where the project's canonical references
     live (vision, backlog, decisions). Point to subproject AGENTS.md files
     when they exist. `pose install` excerpts this from an existing
     README.md/CLAUDE.md on first install when one is present; `pose
     update` never touches this section afterward — edit it directly. -->

{{PROJECT_NAME}}: describe the repository's purpose and its main components.

## Instruction precedence

On conflict: (1) direct instruction of the current task; (2) the most specific
`AGENTS.md` (deepest in the affected directory); (3) the broadest `AGENTS.md`
(root). Read only the `AGENTS.md` files needed for the paths involved.

## Mandatory artifacts (spec / ADR / checks)

- **Spec**: required for a change that adds or changes a requirement — a new
  feature or scope, or a change of observable behaviour. A small fix or
  adjustment does not by itself justify a new spec:
  - related to a spec in progress: commit it under that spec's `POSE-Spec:`
    trailer and record it in that spec's execution log;
  - related to a closed spec: no new spec, and no trailer of the closed spec
    (its change set is sealed); name the spec in the commit body;
  - related to no spec: a plain commit, with the checks below.

  Whatever its size, a change needs a spec when it changes a public contract
  (a command, flag, schema, record format or API), carries an architectural
  decision or a security impact, or contradicts a requirement of a closed spec.
- **ADR**: required for architectural decisions or structural contract changes.
- **Checks**: required whenever an applicable command exists in the changed
  module (`test`, `lint`, `typecheck`, `build`, security/contract checks).
- **Commit trailer (`POSE-Spec:`)**: required on every commit that implements,
  modifies, or tests artifacts declared by a spec not yet closed
  (`POSE-Spec: <slug>`); a closed spec's trailer is never added to a later commit.
  Without this trailer, `pose artifact-check` and `pose close` cannot attribute
  Git change sets to the spec's `### Artifacts` section.

  POSE finds this line by scanning the commit message for the `POSE-Spec:`
  prefix (`allCommitsWithSpecTrailers`). It does not use Git's trailer parser,
  and nothing in the distribution calls `%(trailers` or `interpret-trailers`.
  So a `POSE-Spec:` line separated from the rest of the trailer block by a blank
  line is invisible to `git log --format=%(trailers:...)` and to reviewers that
  measure with it — one has reported "no `POSE-Spec:` trailer" on three
  consecutive commits that carried it — while POSE attributes it correctly.
  Keep the block contiguous for git-native tooling and readability; do not
  conclude that attribution is broken from a reading taken with Git's parser.
  Confirm with `pose artifact-check --spec <slug>` and compare `claims` against
  `observed`.

  When attribution really is wrong, the usual cause is the slug rather than the
  format: a change set resolves as a commit **range**, so every commit carrying
  the same slug makes it span the whole branch, which is correct behaviour for
  that input.

## Active paths in the flow

- POSE operating manual: [`POSE.md`](POSE.md)
- Workflows per task type: [`.pose/governance/workflows/`](.pose/governance/workflows/)
- Domain rules (cumulative): [`.pose/governance/rules/`](.pose/governance/rules/)
- Specs per feature/scope: [`.pose/project/specs/`](.pose/project/specs/)
- Governed roadmaps: [`.pose/project/roadmaps/`](.pose/project/roadmaps/)
- Implementation ADRs: [`.pose/project/adr/`](.pose/project/adr/)
- Skills for recurring tasks: [`.agents/skills/`](.agents/skills/)
- Native automation entrypoint: the `pose` Go binary (`pose help`).

## Assessment Tool Execution Timing

AI agents must use assessment tools at specific points in the flow:

1. **Task / Spec Start (`pose-feature`)**:
   - Run `pose assess discover --if-stale [--component <dir>]` / `pose_component_discover` before modifying code: a component's assessment is reused while its committed content, the engine and the validation matrix are unchanged, and refreshed otherwise.
2. **Inter-Module Contract Change / PR Review (`pose-review`)**:
   - Run `pose assess integrate` / `pose_integration_check` when touching Protobuf, Kafka, REST APIs, or MCP tools.
   - Run `pose assess tech-debt` / `pose_tech_debt_check` during code review to ensure markers (`TODO`, `FIXME`, `stub`, `panic`) are covered by follow-ups or specs.
3. **Spec Closure (`pose-spec-closeout`)**:
   - Run `pose assess discover --if-stale --update-state` upon delivery completion (components the delivery did not change are reused, not rescanned) to recalculate dynamic platform completeness and update `.pose/project/assessments/` and `.pose/knowledge/state/`.

## Domain rules

Apply the rules relevant to the scope, cumulatively:

- Go backend: shipped as the extension `pose-rule-backend-go` — install with `pose extension install pose-rule-backend-go`.
- Python backend: shipped as the extension `pose-rule-backend-python` — install with `pose extension install pose-rule-backend-python`.
- Rust backend: shipped as the extension `pose-rule-backend-rust` — install with `pose extension install pose-rule-backend-rust`.
- Java/Kotlin backend: shipped as the extension `pose-rule-backend-java` — install with `pose extension install pose-rule-backend-java`.
- .NET backend: shipped as the extension `pose-rule-backend-dotnet` — install with `pose extension install pose-rule-backend-dotnet`.
- React frontend: shipped as the extension `pose-rule-frontend-react` — install with `pose extension install pose-rule-frontend-react`.
- Vue frontend: shipped as the extension `pose-rule-frontend-vue` — install with `pose extension install pose-rule-frontend-vue`.
- Svelte frontend: shipped as the extension `pose-rule-frontend-svelte` — install with `pose extension install pose-rule-frontend-svelte`.
- Cloudflare Workers: shipped as the extension `pose-rule-serverless-cloudflare` — install with `pose extension install pose-rule-serverless-cloudflare`.
- Docker: shipped as the extension `pose-rule-infra-docker` — install with `pose extension install pose-rule-infra-docker`.
- Terraform: shipped as the extension `pose-rule-infra-terraform` — install with `pose extension install pose-rule-infra-terraform`.
- Kubernetes: shipped as the reference extension `pose-rule-kubernetes` — install with `pose extension install pose-rule-kubernetes`.
- GitHub Actions CI/CD: shipped as the extension `pose-rule-cicd-github-actions` — install with `pose extension install pose-rule-cicd-github-actions`.
- Security: [`.pose/governance/rules/security.md`](.pose/governance/rules/security.md)
- Documentation / Process: [`.pose/governance/rules/documentation-style.md`](.pose/governance/rules/documentation-style.md)
- Delivery evidence (claiming delivery requires a gate): [`.pose/governance/rules/delivery-evidence.md`](.pose/governance/rules/delivery-evidence.md)
- Knowledge governance: [`.pose/governance/rules/knowledge-governance.md`](.pose/governance/rules/knowledge-governance.md)

**Precedence between domains:** on conflict, apply the most restrictive rule
(usually `security`) without breaking frontend/backend contracts.

## Available skills

Use the skill matching the task type (do not load all of them). Catalog in
[`.agents/skills/README.md`](.agents/skills/README.md); machine-readable
discovery: `pose suggest <type> [--path <dir>]`.

- `pose-feature` · `pose-bugfix` · `pose-review` · `pose-adr` · `pose-test-plan`
- `pose-doc-update` · `pose-knowledge` · `pose-spec-closeout` · `pose-recurrence-escalation`

## Verification

Prefer deterministic checks whenever they exist: `test`, `lint`, `typecheck`,
`build`, security/contract validations. Canonical matrix in
[`.pose/governance/validation-matrix.json`](.pose/governance/validation-matrix.json),
executed by `pose validate`.

A delegated review approves at the independence level the policy allows —
another vendor, another model, or another session of the same model, proved
against the sealing session; another vendor is preferred, not required
(`pose delegate agents --json` shows the floor, the default and each agent's
level).

## Do not

- Large refactors unrelated to the task at hand.
- Change public contracts without updating the applicable spec/ADR/docs.
- Skip tests when an applicable test command exists in the module.
- Expose secrets in code, docs, examples or logs.

## Instance notes

<!-- pose:instance-owned -->

<!-- Repository-specific agent guidance. `pose update` refreshes every other
     section of this file from the shipped contract but never touches this one,
     so put local conventions, exceptions and pointers here rather than editing
     the engine-owned sections above. -->

## Open-Source POSE Contributor Mode

<!-- pose:contributor-mode -->

**Contributor Mode is ACTIVE.** When executing tasks, if you encounter POSE engine defects, tool frictions, missing stack rules, diagnostic false-positives, or clear improvement opportunities:

1. **Continuous Opportunity Scouting**: On every issue resolution or task execution, proactively scout for related improvements, edge cases, root-level parity gaps, or complementary corrections across adjacent tools and commands.
2. **User Consent & Explicit Adjudication**: The decision to create/stage feedback or submit contributions upstream MUST ALWAYS be made by the user. When observing a friction or opportunity, the agent must inform the user and ask for confirmation before staging a draft under `.pose/knowledge/contributions/<timestamp>-<slug>.md` or submitting an upstream GitHub issue.
3. **Strict Privacy Invariant**: NEVER include proprietary business logic, internal hostnames/domains, customer data, API keys, credentials, or private source code in staged contributions. All examples must use generic, synthetic reproductions.
4. **Lifecycle & Status Integrity**: Contribution and feedback artifacts maintain an explicit status lifecycle (`staged` -> `submitted` / `dismissed`) with tracking metadata (`submitted_at`, `upstream_issue`). Always check artifact status so subsequent sessions never mix up submitted vs pending drafts or re-submit already handled items.
