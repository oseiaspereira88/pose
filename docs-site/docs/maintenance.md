# Maintenance and releases

**Doc type:** Reference · **Applies to:** POSE development · [command index](cli.md)


## Capability assessment

| Command | Purpose |
|---|---|
| `pose assess` | Validate `.pose/project/capabilities/assessment.md`: schema, typed evidence resolution, stable mechanism ids, staleness vs. policy |
| `pose assess init` | Scaffold the artifact with the method's 16 default mechanisms |
| `pose assess snapshot` | Append the current score vector to `history.jsonl` (append-only; no-op when unchanged) |
| `pose assess diff [--from <ts>] [--to <ts>] [--against <project-id>] [--json]` | Mechanical comparison between two snapshots (raised/lowered/added/retired), or a score matrix against another authorized root |
| `pose assess stale [--json]` | List mechanisms currently marked assessment-stale, with their pending trigger(s) |
| `pose assess request --mechanism <id> [--reason <text>]` | Manually mark one mechanism stale (the same path a UI-driven "flag for reassessment" action would call over MCP) |

Scores are human judgment (0-5; the target is not always 5) — the mechanism
validates structure and evidence, it never computes a score. Evidence uses
typed references (`spec:`/`report:`/`adr:`/`knowledge:`/`doc:`/`commit:`/
`check:`/`url:`); local types must resolve, the rest are syntactic
(offline contract). `pose check --strict` runs the same validation when the
artifact exists (opt-in by presence). Staleness thresholds live in
`.pose/governance/policy/capabilities.json` (defaults: 30 days / 200 commits).

**Reassessment triggers** (spec `pose-capability-assessment-triggers`): a
post-event hook consumer marks a mechanism assessment-stale whenever a spec
closeout reaches components that materialize it — resolved via
`components_hit` when GraphForge is configured, or by matching the event's
touched files against a mechanism's declared `paths:` globs (a manual,
semicolon-separated fallback field on the mechanism) when it is not. A stale
mark never touches the score; it only records `since`/`trigger`/`hits` on
the mechanism and projects a synthetic, owned follow-up (origin
`capability:<mechanism>`) into `pose followups --open`, so the reassessment
demand is cobrável without a second store. `pose assess snapshot` clears
every pending mark on the mechanisms it scores, linking the clearance to the
new snapshot in `history.jsonl`. Without a component map and without any
`paths:` declared, the event logs a visible
`capability_mapping_unavailable` outcome instead of marking anything
silently. Anti-noise thresholds (`min_hits`, hit `level`, the follow-up's
default owner/review SLA) share the same `.pose/governance/policy/capabilities.json`
policy file.

## Docs governance

| Command | Purpose |
|---|---|
| `pose docs-init [--profile library|service|cli|monorepo]` | Scaffold `.pose/governance/docs.json` with a profile's recommended `roots` — a recommendation, never mandatory |
| `pose docs-check [--json] [--explain <rule>]` | Validate the manifest: declared docs exist, undeclared docs are flagged, frontmatter/links/typed references resolve, staleness, and a security scan |
| `pose docs-review resolve <doc> [--no-change --reason <text>] [--commit <sha>]` | Close a doc's pending review marks: `updated` (default, captures the current commit unless `--commit` is given) or `no_change_needed` (`--reason` required) |
| `pose docs-review request <doc> [--reason <text>]` | Manually mark one doc for review (the same path a UI-driven "flag for review" action would call over MCP) |
| `pose docs-review request --all-stale` | Bridge every doc `docs-check` reports `stale` into an active, owned review-pending demand, in one call |

Opt-in by presence of `.pose/governance/docs.json` — a project without the manifest
stays valid everywhere, same mechanic as the capability assessment above.
The manifest declares `roots` (governed doc directories) and `entries`
(one per doc: `path`, `doc_type` — Diátaxis `tutorial`/`howto`/`reference`/
`explanation`, or a custom value — `topics`, `owns`, `applies_to`,
optional `review_after`). Each declared doc needs a YAML frontmatter block
with at least `title` and `doc_type`. Eight deterministic, offline rules —
`missing`, `undeclared`, `missing_frontmatter`, `broken_link`,
`broken_reference`, `broken_pose_path` (a cited `.pose/` path that does not
exist, or a layout-1 spelling in a layout-2 instance), `stale`, `security`
— each with a configurable
severity (`error`/`warning`/`off`) in the manifest's `severities` field;
`pose docs-check --explain <rule>` documents the rationale. Staleness
compares an entry's own `review_after` (an absolute date) or, when unset,
the manifest's `default_review_days` counted from the doc's last touching
commit. The security scan reuses the same deterministic, offline
unsafe-instruction/secret-shaped pattern scan skills already run — defense
in depth, not a substitute for the dedicated gitleaks gate. `pose check
--strict` incorporates `docs-check` when the manifest exists (opt-in by
presence, same mechanic as capabilities); errors block, warnings surface
without blocking. Tool MCP: `pose_docs_state`.

**Review-pending triggers** (spec `pose-docs-assessment-followups`, third
consumer of the same post-event hook registry as the capability
reassessment triggers above — reused unmodified): a `docs-review`
consumer, registered on `spec_closeout`, resolves which components/files a
closeout reached (`components_hit` when configured, matched against
`owns:` entries declared as `component:<id>`; otherwise the event's
touched files matched against each doc's `owns:` paths/globs — a
directory prefix like `"site"` covers every file under it) and marks
every doc whose declared area was reached as review-pending — never
editing the doc itself. Marks accumulate in an append-only log, never
inside the doc's own file, and project a synthetic, owned demand into
`pose followups --open` (origin `docs:<doc-path>`), reusing the owner
declared on the manifest entry when present. `pose docs-review resolve`
closes every mark currently pending on a doc at once, recording the
outcome; `docs-check`'s own output (and `pose_docs_state`) additively
list what's still pending. Without a component map and without any
`owns:` declared, the event logs a visible signal instead of marking
anything silently — same degrade-by-absence contract as the capability
triggers, except here the path fallback is the mechanism's full-strength
path (`owns:` is expressed as paths by default), not a lesser one.
Anti-noise threshold (`min_hits`, hit `level`, the demand's default
owner/review SLA) is configurable, sharing the same policy shape as the
capability triggers in its own file (optional; absent means these same
conservative defaults).

## Cross-repository portfolio

| Command | Purpose |
|---|---|
| `pose portfolio-projection [--projects-dir DIR] [--max-staleness-days N] [--json]` | Reconcile dependencies, readiness, ownership and criticality across authorized repositories |

Only repositories registered via `HARNE8_PROJECTS_DIR` (or explicit
`POSE_PROJECT_ROOTS`) — the same allowlist the MCP server already uses —
ever enter a projection; nothing is discovered by an open filesystem
walk. Add `depends_on: xref:<project_id>/<spec-slug>` to a spec to
declare a cross-repository dependency (additive to the existing
`other-spec` / `milestone:...` / `roadmap:...` forms). The projection is
persisted to `.pose/knowledge/reports/portfolio-projection.json`, explains every
blocked, stale or unauthorized/unknown cross-reference explicitly, and
tombstones artifacts that disappeared since the last run rather than
silently dropping them. Repositories remain authoritative; the
projection is a reconciled read, never a write back to another
repository.

## Harness evidence reconciliation

| Command | Purpose |
|---|---|
| `pose reconcile-evidence record --run-id ID --request-id ID --execution-id ID --plan-digest SHA --status success|failure --source harness|manual [--result-digest SHA] [--allow-supersede]` | Reconcile a Harness execution result into local evidence, identity-bound to the submitting Execution Identity |
| `pose reconcile-evidence list [--request-id ID] [--json]` | List recorded evidence |
| `pose reconcile-evidence housekeeping <list-expired|purge> [--older-than-days N] [--apply]` | Retention for evidence records |

A second record for a `request_id` that already has evidence is rejected
unless `--allow-supersede` is passed — and even then the prior record is
never edited or removed, only superseded by a new, explicitly-linked one.
See [architecture: Harne8 control-plane composition](architecture.md#mechanism-15-harne8-control-plane-composition).

## Import existing SDD specs

```bash
# Preview every spec-kit feature under the tree without writing files.
pose import spec-kit .specify/specs --dry-run

# Import an OpenSpec capability, specs tree, or change directory.
pose import openspec openspec/changes/add-2fa
```

The importer is native, deterministic, and offline. It accepts a single
`spec.md`, a feature/capability directory, or a supported specs tree. spec-kit
imports consume sibling `plan.md` and `tasks.md` when available; OpenSpec
change imports consume `proposal.md`, `design.md`, `tasks.md`, and capability
specs below `specs/`.

Every unit becomes `.pose/project/specs/<slug>/spec.md`. POSE validates the complete
batch before writing, never overwrites an existing destination, rejects
symlinks, and reports every source section that still needs human curation.
Use `pose lint-spec <slug> --ready-check` after reviewing that report. The
first version intentionally does not support force-overwrite, bidirectional
sync, custom spec-kit presets, or OpenSpec schemas outside the documented
behavioral/change layout.

## Open-Source POSE Contributor Mode

`pose report-limitation --title "..."` writes local feedback. With contributor mode active
it also stages a draft. Its `--submit` flag can send an issue to GitHub.
Check mode and get permission before invoking it.

Obtain consent **before** staging a sanitized draft. Show it locally, request
separate approval before `pose contribute submit`, then verify the outcome.
Use `pose contribute mark-submitted` for an existing submission or `pose contribute dismiss`
to retire a draft. Inspect destination, identity and payload before any transfer.

| Command | Purpose |
|---|---|
| `pose contribute enable [--target <dir>]` | Opt into POSE open-source contribution; injects governed instructions into `AGENTS.md` and `POSE.md` |
| `pose contribute disable [--target <dir>]` | Disable contributor mode and remove contributor sections |
| `pose contribute status [--json]` | View contributor mode status, staged count, and privacy guardrails |
| `pose contribute stage --title "..." [--type bug|enhancement|limitation] [--body "..."]` | Stage a structured feedback artifact in `.pose/knowledge/contributions/` |
| `pose contribute list [--json]` | List all staged feedback contributions awaiting developer adjudication |

When enabled, agents ask for developer confirmation before staging feedback, bug reports, or stack extension proposals under `.pose/knowledge/contributions/`. They ask separately before submitting anything to upstream GitHub (`oseiaspereira88/pose`). Staged feedback strictly isolates POSE engine behavior and is prohibited from containing proprietary source code, internal hostnames, or credentials.

## Maintenance

| Command | Purpose |
|---|---|
| `pose install <dir> [--locale <tag>] [--skip-mcp] [--force] [--no-backup] [--allow-non-git] [--project-id ID] [--project-name N]` | Install POSE into a Git repository and run the strict gate |
| `pose update [--dry-run] [--force] [--no-self] [--locale <tag>]` | Update the binary to the latest release and migrate the instance; `--no-self` keeps the current binary, `--force` can replace manuals, scaffolds, rules, workflows and MCP config. [Inspect a backup first](upgrade.md) |
| `pose doctor [--json] [--fix [--yes] [--only <check>]]` | Read-only diagnostics; `--fix` previews confined remediation, `--fix --yes` applies and rechecks it |
| `pose cleanup [--json] [--apply]` | Lists what the engine left under TMPDIR, and this repository's dangling worktree registrations; `--apply` removes what no live run uses |
| `pose knowledge-housekeeping <op> [--apply]` | List/archive/purge expired knowledge |
| `pose reports-housekeeping <op> [--apply]` | Same for reports (never touches `history/`) |
| `pose hooks <install|uninstall|status>` | Git hooks: pre-commit check, post-merge reindex |
| `pose serve-mcp [--stdio]` | Start the MCP server (unified binary) |
| `pose version` | Binary version + instance schema version |

`pose update` replaces its own binary first and then hands off to it, so
migrations shipped with the new engine apply on the update that delivers them.
Managed manuals (`AGENTS.md`, `POSE.md`) are merged rather than overwritten:
sections the instance owns keep their content, and an edit the instance made
that a merge cannot keep in place is saved to `<file>.pose-backup` and reported.
The manifest records what POSE wrote to each section, so a release rewording
one of its own sections is not mistaken for such an edit. Machinery (rules,
workflows, templates, skills) is replaced file by file; the delivery manifest
records the digest of each file POSE delivered, so only a file the instance
edited since is backed up — a file a release changed and nobody touched is
refreshed quietly. A run that has delivered
its files but finds the instance's own state invalid — a corrupt changelog
fragment, say — reports that through the final gate, which says whether the
failure predates the run; nothing is rolled back.

`pose doctor` diagnoses the instance without changing it. Beyond the binary,
dependencies, schema, skills, hooks and MCP configuration, it reports:

- `review.evidence-vocabulary` — a selected review profile demands a class no
  check may emit;
- `validate.class-producers` — a selected profile's criterion accepts only
  classes no registered check produces;
- `validate.evidence-class-coverage` — registered checks declare no
  `evidenceClass`, so their results never reach a review;
- `review.profile-schema` — a review profile below the schema the engine
  enforces, with the command that migrates it;
- `review.contract-adoption` — a governance contract with no adoption date;
- `review.scope-change-set` — a spec that `delivers:` a target but has no
  attributed change set;
- `<policy>.policy-keys`, for the review, delivery, artifact, capability, docs,
  release, state, changelog and definition-of-ready policies — keys the engine
  does not read, which is how a misspelled setting silently does nothing;
- `policy.delivery-roots`, `policy.artifact-roots`,
  `instance.config-completeness`, `machinery.retired-on-disk`,
  `module-metadata.orphan-entries`, `validate.redundant-workspace-execution`
  and `rules.stack-extension-available`.

`pose cleanup` lists what the engine left under TMPDIR: the runtime
directory of a delegated review or task whose process was killed, and the
scratch directories of `pose index`, `pose publish` and the extension
catalog. Each of them records its owning process in `.pose-owner.json` and
holds a lock while it runs, so it is collected once that process is gone
and kept while it runs; a scratch directory without an owner (one an
earlier engine created) is collected after
`housekeeping.unowned_retention_hours` (72 by default) without a change,
while a review runtime without an owner naming its project is kept until it
is removed by hand. A runtime whose run could not confirm that its
processes ended is kept until it is removed by hand, and one whose review
was interrupted and can still be resumed is kept for the retention after
its process ends. Only directories of the engine's own names,
created by the current user, are judged. It also lists this repository's
worktree registrations whose directory is gone. `--apply` removes the
collectable entries and prunes those registrations; nothing is removed
without it. `pose doctor` warns (`housekeeping.leftovers`) past 20
collectable entries or 1 GiB. A resumed review never needs the old runtime:
it recreates its checkout, and refuses to start while the path is taken.
The batch flow also collects on its own: `pose review batch finish`, once
the batch ends, and a `pose review batch prepare` that finds the previous
batch finished, remove what `housekeeping.auto_cleanup` allows. With the
default, `proven`, only directories whose recorded owner is gone go;
`retention` adds the unowned ones past the retention, and `off` collects
nothing. A collection stopped midway is finished by the next one only on the
very directory it verified, only while no run holds it, and only while the
setting still allows what it stood on: an unowned removal waits for
`retention`. A directory another project's collection set aside is left to
that collection. The batch result reports it under `review_batch.cleanup.*`, and the
activity journal records each removal as `housekeeping.leftover.collected`.

`pose serve-mcp --stdio` exits on SIGTERM, and a server started before a
`pose update` keeps running the CLI installed at the path it started from.

The native governance engine can evaluate local repository artifacts offline.
`pose validate` executes the repository's declared tools: their network needs
follow those tools and checks. Installation, self-update, configured reviewer
commands and remote integrations also have their own execution requirements.
The local engine does not require a hosted POSE service.

## Release lifecycle

| Command | Purpose |
|---|---|
| `pose release plan --version vX.Y.Z` | Preview the cut: fragments selected, version recommendation, blockers |
| `pose release prepare --version vX.Y.Z --apply` | Freeze the selected fragments, canonical notes and manifest |
| `pose release check --version vX.Y.Z [--strict]` | Validate the prepared snapshot |
| `pose release notes --version vX.Y.Z` | Print the frozen notes (what tagged CI publishes) |
| `pose release record --version vX.Y.Z --event tagged|published|verified|failed|yanked --evidence P` | Import provider or verification evidence as an append-only event |
| `pose release status --version vX.Y.Z` | Project the release's state from its events |
| `pose release open-next --version vX.Y.Z` | Confirm the latest release is verified and the next version is greater; changes nothing |
| `pose release withdraw --version vX.Y.Z --reason <text>` | Record withdrawal of an eligible untagged preparation without release events |
| `pose release backfill --from-git [--apply] [--json]` | Reconstruct release records from existing `v*` Git tags |

A release that introduces a governance contract says so in a **Compatibility**
section at the top of its notes: which contract, what it requires, and what
adopting it costs an engine that does not know it. That text comes from the
contract registry, so it cannot be forgotten. The compatibility alias
`release-notes --version` reads only the prepared snapshot; use `--preview`
explicitly for the pending queue.

### Release version source

A cut is compared with one authoritative version. In the engine repository that
is the engine's own version. Any other project declares the file that holds its
version in `.pose/governance/policy/release.json`:

```json
{ "version_source": { "path": "VERSION", "kind": "text" } }
```

`kind` is `text` (one line) or `json` (a top-level string `key`, such as
`{"path": "package.json", "kind": "json", "key": "version"}`). The value is
`X.Y.Z`; a leading `v` and a `-dev` suffix are accepted and a pre-release tag is
not. The path must stay inside the project, the file is read once and bounded,
and the manifest records only the declared path, the kind and the compared
version. A project with no `version_source` outside the engine repository is
refused with a message naming the field. A policy that does not declare one
digests exactly as before.

`release prepare` moves each selected fragment from
`.pose/project/changelogs/unreleased/` to `.pose/project/changelogs/<version>/` and never edits
a spec. A spec that declared its fragment keeps the claim it wrote:
`artifact-check` resolves it through the manifest, which records each
fragment's spec and digest, and prints
`artifact.archived=<pending> -> <archived> (release <version>)`. A claim an
earlier release rewrote into `renamed: … -> …` resolves the same way. An
archived fragment edited after the cut, or claimed by a spec the manifest does
not name, stays a finding.
