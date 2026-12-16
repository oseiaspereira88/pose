# `.pose/`: where POSE keeps this project's records

`.pose/project.json` declares the layout (`layout_version`). In layout 2,
the default, every record sits in one family by purpose:

| Family | Holds | Edited by |
|---|---|---|
| `project/` | specs, roadmaps, ADRs, capabilities, changelog fragments, assessments | the team, through POSE verbs |
| `governance/` | policy, rules, workflows, templates, review profiles, the validation matrix and module metadata | the operator |
| `execution/` | resumable work in flight: starts, action requests, closeout plans, review attempts | POSE |
| `evidence/` | append-only proof: review bundles, attestations, conclusions, runs, ledgers | POSE |
| `delivery/` | releases and the validation results seals cite | POSE |
| `knowledge/` | memory across sessions, reports, feedback, contributions, engine state | the team and POSE |
| `index/` | the published index set and its current generation | `pose index` only |
| `cache/` | anything rebuildable; not versioned | POSE |

`project.json`, `schema-version`, `LICENSE`, `NOTICE` and this file stay at
the root. A file named after a layout-1 directory (`specs`, `policy`, …) is a
barrier that stops engines from before layout 2; leave it in place.

An instance still at layout 1 keeps the earlier directories; `pose update`
migrates it when its plan is unambiguous, and `pose migrate layout` shows the
plan.

## Three common routes

- **Start a change.** Write the spec under `project/specs/` (`pose new-spec`),
  follow `governance/workflows/feature.md` and the rules in
  `governance/rules/`; `pose start` records the start under `execution/`.
- **Review and close.** The review's bundle, attestations and conclusions land
  under `evidence/`, the closeout plan under `execution/closeout-plans/`, and
  a release under `delivery/releases/`.
- **Pick up context.** Read `knowledge/` for memory and reports and `index/`
  for the generated maps (`pose index` rewrites them; never edit them).

A script asks `pose path <ref>` where a path lives instead of spelling it, so
it reads either layout.
