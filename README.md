**English** | [Português (Brasil)](README.pt-BR.md)

<div align="center">

<img src="docs-site/docs/assets/logo.svg" alt="POSE logo" width="128">

# POSE — Project Operating Standard for Engineering

**Turn AI-assisted engineering into a repository-owned, machine-checkable
delivery system.**

[![Release](https://img.shields.io/github/v/release/oseiaspereira88/pose?label=release&color=009688)](https://github.com/oseiaspereira88/pose/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/oseiaspereira88/pose/ci.yml?label=CI)](https://github.com/oseiaspereira88/pose/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/oseiaspereira88/pose?label=license)](LICENSE)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-lightgrey)
[![Docs](https://img.shields.io/badge/docs-online-009688)](https://docs.harne8.com/POSE/)

</div>

**New here?** [Start in a Git lab](#quickstart) and watch a gate explain why
an empty spec cannot start. **Already installed?** [Check the version and policy](docs-site/docs/operate.md)
before upgrading. [Connect an agent](docs-site/docs/mcp.md) or
[diagnose a blocked delivery](docs-site/docs/troubleshooting.md).

**Spec-Driven Development for governed agentic software delivery.**

POSE is an open-source Spec-Driven Development framework for governed agentic
software delivery. It turns specifications, policy, execution, evidence,
follow-ups and engineering knowledge into a repository-owned, machine-checkable
delivery system. One native Go binary,
Apache-2.0, local-first.

```mermaid

flowchart LR
  D[discover] --> S[specify] --> G[start] --> E[execute] --> P[prove] --> V[review] --> C[close] --> L[learn]
  L -. repository-owned context .-> D

```

Coding agents are increasingly capable of implementing work. POSE governs the
conditions around that work:

- what is ready to start;
- which requirements and rules are authoritative;
- which workflow and checks apply;
- what evidence proves completion;
- how residual work must be dispositioned;
- what engineering knowledge should survive the session.

The repository stays the source of truth while agents, models, IDEs and CI
providers change.

POSE is not another coding agent, IDE or project board. It is the engineering
contract that humans, agents and CI execute against.

## Why POSE

Spec-Driven Development improved the path from intent to implementation:
requirements stopped living only in the prompt.

POSE extends that idea across the rest of delivery. The same contract that
defines the work also determines when it is ready to start, which rules apply,
which checks must pass, what evidence proves the delivery, how leftover work
is dispositioned, and what should be remembered next cycle.

A spec is not successful merely because code was generated. POSE gates
readiness before execution and closeout after it, using repository-native
checks and versioned evidence.

**The agent can say it finished. POSE requires the repository to prove it.**

## Agent-neutral, lifecycle-authoritative

POSE works with different coding agents through repository instructions,
portable skills, the CLI and MCP. It does not pick your agent, model or editor.

POSE is itself an SDD framework. When adopted, it owns the authoritative
specification and delivery lifecycle for that repository — requirement IDs,
status, dependencies, readiness, definition of done, closeout and knowledge.

Running a second base SDD framework over the same lifecycle creates competing
authorities for exactly those artifacts. So the current interoperability model
favours **migration over concurrent ownership**: existing Spec Kit and
OpenSpec work can be imported into POSE, reviewed, and then governed under the
POSE lifecycle.

Agent-neutral is not the same as SDD-framework-neutral. POSE is neutral about
who executes; it is not neutral about who owns the lifecycle.

## POSE today

POSE offers guided setup, explicit capability adoption, obligations by actor and
phase, signed action answers, local review issuers and bundle-derived delegated
review briefs. Each release and its notes are on the
[releases page](https://github.com/oseiaspereira88/pose/releases).

- [Operate an instance](docs-site/docs/operate.md): effective policy and next actions.
- [Review and trust](docs-site/docs/review-and-trust.md): evidence, judgment and identity.
- [Multiple projects](docs-site/docs/multiple-projects.md): authority, federation and transfers.
- [Releases and development](docs-site/docs/evolution.md): shipped changes, pending hardening and plans.

`unreleased` changes are outside the latest release; planning fragments do not
prove a functional delivery. Updating the binary and adopting optional capabilities
are separate decisions.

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

Expect `spec.ready=false`: the entry gate refuses an empty spec. Then:

1. **Make it ready.** Fill Intent, R1 and Technical Plan in the printed file
   and repeat the lint until `spec.ready=true`.
2. **Start.** `pose start spec:customer-export` prints a preview and a digest.
   Inspect it, then apply that exact preview with `--apply --digest <digest>`.
   The spec moves to `in-progress` with a recorded baseline.
3. **Implement and prove.** Commit every change with the
   `POSE-Spec: customer-export` trailer, run `pose validate --strict`, and
   trace R1 to the test that proves it.
4. **Review and close.** `pose close spec:customer-export --apply --reviewer <id>` seals the
   evidence and stops for a judgment it cannot give itself. Someone other
   than the implementer reviews the sealed subject; then `pose close --resume`
   marks the spec `done`.

The [tutorial](docs-site/docs/quickstart.md#chapter-5-the-exit-gate-review-and-close)
runs each step, including the refusals. Lint alone does not close a spec.

## How work flows on the development branch

The release above runs one spec at a time with every gate per spec. The
development branch, which POSE itself is built with, adds the pieces that
let agents carry many specs while people keep the judgments. These commands
are [absent from the latest release](docs-site/docs/command-compatibility.md).

```mermaid

flowchart LR
  P[plan] --> I[implement in parallel] --> W[wait in-progress]
  W --> B[batch: validate and seal once]
  B --> R[independent review by group] --> T[triage every follow-up]
  T -- fix --> I
  T -- wait --> C[close and record]

```

- **Commit under the spec.** `pose commit --spec <slug> -m <message> <path>...`
  writes the trailer block the change sets are read from.
- **Review independently.** `pose review bundle <scope> --seal` fixes what is
  reviewed; `pose delegate review <scope>` hands it to another agent, trying
  another vendor first, then another model, down to the floor your
  `review.json` sets (`review.independence_default`). A person can attest
  instead.
- **Defer the gates.** With `pose settings set gates.mode deferred --apply`,
  finished specs wait `in-progress` up to `gates.batch_ceiling` and
  `pose check` says when the batch is due. `pose specs parallel-plan` picks
  independent specs to implement at once, each in its own
  `pose specs worktree <slug> --apply`.
- **Review the batch.** `pose review batch prepare --trailer <slug> --lead <vendor/model>`
  validates and seals once at the batch head, `run` reviews the groups that
  `pose review groups` proposes, `triage` records `fix` or `wait`, with a
  reason, for every follow-up, and `finish` brings the records into the
  branch. An approval closes on its own once its dependencies are done.
- **Ask, do not guess.** A decision only a person can take becomes a
  `pose action` that blocks the closeout until that person signs the answer.
- **Use the machine.** `machine.jobs` sets how much of it `pose validate`
  uses; `pose cleanup` and `housekeeping.auto_cleanup` reclaim what runs leave
  under `TMPDIR`.

`pose settings` lists every key with its value and source;
[Settings](docs-site/docs/settings.md) and [Review and trust](docs-site/docs/review-and-trust.md)
explain them.

### Bring specs from another SDD tool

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

## What makes it different

AI coding tools accelerate implementation, but speed alone does not solve the
system-level problems they amplify:

- requirements remain trapped in chat history;
- agents receive inconsistent instructions;
- “done” is declared without reproducible evidence;
- follow-ups disappear into prose;
- the same failures are fixed repeatedly;
- context is lost when an agent or session changes.

POSE makes each of those concerns an explicit, versioned mechanism.

| Differentiator                            | What POSE does                                                        | Verifiable mechanism                           |
|-------------------------------------------|-----------------------------------------------------------------------|------------------------------------------------|
| **Governs delivery, not only generation** | Connects planning, execution, acceptance and learning                 | Specs + workflows + rules + evidence + history |
| **Gates both entry and exit**             | Refuses execution without readiness and refuses done without closeout | `pose lint-spec --ready-check` / `--strict`    |
| **Uses real engineering checks**          | Runs repository-native test, lint, typecheck and build commands       | `validation-matrix.json` + `pose validate`     |
| **Turns evidence into memory**            | Stores versionable reports and append-only history                    | `.pose/knowledge/reports/` + `pose report`               |
| **Closes residual work**                  | Requires a disposition for every follow-up                            | `pose followups` + closeout vocabulary         |
| **Escalates systemic failure**            | Detects recurring task failures and routes structural correction      | `pose recurrence-check` + escalation workflow  |
| **Preserves operational context**         | Gives handoffs and decisions an owner, sensitivity and TTL            | `.pose/knowledge/` + `knowledge-check`         |
| **Plans from dependencies**               | Validates spec and milestone DAGs and computes readiness              | `depends_on`, roadmaps, `pose_spec_readiness`  |
| **Reviews an immutable subject**          | Separates the sealed review input from its append-only attestation    | `pose review bundle` / `attest` / `verify`     |
| **Keeps the reviewer independent**        | Routes review to another vendor or model than the implementer          | `pose delegate review` + `review.json` floor   |
| **Scales gates to many specs**            | Validates and seals once per batch, then reviews and triages by group | `gates.mode deferred` + `pose review batch`    |
| **Works across agents**                   | Exposes short instructions, portable skills and MCP tools             | `AGENTS.md`, Agent Skills, `pose serve-mcp`    |
| **Keeps control local**                   | Runs offline and stores the source of truth in Git                    | One CGO-free binary; no hosted dependency      |

## What is in the box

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

## Latest release

See the [Releases](https://github.com/oseiaspereira88/pose/releases) page
for current release notes and verified artifacts. Per-cycle notes live in
[`.pose/project/changelogs/`](.pose/project/changelogs/).

## Where POSE is strongest

POSE's core advantage is **closed-loop governance**. Spec authoring is only the
first step. The system also checks whether a spec is ready, routes the correct
workflow, executes deterministic quality gates, records the acceptance
evidence, forces residual work to be triaged and detects when local fixes should
become systemic improvements.

That combination is especially valuable for:

- teams using more than one coding agent or model provider;
- brownfield repositories where architecture and checks already exist;
- regulated or high-accountability delivery;
- monorepos with different stacks and module criticalities;
- platform teams standardizing engineering without forcing one IDE;
- organizations preparing for governed agent orchestration.

POSE deliberately carries more lifecycle structure than lightweight SDD
approaches. If your only goal is to turn a prompt into a short-lived
implementation plan, that governance will not pay for itself. POSE is built for
repositories where readiness, deterministic validation, evidence, residual work
and reusable engineering context actually matter.

## POSE and other SDD frameworks

POSE is itself a complete Spec-Driven Development framework. When adopted, it
owns the authoritative lifecycle for specifications, requirements,
dependencies, readiness, delivery evidence, follow-ups and learning.

Running two base SDD frameworks over the same lifecycle creates competing
authorities for those artifacts — who owns requirement IDs, status,
dependencies, the definition of done, closeout. For that reason POSE favours
**migration interoperability rather than concurrent lifecycle ownership**:

```mermaid

flowchart LR
  SK[Spec Kit] --> I[import]
  OS[OpenSpec] --> I
  I --> P[POSE lifecycle]

```

Existing work is imported, reviewed, and then governed under POSE — see
[Bring specs from another SDD tool](#bring-specs-from-another-sdd-tool).

## How POSE compares

The tools below are adjacent rather than interchangeable. The useful question
is not “which tool wins?” but “which part of delivery does each tool make
authoritative?” The SDD frameworks in the first two rows are the exception
noted above: POSE imports from them rather than running alongside them.

| Solution                                                                                   | Primary strength                                                                          | POSE's distinction                                                                                                                  |
|--------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------|
| [GitHub Spec Kit](https://github.com/github/spec-kit/blob/main/docs/reference/overview.md) | Rich SDD lifecycle with agent integrations, extensions, presets, workflows and bundles    | POSE emphasizes repository-wide governance after planning: entry/exit gates, validation evidence, recurrence and expiring knowledge |
| [OpenSpec](https://github.com/Fission-AI/OpenSpec)                                         | Lightweight, agent-neutral brownfield change proposals, deltas and archive-to-source flow | POSE adds deterministic delivery gates, module-aware validation, governed follow-ups, operational history and portfolio readiness   |
| [Kiro](https://aws.amazon.com/documentation-overview/kiro/)                                | Integrated agentic service with specs, steering and event hooks                           | POSE is editor/model neutral, offline and owned by the repository                                                                   |
| [Backstage](https://backstage.io/docs/features/software-catalog/)                          | Organization-wide software catalog, templates and developer portal                        | POSE governs execution inside each repository and can feed a portal/control plane                                                   |
| CI orchestrators                                                                           | Execute pipelines and display job results                                                 | POSE decides the applicable trail, normalizes severity and preserves evidence as governed product data                              |
| Issue trackers                                                                             | Coordinate people, status and portfolio work                                              | POSE makes the engineering contract and acceptance criteria executable beside the code                                              |

POSE does not replace the specialist strengths above. It provides the
governance spine that remains stable while agents, editors, CI providers and
portals change.

## POSE and Harne8

POSE is Apache-2.0, local-first and complete within its domain: it needs no
Harne8 account and no hosted service to do its job. Harne8 uses POSE as its
governance engine and solves a different problem — the one that appears when
the unit stops being a repository.

| POSE governs a repository             | Harne8 governs a portfolio                        |
|---------------------------------------|---------------------------------------------------|
| Repository-local specs and roadmaps   | Visual multi-project portfolio                    |
| Workflows, rules and portable skills  | Durable task orchestration through Conductor      |
| Deterministic validation and evidence | Governed agent execution through Harness          |
| Local insights and recurrence         | Central reliability, cost and policy views        |
| Native MCP governance API             | Context enrichment through GraphForge             |
| Optional OPA policy enforcement       | Central identity, approvals, audit and operations |

Identity follows the same rule: a maintainer proves an answer with an SSH key
the project registered (`pose identity add`, verified offline), and Harne8's
issuer is one more emitter of that same proof, not a requirement for it.

The boundary is intentional, and it is not a paywall: nothing is withheld from
POSE to create demand for Harne8. They govern different scopes. Harne8 becomes
relevant when repository-local governance stops being enough — many
repositories, many people, shared policy, central approvals.

## Adopt progressively

1. **Observe:** install POSE and run checks in tolerant mode.
2. **Align:** customize module metadata, rules and the validation matrix.
3. **Enforce:** make stable required checks blocking in CI.
4. **Review:** register reviewers and require an independent judgment
   before `done`.
5. **Learn:** generate reports, triage follow-ups and enable recurrence checks.
6. **Scale:** defer the gates to batches when agents carry many specs, and
   connect MCP clients or Harne8 without moving the source of truth out of
   the repository.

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

POSE currently provides a strong local governance engine, not a hosted
multi-team service. Its local reports are auditable Git artifacts, not signed
supply-chain attestations. Roadmaps express dependency/readiness, not team
capacity. Local insights summarize POSE outcomes, not deployment or incident
performance.

Those limits are explicit in the
[capability assessment](docs-site/docs/capability-assessment.md), alongside the
work required to reach the next maturity level.

## License

Apache-2.0 — see [LICENSE](LICENSE) and [NOTICE](NOTICE).

Contributions are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md).

POSE is open source under Apache-2.0 and is developed in the open as a
standalone project. It also powers the governance model used by **Harne8**.
