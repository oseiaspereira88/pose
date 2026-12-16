#!/usr/bin/env bash
# Release compatibility gate (spec pose-release-compatibility-matrix): proves
# that the candidate binary, repository schema, scaffold, MCP metadata and
# public documentation are mutually compatible, and exercises every supported
# prior-version upgrade declared in compatibility.json with pinned,
# authenticated artifacts. Shell is the test harness, never the POSE runtime.
#
# Usage: bash tests/release/compat.sh [vX.Y.Z]
# The optional tag must match compatibility.json engine_version.
set -euo pipefail

tag="${1:-}"
repo_root="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
matrix="$repo_root/compatibility.json"
report="${COMPAT_REPORT:-$repo_root/compatibility-report.md}"

engine_version="$(jq -r .engine_version "$matrix")"
schema_version="$(jq -r .schema_version "$matrix")"

if [[ -n "$tag" && "$tag" != "v$engine_version" ]]; then
  echo "compat: tag $tag does not match compatibility.json engine_version $engine_version" >&2
  exit 1
fi

sha_cmd="sha256sum"
command -v "$sha_cmd" >/dev/null 2>&1 || sha_cmd="shasum -a 256"

{
  echo "# POSE release compatibility report"
  echo
  echo "- candidate: ${tag:-"(untagged candidate)"} / engine_version $engine_version"
  echo "- schema_version: $schema_version"
  echo "- commit: $(git -C "$repo_root" rev-parse HEAD)"
  echo
} > "$report"

overall=0
gate() {
  local title="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    echo "- PASS: $title" >> "$report"
  else
    echo "- FAIL: $title" >> "$report"
    overall=1
  fi
}

# Candidate binary stamped exactly like the release pipeline stamps it.
candidate="$work/pose"
(cd "$repo_root/pose-mcp" && go build -ldflags "-s -w -X github.com/harne8/pose-mcp/internal/version.Version=$engine_version" -o "$candidate" ./cmd/pose)
got="$("$candidate" version | awk 'NR==1{print $2}')"
if [[ "$got" != "$engine_version" ]]; then
  echo "compat: candidate reports $got, want $engine_version" >&2
  exit 1
fi
echo "- PASS: candidate binary reports $engine_version on every surface (stamped build)" >> "$report"

echo >> "$report"
echo "## Contract gates (same candidate tree)" >> "$report"
gate "version contract (CLI, MCP, registry, release pipeline)" \
  go -C "$repo_root/pose-mcp" test ./internal/version/... -count=1
gate "MCP catalog conformance (golden, docs, registry, schemas)" \
  go -C "$repo_root/pose-mcp" test ./internal/mcpserver -run 'Catalog|Initialize|ToolsList' -count=1
gate "compatibility matrix + schema upgrade fixtures" \
  go -C "$repo_root/pose-mcp" test ./internal/cli -run 'Compat|Version|Install|Doctor|Upgrade' -count=1
gate "embedded scaffold parity" \
  go -C "$repo_root/pose-mcp" test ./internal/scaffold -count=1
gate "installer E2E (fresh install, verified download, doctor, strict gate)" \
  bash "$repo_root/tests/install/run.sh"

echo >> "$report"
echo "## Supported prior-version upgrades" >> "$report"
count="$(jq '.supported_upgrades | length' "$matrix")"
if [[ "$count" -eq 0 ]]; then
  echo "- none declared: support window starts at $engine_version (see support_policy.window)" >> "$report"
else
  os="$(go env GOOS)"
  arch="$(go env GOARCH)"

  # Upgrade compatibility lab (spec pose-upgrade-compatibility-lab): each
  # N-minus pair is exercised against a *populated* instance — pt-BR locale
  # content, a user-modified managed file, a real spec and knowledge note —
  # not a bare fresh install, then proves the candidate's upgrade is
  # idempotent and preserves everything untouched. Mirrors the depth of the
  # network-free Go fixtures in internal/cli/upgrade_test.go.
  check_upgrade_pair() {
    local prior_bin="$1" fixture="$2"
    mkdir -p "$fixture"
    git -C "$fixture" init -q
    "$prior_bin" install "$fixture" --locale pt-BR --skip-mcp >/dev/null || return 1
    (
      cd "$fixture"
      "$prior_bin" new-spec upgrade-lab-fixture >/dev/null
      "$prior_bin" new-knowledge handoff upgrade-lab-fixture --owner @pose-maintainers >/dev/null
      printf '\n<!-- upgrade-lab: user customization preserved across upgrade -->\n' >> AGENTS.md
      printf '\n<!-- upgrade-lab: user customization preserved across upgrade -->\n' >> POSE.md
    ) || return 1
    # v1.1.0's empty template includes a live example delivery despite an empty
    # delivers field. This synthetic fixture declares no delivery: remove only
    # that exact template example before measuring the candidate's upgrade.
    # Do not relax the real validator or rewrite any declared delivery.
    python3 - "$fixture" <<'PY' || return 1
import pathlib, re, sys
for path in (pathlib.Path(sys.argv[1]) / ".pose/specs").rglob("*.md"):
    raw = path.read_text()
    frontmatter = raw.split("---", 2)[1] if raw.startswith("---\n") else ""
    if not re.search(r"(?m)^slug:\s*upgrade-lab-fixture\s*$", frontmatter):
        continue
    if not re.search(r"(?m)^delivers:\s*(?:#[^\n]*)?$", frontmatter):
        continue
    example = "- surface:exemplo module:caminho/do/modulo profile:web-ui entrypoint:caminho/do/entrypoint-de-producao\n"
    path.write_text(re.sub(r"(?m)^" + re.escape(example), "", raw))
PY
    local marker
    marker="upgrade-lab: user customization preserved across upgrade"
    # The candidate's update migrates a layout-1 instance to layout 2, and the
    # migration moves only a committed instance (spec
    # pose-instance-layout-switch R1): commit the populated fixture as its
    # owner would before upgrading.
    git -C "$fixture" add -A >/dev/null || return 1
    git -C "$fixture" -c user.name="POSE upgrade lab" -c user.email="upgrade-lab@example.invalid" \
      commit -qm "upgrade-lab fixture" --no-verify >/dev/null || return 1
    # --no-self is mandatory here: a bare `update` self-updates to the latest
    # *published* release, which would overwrite the candidate binary mid-gate
    # and leave every later pair validating the previous release instead of the
    # one being cut (spec pose-compat-gate-candidate-integrity).
    (cd "$fixture" && "$candidate" update --no-self >/dev/null) || return 1
    (cd "$fixture" && "$candidate" check --strict >/dev/null) || return 1
    local requests_before requests_after
    requests_before="$(cd "$fixture" && "$candidate" action list --json | jq -c '[.[] | select(.request.requested_by.principal == "agent:pose-update") | .request.id] | sort')" || return 1
    (cd "$fixture" && "$candidate" update --no-self >/dev/null) || return 1
    requests_after="$(cd "$fixture" && "$candidate" action list --json | jq -c '[.[] | select(.request.requested_by.principal == "agent:pose-update") | .request.id] | sort')" || return 1
    # Reapplying may continue to report unanswered capability decisions; it
    # must not create another configuration review or duplicate its requests.
    [[ "$requests_after" == "$requests_before" ]] || return 1
    # The upgrade is allowed — required, since pose-manual-distribution-merge —
    # to refresh engine-owned manual content. What it may never do is lose what
    # the instance wrote: that survives in the manual, or in the .pose-backup the
    # merge writes when it cannot keep it in place. Asserting a byte-identical
    # AGENTS.md contradicted the upgrade contract and blocked every pair whose
    # manual legitimately changed (spec pose-compat-gate-manual-refresh-assertion).
    # POSE.md takes the same merge path, so it is held to the same property
    # (spec pose-compat-gate-pose-md-preservation).
    local manual
    for manual in AGENTS.md POSE.md; do
      grep -q "$marker" "$fixture/$manual" ||
        grep -q "$marker" "$fixture/$manual.pose-backup" 2>/dev/null ||
        return 1
    done
    # Prior releases legitimately use both canonical directory and flat
    # date-prefixed specs. Resolve the slug through the candidate rather than
    # mistaking one supported storage layout for lost user data.
    (cd "$fixture" && "$candidate" specs --json | jq -e 'any(.[]; .slug == "upgrade-lab-fixture")' >/dev/null) || return 1
    # Where the upgraded layout keeps knowledge (pose path reads the resolver).
    local knowledge
    knowledge="$(cd "$fixture" && "$candidate" path --absolute .pose/knowledge)" || return 1
    compgen -G "$knowledge/*upgrade-lab-fixture*.md" >/dev/null || return 1
  }

  for i in $(seq 0 $((count - 1))); do
    from="$(jq -r ".supported_upgrades[$i].from" "$matrix")"
    pin="$(jq -r ".supported_upgrades[$i].checksums_sha256" "$matrix")"
    base_url="https://github.com/oseiaspereira88/pose/releases/download/v$from"
    prior_dir="$work/prior-$from"
    mkdir -p "$prior_dir"
    (
      cd "$prior_dir"
      curl -fsSLO "$base_url/checksums.txt"
      echo "$pin  checksums.txt" | $sha_cmd --check - >/dev/null
      asset="pose_${from}_${os}_${arch}.tar.gz"
      curl -fsSLO "$base_url/$asset"
      $sha_cmd --check --ignore-missing checksums.txt >/dev/null
      tar -xzf "$asset" pose
    )
    fixture="$work/fixture-$from"
    if check_upgrade_pair "$prior_dir/pose" "$fixture"; then
      echo "- PASS: $from → $engine_version (verified artifact; populated pt-BR + user-modified + spec/knowledge fixture; upgrade → strict gate → idempotent reapply → preservation verified)" >> "$report"
    else
      echo "- FAIL: $from → $engine_version" >> "$report"
      overall=1
    fi
  done
fi

echo >> "$report"
if [[ "$overall" -eq 0 ]]; then
  echo "Result: COMPATIBLE — release gate passed." >> "$report"
else
  echo "Result: INCOMPATIBLE — do not release this candidate." >> "$report"
fi
cat "$report"
exit "$overall"
