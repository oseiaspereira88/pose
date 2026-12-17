# Command compatibility

**Doc type:** Reference · **Applies to:** POSE 7.x (published baseline v7.4.1)

Start with `pose version` and the binary's provenance. A development build
can share its version prefix with the tag. Short help lists only selected forms.

## Pick the right reference

| Task | [v7.4.1 manual](https://github.com/oseiaspereira88/pose/blob/v7.4.1/POSE.md) | [Development CLI](cli.md) |
|---|---|---|
| Schedule reviews | Use the individual closeout plan. The tag has no `gates.mode` setting. | [Choose `full` or `deferred`](review-and-trust.md#delivery-modes). Deferred review can use `per-spec`, `batch` or `auto`. |
| Commit and close | Use Git with `POSE-Spec: <slug>`. Resume a paused plan with `pose close spec:<slug> --resume` after approval. | `pose commit --spec` attributes paths. Review records must enter history before closing. Use `--commit-records` with a separate authorized scope when needed. |
| Delegate a review | The `review` subcommand `dispatch` previews `<bundle-id-or-scope> --via <adapter>` on this tag only | `pose delegate review <scope> --agent <id>` uses the agent registry. Recheck access and independence before execution. |
| Locate specs | `.pose/specs/`, schema 1 | `pose path .pose/specs` resolves `.pose/project/specs` in layout 2 |
| Upgrade | Stay on a compatible schema | [Preview layout and evidence separately](upgrade.md) |
| Connect MCP | [Tagged catalog](https://github.com/oseiaspereira88/pose/blob/v7.4.1/pose-mcp/internal/mcpserver/testdata/tool-catalog.golden.json) | [Current permissions](mcp.md#tools) |

The following command families are **absent from the tag**, even if the
site links to them. Use a matching development build for `activity`,
`changelog-fill`, `cleanup`, `commit`, `delegate`, `fixes`, `insights`,
`path`, `publish`, `runtime` and `settings`. The tag also lacks `pose review batch`,
`pose specs parallel-plan`, `pose specs worktree` and `pose suggest --changes`.
Check more than the verb name when porting scripts. Inspect inputs, effects and output on the target build.

## Deprecated, supported and refused

| Older form or confusing name | Status | Use or interpretation |
|---|---|---|
| `pose validate --json <path>` | Deprecated, still accepted with a warning | Use `pose validate --json-out <path>` for a file. In v7.4.1, bare `pose validate --json` is refused because it still requires a path. |
| `pose release-notes --version vX.Y.Z` | Supported compatibility alias | Prefer `pose release notes --version vX.Y.Z`. Both read the prepared immutable snapshot; neither freezes pending fragments. |
| `pose review record <scope> …` | Supported compatibility entrypoint | For the sealed path, prepare a bundle and record a separate attestation. `record` still requires a current sealed bundle when that policy is active. |
| `pose new-spec <slug> --legacy` | Supported layout option | It creates `<slug>/spec.md`. Use the default dated file or `--folder` for new work; existing legacy layouts remain readable. |
| `pose migrate v7 --dry-run` | Supported read-only inventory | Despite its name, it does not apply a version upgrade or rewrite sealed records. Use `pose update` for the supported instance upgrade flow. |
| A validation check with a shell `command` string | Unsupported | Declare `program`, `args` and optional `env` in the validation matrix. |
| `brew install --formula <url>` | Unsupported Homebrew path | Use the verified release archive while a supported tap is unavailable; see [package channels](package-channels.md). |

`pose release-notes --preview` remains a read-only preview of pending fragments;
it does not prepare or publish a release. Prefer the governed release plan when
you also need eligibility, version and blocker checks.

Do not rewrite historical evidence just because it names an older command.
Update executable instructions and examples; preserve dated release notes and
frozen review records as history.

## JSON flags differ by command

For a gate such as `pose check`, `--json` selects the shared gate result.
In the published v7.4.1 binary, `pose validate --json` without a value exits 2;
use `--json-out <path>` and read that file when integrating validation results.
The deprecated spelling is the form that **includes** a path, not a stdout switch.

A review plan, an Attention projection and governance stats have different
schemas because they represent different domain objects. Read each command's
reference before binding an automation to fields.

`--json-out` is supported by the machine-channel gates; it is not a universal
flag for every command. With `validate`, the output path stays inside the
project. Parser errors and progress can still be written to stderr. Preserve
stderr and the exit code when diagnosing automation failures.

New typed closeout operation results, stricter parsers and recovery flags on
the development branch remain [unreleased](evolution.md#on-the-development-branch-not-in-v741).
They must not be inferred from the v7.4.1 command catalog alone.

## Inspect safely

```bash
pose version
pose --help
pose validate --help
pose release --help
pose review --help
```

Use the [CLI reference](cli.md) for the command map, [instance operation](operate.md)
for effective adoption and [releases and development](evolution.md) for availability.
Help explains syntax; a write still needs the applicable preview, current digest,
authority and evidence.
