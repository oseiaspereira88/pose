**English** | [Português (Brasil)](README.pt-BR.md)

<div align="center">

<img src="docs-site/docs/assets/logo.svg" alt="POSE logo" width="128">

# POSE — Project Operating Standard for Engineering

**From intent to evidence.**

[![Release](https://img.shields.io/github/v/release/oseiaspereira88/pose?label=release&color=009688)](https://github.com/oseiaspereira88/pose/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/oseiaspereira88/pose/ci.yml?label=CI)](https://github.com/oseiaspereira88/pose/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/oseiaspereira88/pose?label=license)](LICENSE)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-lightgrey)
[![Docs](https://img.shields.io/badge/docs-online-009688)](https://docs.harne8.com/POSE/)

</div>

**POSE is an open-source engineering governance framework.** It gives people,
AI coding agents and CI a shared way to decide when work can start, which
checks to run and what evidence is needed to close it. The rules and decisions
live alongside the code in Git, so the next contributor can pick up where the
last agent left off.

Taking over a change? Start with the [open decisions](docs-site/docs/operate.md#see-what-is-owed).
Checking CI coverage? Inspect the [validation matrix](docs-site/docs/concepts.md#validation-matrix).
Planning a feature? Use **Spec-Driven Development (SDD)** to turn the request
into testable requirements.

Run POSE locally with one Apache-2.0 Go binary, your existing toolchain and
your choice of agent. No Harne8 account is required.

[First installation](#quickstart) · [Daily workflow](#choose-your-workflow) ·
[Connect an agent](docs-site/docs/mcp.md) · [Resolve a blocker](docs-site/docs/troubleshooting.md)

## Why POSE

**The CSV export passes its test. Should it include inactive customers?**

In the [guided example](docs-site/docs/quickstart.md), the agent records that
question for a maintainer. POSE blocks closeout until the maintainer signs an
answer. Then it flags a second gap. The passing test is missing from the trace
for requirement `R1`.

Link `R1` to `TestCustomerExportWritesCSV` and check the closeout plan again.
If policy requires a sealed review, the reviewer still has to judge the change.
A teammate can now see who made the decision, what the test covered and which
approval is pending, even after the agent session ends.

The test checks CSV formatting for two supplied values. To verify customer
selection, the reviewer needs evidence from the code that builds the list.
[See how to evaluate POSE on your own project](docs-site/docs/product-vision.md).

## Choose your workflow

**New project?** [Install the release](#quickstart) and follow one spec to
completion. **Existing project?** Run `pose version`, `pose setup --no-input`
and `pose state --attention`. Check [active policy](docs-site/docs/operate.md)
and resolve missing sources before assuming the queue is empty.

The [published baseline](docs-site/docs/command-compatibility.md) reviews and
closes each spec individually. On **development builds**, run `pose settings`
to see the effective values, their sources and any deferred review proposal.
This repository uses `deferred`. New installations default to `full`.

| When do you want to review? | Development settings | Next step |
|---|---|---|
| As soon as each spec is implemented | `gates.mode = full` | [Close the spec](#full) |
| Later, with separate evidence for each spec | `gates.mode = deferred` and `review.deferred_mode = per-spec` | [Review the queue individually](#deferred-per-spec) |
| Later, with one validation of the combined changes | `gates.mode = deferred` and `review.deferred_mode = batch` | [Run a batch](#deferred-batch) |
| Decide when you see the queue | `gates.mode = deferred` and `review.deferred_mode = auto` (default) | [Confirm the proposal](#deferred-auto) |

[Start the work](#daily-work-on-the-development-branch) the same way in both
modes. [See how the queue works](#deferred) before deferring a review. You can [implement independent specs in parallel](#parallel-work)
with either one.

## Quickstart

Use a disposable Git checkout with an initial commit. If `.pose/` exists,
stop and read the [upgrade guide](docs-site/docs/upgrade.md). The pinned
release uses layout 1. Development builds now install layout 2.
The release bootstrap can force a reinstall and overwrite local notes.

<details>
<summary><strong>Linux and macOS · checksum-verified binary</strong></summary>

This Bash block downloads to a temporary directory and replaces
`~/.local/bin/pose` after verifying integrity. To authenticate the publisher
before installation, follow [SECURITY.md](SECURITY.md#verifying-a-release).

```bash
(
  set -eu
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  V=7.4.1
  base="https://github.com/oseiaspereira88/pose/releases/download/v${V}"
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) exit 1 ;;
  esac
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  asset="pose_${V}_${os}_${arch}.tar.gz"
  curl -fsSLO "$base/$asset"
  curl -fsSLO "$base/checksums.txt"
  want="$(awk -v n="$asset" '$2 == n {print $1}' checksums.txt)"
  if [ "$os" = darwin ]; then
    got="$(shasum -a 256 "$asset")"
  else
    got="$(sha256sum "$asset")"
  fi
  [ "$want" = "${got%% *}" ] || exit 1
  tar -xzf "$asset" pose
  mkdir -p "$HOME/.local/bin"
  install -m 0755 pose "$HOME/.local/bin/pose"
)
```

</details>

<details>
<summary><strong>Windows · PowerShell (amd64)</strong></summary>

```powershell
$ErrorActionPreference = "Stop"
$V = "7.4.1"
$asset = "pose_${V}_windows_amd64.zip"
$base = "https://github.com/oseiaspereira88/pose/releases/download/v$V"
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
$zip = Join-Path $tmp $asset
$sums = Join-Path $tmp "checksums.txt"
Invoke-WebRequest "$base/$asset" -OutFile $zip
Invoke-WebRequest "$base/checksums.txt" -OutFile $sums
$matchesForAsset = @(Get-Content $sums | Where-Object {
  ($_ -split '\s+', 2)[1] -ceq $asset
})
if ($matchesForAsset.Count -ne 1) { throw "Expected one checksum" }
$want = ($matchesForAsset[0] -split '\s+')[0]
if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $want) {
  throw "Checksum mismatch"
}
Expand-Archive $zip -DestinationPath $tmp
Join-Path $tmp "pose.exe"
```

</details>

After success, put the executable directory on `PATH`. On Windows ARM use
`arm64` in the ZIP name. From the root of the new lab, install the contract.

```bash
pose version
pose install .
pose setup
```

Follow the [tutorial](docs-site/docs/quickstart.md) for identity, hooks and
the adoption commit. Then create the draft.

```bash
pose new-spec customer-export
pose suggest feature
pose lint-spec customer-export --ready-check
```

Expect `spec.ready=false` for the empty draft. In this **release** lab,
follow the [tutorial](docs-site/docs/quickstart.md) to fill in the goal,
requirement R1, artifacts and plan. Repeat the lint, preview
`pose start spec:customer-export` and apply that preview with
`--apply --digest <digest>`. Commit the start and implementation with `POSE-Spec: customer-export`. Run
`pose validate --strict` and link R1 to the test.

Inspect `pose close spec:customer-export --plan`. Resolve the signed decision,
then use `pose close spec:customer-export --apply --reviewer <id>`. At exit 3,
the reviewer inspects the sealed evidence and records a judgment. After
approval, run `pose close spec:customer-export --resume`, verify `done` and
commit the transition. [Chapter 5](https://docs.harne8.com/POSE/quickstart/#chapter-5-the-exit-gate-review-and-close)
shows both versions of this step.

## Daily work on the development branch

These examples use **main**. Check [command compatibility](docs-site/docs/command-compatibility.md)
before running them. Replace angle brackets with your own values.

```mermaid
flowchart TD
  I[Implement, test and commit] --> M{gates.mode}
  M -->|full| F[Validate and review this spec]
  M -->|deferred| Q[Keep in-progress until review]
  Q -->|per-spec| F
  Q -->|batch| B[Validate together and review by group]
  F --> V{Approved and ready to close?}
  B --> V
  V -->|Yes| C[Close this spec]
  V -->|No| R[Resolve findings or missing evidence]
```

1. **Choose the scope.** Check [AGENTS.md](AGENTS.md) and `pose suggest feature`.
   Reuse the active spec for a related fix. A changed requirement or public
   contract needs a spec. For a small unrelated adjustment, run the checks
   and commit normally. With a diff, `pose suggest --changes` helps you decide.
   Never reuse a closed spec's trailer.
2. **Start the spec.** For new work, run `pose new-spec customer-export`.
   Define R1, the plan and files. Run `pose lint-spec customer-export --ready-check`
   and inspect `pose start spec:customer-export`. When ready, run
   `pose start spec:customer-export --apply --digest <digest>` and commit the
   start. Resume an existing `in-progress` spec from its execution log.
3. **Implement and check.** Run the affected tests, trace R1 to its test and
   commit the change. For the CSV example, use
   `pose commit --spec customer-export -m "Export customers" --log "Implemented CSV" svc/export.go svc/export_test.go`.
   POSE includes the spec, updates its artifact list and adds the trailer.
   Check attribution with `pose artifact-check --spec customer-export --strict`.
4. **Check who owes a decision.** Use `pose state --attention`. Record questions
   for a maintainer with [action requests](docs-site/docs/operate.md#see-what-is-owed).
   Resolve blockers for the current phase. Then follow the active mode below.

### Full

**Review each spec as you finish it.** If `audit-download` depends on
`customer-export`, finish the export before starting the download. Independent
work can proceed in parallel. Validate the export and inspect the plan.

```bash
pose validate --strict
pose close spec:customer-export --plan
```

- If the plan reports an unknown read view, check `--plan --json`. For stale
  index inputs, [refresh and commit the generated index](docs-site/docs/troubleshooting.md#stale-index-before-closeout)
  and inspect the plan again.
- Resolve missing evidence. Apply the plan with
  `pose close spec:customer-export --apply --reviewer <id>`. If it stops for
  judgment, give the sealed bundle to an eligible reviewer. A person can
  attest, or you can [delegate the review](docs-site/docs/review-and-trust.md#delegate-a-review)
  after checking the project's independence policy.
- After approval, commit the review records separately under an authorized
  scope. Run `pose close spec:customer-export --resume` for a paused plan.
  If the records are still uncommitted, use `--commit-records <review-slug>`
  on that resume with a **different open spec** tracking the review.
- Confirm `status: done`, refresh the index and commit the transition as
  [the tutorial shows](docs-site/docs/quickstart.md). If changes are requested,
  fix them and renew the evidence and review before trying to close again.

### Deferred

**Leave the implementation committed and the spec `in-progress`.** If the
only dependencies holding up `audit-download` are specs already `in-progress`,
`pose start` can accept the start and record those dependencies. Check the
preview for other blockers.

Run the checks relevant to each change as you go. The final review and
closeout can wait. Record what remains in the execution log so another person or agent
can resume. Check `pose specs --status in-progress` and `pose settings`.
The count includes unfinished work. Above `gates.batch_ceiling` (default 5),
`pose check` warns that review is due. It does not launch or block work.

To switch an instance, preview `pose settings set gates.mode deferred`,
review the policy change, then repeat with `--apply` and commit the setting.
Use `full` to switch back. To select a review method, preview
`pose settings set review.deferred_mode per-spec` and follow the same process.
The choices below apply only in `deferred`.

#### Deferred auto

Read the proposal from `pose settings`. With one waiting spec POSE proposes
`per-spec`. With two or more it proposes `batch`. Ask the person responsible
to confirm before dispatch. Check which specs are ready for review.

#### Deferred per-spec

Take each waiting spec separately. Validate its own changes and follow the
[full review and closeout steps](#full) for that spec. A delegated review
uses its own sealed commit. Resume the next spec with its own evidence.

#### Deferred batch

Use a configured review agent and a branch containing the committed work.
Check the traces of all `in-progress` specs first. Choose a separate open
spec to carry the batch commits. **The spec named by `--trailer` is skipped.**

1. Run `pose review batch prepare --trailer <batch-slug> --lead <vendor/model>`
   with the implementer's identity. POSE creates a worktree, validates the
   combined revision and seals each eligible scope.
2. Inspect `pose review batch status`, then use `pose review batch run` to
   review the groups. Return to `status` after an interruption. Follow
   `review_batch.next_action` to wait, resume or triage.
3. Decide each follow-up with
   `pose review batch triage <slug> <follow-up> fix --reason "<why>"`.
   Use `fix` for a correction and a fresh review. Substitute `wait` with a
   specific reason to defer the item. Eligible approvals close individually.
4. When the status permits, run `pose review batch finish` to merge the
   records back and remove the worktree. Check the remaining open specs.
   Commit corrections under their own specs and review them in a new round.

### After review

In either mode, run `pose check --strict` and `pose followups --open`.
An approved spec can close ahead of a dependency. POSE records the outstanding
dependency and reports it until resolved. See [dependencies and recovery](docs-site/docs/review-and-trust.md#delivery-modes).

If the project uses POSE to publish, preview `pose publish --dry-run`.
The live command runs the checks and pushes the current branch. Publishing
a branch can leave deferred specs open. Report which ones actually closed.

### Parallel work

Choose parallelism separately from review timing. `pose specs parallel-plan`
groups independent drafts with disjoint paths. `work.max_parallel_specs`
defaults to 1. Commit the specs, preview `pose specs worktree <slug>`, then
repeat with `--apply`. Work in each checkout and integrate the changes before
reviewing a combined revision. `review.batch_parallel_groups` controls reviewer
concurrency. See [settings](docs-site/docs/settings.md).

## Bring specs from another SDD tool

Already use another SDD format?

```bash
pose import spec-kit .specify/specs --dry-run
pose import openspec openspec/changes/add-2fa --dry-run
```

The importer validates the complete batch before writing, rejects symlinks,
never overwrites an existing spec and reports everything that still needs
human curation.

Full guides, including what does **not** transfer — requirement IDs are
renumbered, status and dependencies do not carry over, validation is a
placeholder — are in
[Migrating from Spec Kit](https://docs.harne8.com/POSE/migrate/spec-kit/) and
[Migrating from OpenSpec](https://docs.harne8.com/POSE/migrate/openspec/).

See [`examples/brownfield-kits/`](examples/brownfield-kits/) for
real, executable adoption journeys — direct adoption, Spec Kit import and
OpenSpec import — each with a staged visibility-to-blocking-gate guide and
a rollback story, exercised end to end by the test suite.

## What you can verify

Use these commands on the development branch. Check [release compatibility](docs-site/docs/command-compatibility.md)
before using them with an installed version.

| Question | Where to look |
|---|---|
| Is the spec ready to start? | `pose lint-spec <slug> --ready-check` |
| Who owes a decision or action? | `pose state --attention` |
| Which workflow and skills apply to a feature? | `pose suggest feature` |
| Do the configured checks pass? | `pose validate --strict` |
| Is the sealed evidence current and the review complete? | `pose review verify <bundle-id>` |
| What should the next contributor pick up? | `pose followups --open` and the handoffs in `.pose/knowledge/` |
| How are tools used and how often do we deploy? | `pose usage` for tool activity and `pose dora-metrics` for recorded delivery events |

## What is in the box

Explore the [engine architecture](pose-mcp/ARCHITECTURE.md), [core contracts](pose-mcp/internal/core/README.md), [delivery](pose-mcp/internal/delivery/README.md), [index](pose-mcp/internal/index/README.md), [review](pose-mcp/internal/review/README.md), [delegation](pose-mcp/internal/delegation/README.md), [specs](pose-mcp/internal/specs/README.md), [release](pose-mcp/internal/release/README.md), [federation](pose-mcp/internal/federation/README.md), [forecast](pose-mcp/internal/forecast/README.md), [validation](pose-mcp/internal/validate/README.md) and [settings](pose-mcp/internal/settings/README.md).

Development layout 2 paths. [Compare layouts by version](docs-site/docs/upgrade.md).

| Path or component   | Purpose                                                                                        |
|---------------------|------------------------------------------------------------------------------------------------|
| `pose` binary       | Native CLI, installer, gates, reports, metrics, housekeeping and MCP                           |
| `.pose/project/specs/`      | Living feature contracts with lifecycle and dependencies                                       |
| `.pose/governance/workflows/`  | Procedures for feature, bugfix, review, refactor, docs, recurrence, release and UI surfaces    |
| `.pose/governance/rules/`      | Built-in security, evidence and knowledge rules plus installed stack extensions               |
| `.agents/skills/`   | Portable Agent Skills; Claude-compatible links are installed                            |
| `.pose/project/roadmaps/`   | Governed roadmaps with milestone DAGs and readiness                                            |
| `.pose/knowledge/`  | TTL-governed handoffs, notes and decision logs                                                 |
| `.pose/knowledge/reports/`    | Versionable evidence and append-only JSONL history                                             |
| `.pose/index/`    | Repository, module, task, spec-graph and roadmap projections                                   |
| `pose serve-mcp`    | POSE governance tools and optional Conductor run reporters over stdio or Streamable HTTP       |
| `mcp-enforce/`      | Optional project/run-scoped identity, OPA decisions and audit                                  |
| `pose-action/`      | GitHub Action adapter for deterministic gates                                                  |

Read the [technical architecture](docs-site/docs/architecture.md) for every
component and mechanism. Read the
[capability assessment](docs-site/docs/capability-assessment.md) for current
maturity and best-of-breed gaps. The governed
[product roadmaps](docs-site/docs/product-roadmaps.md) convert those findings
into roadmaps, implementation specs and dependency-aware release gates.
POSE itself is developed under POSE-governed roadmaps and specifications,
tracked under `.pose/project/roadmaps/` and `.pose/project/specs/`.

For the difference between a published release, a branch feature and a pilot,
see [delivery and adoption evidence](.pose/knowledge/reports/pose-current-delivery-adoption-and-planning.md).

## Latest release

See the [Releases](https://github.com/oseiaspereira88/pose/releases) page
for current release notes and verified artifacts. Per-cycle notes live in
[`.pose/project/changelogs/`](.pose/project/changelogs/).

## When to adopt POSE

Try a change that often stalls when it passes from an agent to a reviewer.
Ask a teammate to find the decision, repeat the check and identify the next
action without reading the chat. Compare the time saved with the effort to
keep checks and approval rules current. For a one-off experiment, that effort
may outweigh the benefit.

[Adoption guide](docs-site/docs/product-vision.md) · [Product vision in Portuguese](POSE-PRODUCT-VISION-AND-POSITIONING.md)

## Using SDD with POSE

Keep using SDD to describe the outcome you want. If you already have specs in
Spec Kit or OpenSpec, [import and review them](#bring-specs-from-another-sdd-tool).
Once adopted, POSE owns requirement IDs, dependencies, readiness and closeout
for those specs. Maintain one authoritative lifecycle. The import is one-way.
You can still choose your editor, models, agents and CI provider.

## How POSE compares

Use the table to identify where each tool fits in your delivery process.

| Solution                                                                                   | Primary strength                                                                          | POSE's distinction                                                                                                                  |
|--------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------|
| [GitHub Spec Kit](https://github.com/github/spec-kit/blob/main/docs/reference/overview.md) | Rich SDD lifecycle with agent integrations, extensions, presets, workflows and bundles    | POSE emphasizes repository-wide governance after planning: entry/exit gates, validation evidence, recurrence and expiring knowledge |
| [OpenSpec](https://github.com/Fission-AI/OpenSpec)                                         | Lightweight, agent-neutral brownfield change proposals, deltas and archive-to-source flow | POSE adds deterministic delivery gates, module-aware validation, governed follow-ups, operational history and portfolio readiness   |
| [Kiro](https://aws.amazon.com/documentation-overview/kiro/)                                | Integrated agentic service with specs, steering and event hooks                           | POSE keeps policy in Git across editors and models                                                                   |
| [Backstage](https://backstage.io/docs/features/software-catalog/)                          | Organization-wide software catalog, templates and developer portal                        | POSE governs execution inside each repository and can feed a portal/control plane                                                   |
| CI orchestrators                                                                           | Execute pipelines and display job results                                                 | POSE decides the applicable trail, normalizes severity and preserves evidence as governed product data                              |
| Issue trackers                                                                             | Coordinate people, status and portfolio work                                              | POSE makes the engineering contract and acceptance criteria executable beside the code                                              |

## POSE and Harne8

**Use POSE on its own** to govern delivery in Git. You can also
[work across projects](docs-site/docs/multiple-projects.md) while each project
retains its own authority. A maintainer can sign a decision locally with a
registered SSH key and POSE can verify it offline.

**Harne8 is optional.** It uses POSE for governance and brings together task
orchestration (Conductor), managed execution (Harness) and code context
(GraphForge) for teams operating across repositories.

## Adopt progressively

1. **Observe a real change.** Run checks in tolerant mode and compare the
   results with the checks the team already runs.
2. **Align the rules.** Update module metadata and the validation matrix.
   Make a check blocking in CI once it reliably identifies a problem and
   contributors know how to resolve it.
3. **Agree on review.** Decide who can approve the change and when independent
   judgment is required. Keep individual review when reviewers are available
   as each spec is ready.
4. **Learn from the result.** Triage follow-ups and look for recurring failures.
   If review queues grow on the development branch, [compare delivery modes](#choose-your-workflow).
   Deferred review can still handle each spec separately.

Connect [MCP clients](docs-site/docs/mcp.md) or Harne8 when useful. Project
rules and decisions stay in Git.

Teams using pre-commit.com can enable `pose-check`, `pose-lint-spec` and
`pose-history-check`. See the [CI guide](docs-site/docs/ci.md), the
[CLI reference](docs-site/docs/cli.md) and the
[docs site](https://docs.harne8.com/POSE/) for the rest.

## Security and privacy

- Structural gates run locally. Matrix commands and configured integrations can use the network. Review them before execution.
- Telemetry is disabled by default and has no built-in collection endpoint.
- Import and module paths are confined to the project root.
- Validation uses structured program/argument arrays; legacy shell commands are
  rejected.
- Restricted knowledge is excluded from MCP reads.
- OPA-backed MCP policy fails closed on evaluation errors.
- Mutating repository work remains an execution-sandbox responsibility rather
  than a general MCP write surface.

See [SECURITY.md](SECURITY.md) for reporting vulnerabilities.

## Current product boundary

Evidence covers the checks that ran and the scope they examined. Reviewers
judge whether that scope is sufficient. Roadmaps model dependencies and
readiness. Team capacity needs a separate assessment. [DORA metrics](docs-site/docs/analytics.md)
require explicit deployment and incident events. Closing a spec alone says
nothing about production performance.

See the [capability assessment](docs-site/docs/capability-assessment.md) for
the scope and limits of each mechanism.

## License

Apache-2.0 — see [LICENSE](LICENSE) and [NOTICE](NOTICE).

Contributions are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md).

POSE is open source under Apache-2.0 and is developed in the open as a
standalone project. It also powers the governance model used by **Harne8**.
