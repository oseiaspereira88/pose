# Upgrade an existing instance

**Doc type:** How-to · **Applies to:** POSE development, with v7.4.1 as the starting point

Already have `.pose/`? Skip installation. The published v7.4.1 shell installer
can force a refresh. The development script checks the archive and stops on
migration errors. Neither script replaces a reviewed migration.

## Identify your readers

```bash
git status --short
pose version
pose doctor --json
cat .pose/project.json
```

Save a coherent backup including untracked instance data, history, policy and
review evidence. Keep keys separate. Start from a clean checkpoint in a test
clone. Pin one candidate binary and check that CLI, MCP clients, hooks,
automation, report collectors and consumers of shared artifacts can move together.
A layout-1 reader can fail on a layout-2 instance. Keep the old environment
intact until the candidate passes. Check [command availability](command-compatibility.md).

## Locate files

On development builds, `pose path .pose/specs` takes a logical name. Check
that its result is a **directory**. Old paths may be regular barrier files.
Leave barriers intact. The [layout map](https://github.com/oseiaspereira88/pose/blob/main/.pose/README.md)
covers packaging and exceptions.

| v7.4.1 / layout 1, relative to `.pose/` | Layout 2 |
|---|---|
| `specs`, `roadmaps`, `adr`, `capabilities`, `changelogs`, `assessments` | `project/` + name |
| `policy`, `templates`, `rules`, `workflows`, `docs.json`, `review-profiles` | `governance/` + name |
| `indexes/validation-matrix.json`, module metadata, extension lock | `governance/` + filename |
| Other generated indexes | `index/` |
| Actions, starts, review attempts, closeout plans | `execution/` |
| Review bundles, attestations and runs | `evidence/`, grouped separately by bundle |
| `releases`, `results`, `public` | `delivery/` + name |
| `reports`, `state`, `feedback`, `contributions` | `knowledge/` + name |
| `bin` | `cache/bin` |

## Preview, then stop and inspect

With the **candidate** on PATH, `--no-self` keeps the selected binary.
`pose update --no-self --dry-run` may exit **1** with `DRY-RUN — INCOMPLETE`.
Later checks need the real layout. Do not chain an apply to that result.

1. On development run `pose migrate layout --dry-run --json`. Inspect moves,
   collisions, uncommitted paths and blockers. Resolve each diagnostic and
   recalculate the plan. Stop if consumers still need the old layout.
2. After authorization, `pose update --no-self` handles the layout transition
   and resumes a partial update. For an explicit standalone plan use
   `pose migrate layout --apply --plan-digest <digest>` with the reviewed
   digest, then complete the update. Never reuse a stale digest.
3. Inspect `git status --short`, `git diff` and **`git diff --cached`**.
   Moves may already be staged. Check instance notes, locale, local rules and
   MCP configuration. Avoid `--force` during routine updates. It can replace
   customized scaffolds and manuals.
4. Rebuild with `pose index`. On layout 2 run `pose migrate evidence --dry-run`.
   Reconcile unbound records separately. Only after reviewing the new plan
   use `pose migrate evidence --apply --plan-digest <digest>`. Keep original
   seals. Compare bundle IDs, signatures and `pose review verify <bundle-id>`
   against preflight results. An empty plan says nothing about signed records.
5. Run `pose doctor`, `pose check --strict` and the project's validation
   gates. Inspect executed counts, reconnect clients and check `pose_mcp_context`.
   Review the complete diff before committing it under the project's policy.
   [Inspect effective adoption](operate.md) separately.

## Recovery

For stale plans inspect disk and Git state, then generate a fresh preview.
If an update cannot resume, keep the failed copy for diagnosis and restore
the whole checkpoint with matching readers in a separate location. Replacing
just the executable cannot undo a schema migration. Never edit signed events
to silence a failure. [Match other symptoms](troubleshooting.md).
