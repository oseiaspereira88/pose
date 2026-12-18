# POSE

**Doc type:** Explanation &nbsp;·&nbsp; **Applies to:** POSE development branch · [compare with v7.4.1](command-compatibility.md)

**From intent to evidence.**

POSE (Project Operating Standard for Engineering) is an **open-source engineering
governance framework**. People, AI coding agents and CI use the same rules in
Git to decide when work can start, which checks apply and what evidence is
needed to close a change.

Taking over a change? [Find pending decisions](operate.md#see-what-is-owed)
and check what the last contributor verified. Planning a feature? Use
**Spec-Driven Development (SDD)** to turn a request into testable requirements.
The [CSV export walkthrough](quickstart.md) shows how a passing test, an open
product decision and a missing link to a requirement affect the same delivery.

```text
discover → specify → start → execute → prove → review → close → learn
```

## Choose your next step

| Your goal | Guide |
|---|---|
| Decide whether to adopt POSE | [Try one handoff with your team](product-vision.md) |
| Connect a coding agent | [Start MCP over stdio](mcp.md) |
| Unblock a delivery | [Find a symptom](troubleshooting.md) |
| Try a first governed delivery | [Quickstart](quickstart.md) |
| Understand active policy and who is waiting | [Operate an instance](operate.md) |
| Choose immediate or deferred review on the development branch | [Delivery modes](review-and-trust.md#delivery-modes) |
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

POSE is Apache-2.0 and runs locally without a Harne8 account. Each project
retains its own authority even when [working across projects](multiple-projects.md).
Harne8 is an optional platform for shared orchestration, managed execution
and operations across teams.
