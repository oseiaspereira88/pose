# Recover a blocked delivery

**Doc type:** How-to · **Applies to:** POSE v7.4.1 and [development](command-compatibility.md)

Start with `pose version` and `pose doctor`. In an installed project inspect
`pose state --attention --json` and `pose state --governance --json`. Keep the
scope, phase, actor, exit status and diagnostic. Redact paths and identifiers
before sharing. A successful diagnostic does not establish client connectivity.

| Symptom | Safe next step | How to recognize recovery |
|---|---|---|
| Archive hash missing, repeated or different | Stop before extraction. Fetch the matching [release pair](quickstart.md#install) again and verify provenance. | Exactly one matching digest |
| Unknown command or a file where a directory was expected | Compare tag, layout and reader. Follow [upgrade](upgrade.md). | Compatible binary resolves the actual directory |
| `DRY-RUN — INCOMPLETE` | Inspect the layout plan and blockers in a clone. | Reviewed moves and clean post-update checks |
| `spec.ready=false` | Run `pose lint-spec <slug> --ready-check`. Fill real intent, identified requirements and plan. Check dependencies and unresolved decisions. | `pose start spec:<slug>` previews the intended work |
| Validation passes with zero steps | Inspect `pose validate --explain` with the same filters. Check the [exact matrix key](monorepo-recipes.md), prerequisites and conditions. | Expected checks executed or valid carry explained |
| Missing artifact attribution | Compare claims and observed changes with `pose artifact-check --spec <slug>`. Check history depth, slug and trailers. | Each claim has an attributable change |
| Pending judgment, stale bundle or ineligible reviewer | [Review the subject](review-and-trust.md). Supply evidence of the required class for that component, reseal changed inputs and select an eligible reviewer. | Fresh, approved attestation verifies |
| Close waits with exit 3 | Give the sealed ID to the reviewer. Keep the plan and resume it after approval. | Terminal status and recorded evidence |
| Unknown project, stale context or denied access | Reconnect, inspect `pose_mcp_context`, root binding, principal and [authority](multiple-projects.md). | Explicit project and fresh revision agree |
| Expired or rejected cursor | Restart [pagination](mcp.md#pagination-and-catalog-stability) with the same filters. Discard the partial collection. | One complete generation |

If a retry would write, first read the current record. Preserve the request ID
and idempotency key for the same operation. A new decision needs fresh authority.
