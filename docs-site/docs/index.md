# POSE

**Doc type:** Explanation &nbsp;·&nbsp; **Applies to:** POSE development branch · [compare with v7.4.1](command-compatibility.md)

**Spec-Driven Development for governed agentic software delivery.**

POSE (Project Operating Standard for Engineering) is an open-source
Spec-Driven Development framework for governed agentic software delivery,
built around an executable repository contract. It is the local
operating contract around humans, coding agents and CI, and it turns intent,
policy, execution, evidence and learning into versioned artifacts and
deterministic gates:

```text
discover → specify → route → execute → prove → close → learn
    ▲                                              │
    └──────────── repository-owned context ────────┘
```

It is not another coding agent and does not replace your language toolchain.
Agents propose and execute changes; POSE defines the conditions under which
those changes are ready, valid, reachable and complete.

## Choose your next step

| Your goal | Guide |
|---|---|
| Connect a coding agent | [Start MCP over stdio](mcp.md) |
| Unblock a delivery | [Find a symptom](troubleshooting.md) |
| Try a first governed delivery | [Quickstart](quickstart.md) |
| Understand active policy and who is waiting | [Operate an instance](operate.md) |
| Review with sealed evidence, signed identity or another agent | [Review and trust](review-and-trust.md) |
| Coordinate authority across repositories | [Multiple projects](multiple-projects.md) |
| Check deprecated spellings and compatibility aliases | [Command compatibility](command-compatibility.md) |
| Understand recent releases and pending changes | [Releases and development](evolution.md) |

The published baseline here is [v7.4.1](https://github.com/oseiaspereira88/pose/tree/v7.4.1).
This site also covers the development branch. [Compare commands and layouts](command-compatibility.md)
before using a feature from `main`. Installing an engine and adopting a policy are separate decisions.

## What makes POSE different

| Mechanism | What it changes |
|---|---|
| **Executable repository contract** | `AGENTS.md`, workflows, cumulative rules and task-aware skills travel with the code instead of living only in prompts or a hosted board. |
| **Entry and exit gates** | Definition of Ready blocks under-specified work; closeout requires completion metadata, requirement evidence and explicit follow-up disposition. |
| **Deterministic proof** | Module-aware test/lint/typecheck/build checks emit one canonical result as text, JSON, JUnit or SARIF, each tagged with an evidence class from one closed vocabulary that review profiles share. |
| **Convergent technical review** | Component-aware plans select the relevant criteria and tools; a sealed semantic/source bundle — which also seals the contracts and gates that judge it — is approved by a separate append-only attestation that may cite only evidence the bundle contains. |
| **Composition assurance** | Artifact and surface gates distinguish “a file exists” from “the capability is reachable through a production entrypoint with current evidence.” |
| **Operational learning** | Follow-ups, recurrence effectiveness and expiring knowledge keep residual work and reusable context alive without turning every note into permanent policy. |
| **Self-diagnosis** | `pose doctor` names governance that would otherwise fail only downstream: a criterion no check can satisfy, a profile left below the enforced schema, a policy key the engine silently ignores. |
| **Verifiable distribution** | The native binary ships with checksums, keyless Sigstore signatures, CycloneDX SBOMs, SLSA provenance and independent rebuild verification. |

## One engine, three interfaces

- **CLI:** scaffold, assess, validate, report, close and maintain from one native
  Go binary. Integrations and configured checks may need network access.
- **MCP:** [Compare tool permissions](mcp.md#tools) by build.
  The catalog is versioned and frozen against a golden fixture; project scope,
  policy and safe validation orchestration are explicit.
- **CI:** GitHub Action, pre-commit hooks and the same validation matrix promote
  local policy into reproducible delivery gates.

## Analytics without manual counters

POSE automatically observes recognized local CLI commands and authorized
project-backed MCP calls. `pose usage` reports tools, outcomes, latency and the
lifecycle of structured findings without asking agents to maintain `count++`.
The privacy-bounded journal stays outside the worktree and excludes arguments,
output, paths, source content and personal/project identity.

Adoption metrics derive first value and retention from POSE's own governed
history. DORA uses explicit deployment and incident events to report the five
current, production-scoped metrics. These planes remain intentionally separate:
tool activity never masquerades as delivery performance. See
[Analytics and delivery metrics](analytics.md).

## Start here

[Verify a release archive](quickstart.md#install) before installing into a new repository.
If the project already has `.pose/`, [inspect the upgrade path](upgrade.md) first.

## License and boundary

POSE core is Apache-2.0 and runs entirely in your repository without a Harne8
account or mandatory telemetry. The optional Harne8 Platform composes durable
multi-team orchestration, visual operation and centralized policy distribution;
it is not an artificial gate inside the local engine.
