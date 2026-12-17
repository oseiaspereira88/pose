# CI integration

**Doc type:** How-to &nbsp;·&nbsp; **Applies to:** POSE 7.x (current stable)

## GitHub Action

### 1. Run governance

For v7.4.1 on a layout-1 project use this Linux x64 job. The composite
action checks structure and the selected lint, recurrence and history gates.
The caller supplies Git history and the executable. Require the matching
development build for layout 2. Keep credentials out of project checks.

```yaml
name: POSE gates
on: [pull_request, push]
permissions:
  contents: read
jobs:
  pose:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
        with:
          fetch-depth: 0
          persist-credentials: false
      - name: Verify the pinned CLI archive
        shell: bash
        run: |
          set -euo pipefail
          cd "$(mktemp -d "$RUNNER_TEMP/pose.XXXXXX")"
          base=https://github.com/oseiaspereira88/pose/releases/download/v7.4.1
          asset=pose_7.4.1_linux_amd64.tar.gz
          curl -fsSLO "$base/$asset"
          curl -fsSLO "$base/checksums.txt"
          want="$(awk -v n="$asset" '$2 == n {print $1}' checksums.txt)"
          got="$(sha256sum "$asset")"
          test "$want" = "${got%% *}"
          tar -xzf "$asset" pose
          chmod +x pose
          echo "$PWD" >> "$GITHUB_PATH"
      - uses: oseiaspereira88/pose/pose-action@7ef3be2a44f0d0c2daceaf3f5c63e6840197023a
        with:
          mode: strict
          lint-specs: "true"
          recurrence-check: "true"
          history-check: "true"
```

The checksum checks the archive against its manifest. Where publisher
authentication is required, [verify provenance before execution](quickstart.md#verified-install).

### 2. Validate the module

Append these steps in the same job. Supply the project's pinned toolchain
and dependencies first. Replace `services/api` with the exact matrix key.
Use an isolated runner for untrusted code. The example requires at least
one executed check and a passing outcome. Review optional failures separately.

```yaml
      - name: Validate the API
        run: |
          pose validate --strict --module services/api --json-out validation.json
          jq -e '.schema_version == 1 and .counts.executed > 0 and .outcome == "pass"' validation.json
          jq '.counts.optional_failed' validation.json
      - name: Retain validation evidence
        if: always()
        uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a
        with:
          name: pose-validation
          path: validation.json
          if-no-files-found: error
```

Review access and retention before uploading project paths and command output.
The JSON stays useful for diagnosis even when required checks fail.

## Use POSE from pre-commit.com

Require pre-commit 4.4 or newer and install POSE in the repository first. Pin
the POSE repository to an immutable release tag or commit:

```yaml
repos:
  - repo: https://github.com/oseiaspereira88/pose
    rev: v7.4.1  # pin to an immutable release tag
    hooks: [{id: pose-check}, {id: pose-lint-spec}, {id: pose-history-check}]
```

Run `pre-commit install`, then use `pre-commit run --all-files` in CI. The
hooks call `pose` from `PATH` in strict mode and do not
receive staged filenames. Run one manually with
`pre-commit run pose-check --hook-stage manual --all-files`. Skip a single
hook temporarily with `SKIP=pose-history-check git commit ...`; CI remains the
delivery authority and should not skip required gates.

## Give CI the full history

POSE attributes a spec's declared artifacts to the commits that carry its
`POSE-Spec: <slug>` trailer, and those commits can sit dozens of commits back.
A shallow clone shows the gate one commit: it finds no attribution and fails
every spec that declares artifacts, reporting a governance defect that does not
exist. Check out full history in any job that runs `pose check --strict`,
`pose artifact-check` or a review closeout:

```yaml
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
        with:
          fetch-depth: 0
```

## Record the validation run

On layout 2 substitute `.pose/knowledge/reports/` for the report directory below.
On layout 1 `pose validate --strict --report` runs the matrix and writes
`.pose/reports/<date>-standard-validate-native.md` plus an append-only entry in
`.pose/reports/history/`. The report lists the commands the run executed and
its result, and derives its outcome from them. Publish it as a build artifact,
or commit it with the change: `pose history-check` fails while a history file has
changes that are not committed.

## Recommended rollout

1. **Observability first**: run the action in `tolerant` mode on PRs; publish
   logs as artifacts; raise no new gates.
2. **Enforce on main**: switch to `strict`; adjust `moduleOverrides` for
   modules that aren't ready instead of weakening the default.
3. **Promote checks**: move stable `optional` checks to `required` per domain.
4. **Harden**: review the matrix periodically; remove temporary exceptions.

## Releases

`pose release plan` previews a version, and `pose release prepare --apply`
freezes the exact changelog fragments, canonical notes and candidate manifest.
Tagging that prepared candidate triggers POSE gates, Go tests, installer E2E
and GoReleaser. Publication emits the multi-platform binary, SHA-256 checksums,
Sigstore bundles, per-archive CycloneDX SBOMs and SLSA provenance; the release
lifecycle then records tagged/published/verified evidence without rewriting
the tag or mutable notes. See the
[release lifecycle](cli.md#release-lifecycle) for the governed command flow.
