#!/usr/bin/env bash
set -euo pipefail
# A failure inside a command substitution stops the run too (batch review F1)
# where Bash has the option (4.4+); every substitution also checks its own
# status, so Bash 3.2, as macOS ships it, runs the same checks (batch review
# round 3, B1).
shopt -s inherit_errexit 2>/dev/null || true

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$ROOT/pose-mcp"
export LC_ALL=C

# The runner's contract is Linux and macOS: its test selections are single
# arguments far past the Windows command-line limit (batch review round 4).
case "$(uname -s)" in
  Linux|Darwin) ;;
  *)
    printf 'test-engine-go: unsupported platform %s; run (cd pose-mcp && go test ./...) from the repository root\n' "$(uname -s)" >&2
    exit 2
    ;;
esac

# The runner sets every flag it passes to Go itself: GOFLAGS is ignored
# whole, since Go accepts selection and timeout flags there in spellings no
# shell filter can enumerate (--skip, quoted forms, -timeout=0s) (batch review
# rounds 4 and 5).
unset GOFLAGS
# Flags saved with `go env -w` live in the Go environment file, which an unset
# variable does not cover: the runner reads no such file (batch review round
# 6).
export GOENV=off

# pose validate names a file here for the tests a slice ran (spec
# pose-validate-derives-integration-checks R1); the tests themselves never
# see it.
record="${POSE_VALIDATE_TEST_RECORD:-}"
unset POSE_VALIDATE_TEST_RECORD
record_whole=no

# record_listing writes what go test -list selects with the arguments given,
# after the shard the slice is ("" for whole packages). It never fails the
# slice: without a record, validate runs the checks it would have answered.
record_listing() {
  local shard="$1" listing staged
  shift
  [ -n "$record" ] || return 0
  listing="$(go test -list "$@" 2>/dev/null)" || return 0
  # A failed write leaves no usable record. A collision belongs to
  # another invocation, even when the other writer has already exited.
  (
    # Keep traps local to this listing. The runner can publish several
    # slices and must leave the validation process's record in place.
    umask 077
    source "$ROOT/tests/lib/tempdir.sh" || exit 0
    TMPDIR="$(dirname "$record")" || exit 0
    export TMPDIR
    pose_test_tmp_init
    [ -n "$POSE_TEST_TMP" ] || exit 0
    staged="$POSE_TEST_TMP/listing"
    {
      printf '%s\n' 'pose-validate-test-record 1'
      if [ -n "$shard" ]; then
        printf 'shard %s\n' "$shard"
      fi
      printf '%s\n' "$listing"
    } > "$staged" || exit 0
    [ ! -e "$record" ] && [ ! -L "$record" ] || exit 0
    ln "$staged" "$record" 2>/dev/null || exit 0
    # Unlink before the helper restores access to its private tree.
    rm -f "$staged"
  ) || true
}

# run_selected runs go test and fails when the selection ran no test.
run_selected() {
  local out status=0
  out="$(go test "$@" 2>&1)" || status=$?
  printf '%s\n' "$out"
  # A failing check shows only its tail: the failed tests are repeated last so
  # their names are in it.
  if [ "$status" -ne 0 ]; then
    printf '%s\n' "$out" | grep -E -- '^[[:space:]]*--- FAIL|^panic:|^FAIL[[:space:]]' | tail -n 20 | sed 's/^/test-engine-go: failed: /' >&2
  fi
  # Go's own package result line, not any output that mentions it (batch
  # review round 6, slice-log-misclassified).
  if [ "$status" -eq 0 ] && printf '%s\n' "$out" | grep -Eq '^ok[[:space:]].*\[no tests to run\]$'; then
    printf '%s\n' 'test-engine-go: the selection ran no test' >&2
    return 1
  fi
  return "$status"
}

# Modes:
#   all                  every package, internal/pose in its two halves (CI)
#   other                every package but internal/pose
#   pose-0 | pose-1      a half of internal/pose's tests
#   rest                 every package but internal/pose and internal/cli
#   pose-K-of-N          the K-th of N slices of internal/pose's tests
#   cli-K-of-N           the K-th of N slices of internal/cli's tests
#   inventory            check the two halves of internal/pose and stop
# A slice takes every N-th test name in sorted order, starting at K; the
# validation matrix runs the slices as separate checks, so they run at once
# (spec pose-cli-main-takes-working-directory).
# An omitted mode is all; an explicitly empty one is refused (batch review F3).
if [ "$#" -eq 0 ]; then
  mode=all
elif [ "$#" -gt 1 ] || [ -z "$1" ]; then
  mode=invalid
else
  mode="$1"
fi
shard_package="" shard_k="" shard_n=""
case "$mode" in
  all|other|rest|pose-0|pose-1|inventory) ;;
  pose-*-of-*|cli-*-of-*)
    # The whole mode is matched, with bounded decimals (batch review F3).
    if [[ "$mode" =~ ^(pose|cli)-(0|[1-9][0-9]{0,2})-of-([1-9][0-9]{0,2})$ ]]; then
      shard_package="${BASH_REMATCH[1]}"
      shard_k="$((10#${BASH_REMATCH[2]}))"
      shard_n="$((10#${BASH_REMATCH[3]}))"
      if [ "$shard_k" -ge "$shard_n" ]; then
        mode=invalid
      fi
    else
      mode=invalid
    fi
    ;;
  *) mode=invalid ;;
esac
if [ "$mode" = invalid ]; then
  printf '%s\n' 'usage: test-engine-go.sh [all|other|rest|pose-0|pose-1|pose-K-of-N|cli-K-of-N|inventory]' >&2
  exit 2
fi

run_packages_except() {
  local listed package skip excluded resolved applied
  local -a kept=() exclusions=()
  listed="$(go list ./...)" || return 1
  # Each exclusion is resolved once; a lookup that fails stops the run, and
  # every exclusion must be applied (batch review F2).
  for excluded in "$@"; do
    resolved="$(go list "$excluded")" || return 1
    exclusions+=("$resolved")
  done
  applied=0
  while IFS= read -r package; do
    skip=no
    for excluded in "${exclusions[@]}"; do
      if [ "$package" = "$excluded" ]; then
        skip=yes
        applied=$((applied + 1))
      fi
    done
    if [ "$skip" = no ]; then
      kept+=("$package")
    fi
  done <<< "$listed"
  if [ "$applied" -ne "${#exclusions[@]}" ]; then
    printf '%s\n' 'test-engine-go: an excluded package is not in the Go package inventory' >&2
    return 1
  fi
  if [ "${#kept[@]}" -eq 0 ] || [ "${#kept[@]}" -eq "$(printf '%s\n' "$listed" | wc -l)" ]; then
    printf '%s\n' 'test-engine-go: the Go package inventory did not contain the expected package split' >&2
    return 1
  fi
  go test -timeout 10m -count=1 "${kept[@]}" || return
  if [ "$record_whole" = yes ]; then
    record_listing "" '.*' "${kept[@]}"
  fi
}

list_names() {
  go test -timeout 10m -list "$1" "$2" | sed -n -E '/^(Test|Fuzz|Example)[^[:space:]]*$/p' | sort
}

# slice_pattern prints the -run pattern of the K-th of N slices of package's
# tests, after checking that Go selects exactly those names with it.
slice_pattern() {
  local package="$1" k="$2" n="$3" all selected test_name pattern
  local i=0
  local -a mine=()
  all="$(list_names '^(Test|Fuzz|Example)' "$package")" || return 1
  if [ -z "$all" ]; then
    printf 'test-engine-go: %s lists no tests\n' "$package" >&2
    return 1
  fi
  while IFS= read -r test_name; do
    if [ "$((i % n))" -eq "$k" ]; then
      mine+=("$test_name")
    fi
    i=$((i + 1))
  done <<< "$all"
  if [ "${#mine[@]}" -eq 0 ]; then
    printf 'test-engine-go: slice %s of %s of %s is empty\n' "$k" "$n" "$package" >&2
    return 1
  fi
  pattern="^($(IFS='|'; printf '%s' "${mine[*]}"))$"
  selected="$(list_names "$pattern" "$package")" || return 1
  if [ "$selected" != "$(printf '%s\n' "${mine[@]}" | sort)" ]; then
    printf 'test-engine-go: Go selects other tests than slice %s of %s of %s\n' "$k" "$n" "$package" >&2
    return 1
  fi
  printf '%s inventory: slice %s of %s holds %d of %d tests, fuzz targets and examples\n' "$package" "$k" "$n" "${#mine[@]}" "$i" >&2
  printf '%s' "$pattern"
}

prepare_pose_shards() {
  local all selected0 selected1 combined test_name
  local i=0
  local -a first=() second=()
  all="$(list_names '^(Test|Fuzz|Example)' ./internal/pose)" || return 1
  while IFS= read -r test_name; do
    if [ "$((i % 2))" -eq 0 ]; then
      first+=("$test_name")
    else
      second+=("$test_name")
    fi
    i=$((i + 1))
  done <<< "$all"
  if [ -z "$all" ] || [ "${#second[@]}" -eq 0 ]; then
    printf '%s\n' 'test-engine-go: expected two nonempty Go test shards' >&2
    return 1
  fi
  pose_pattern_0="^($(IFS='|'; printf '%s' "${first[*]}"))$"
  pose_pattern_1="^($(IFS='|'; printf '%s' "${second[*]}"))$"
  selected0="$(list_names "$pose_pattern_0" ./internal/pose)" || return 1
  selected1="$(list_names "$pose_pattern_1" ./internal/pose)" || return 1
  combined="$(printf '%s\n%s\n' "$selected0" "$selected1" | sort)"
  if [ "$combined" != "$all" ]; then
    printf '%s\n' 'test-engine-go: the Go-selected shards overlap or omit a test' >&2
    return 1
  fi
  printf 'internal/pose inventory: %d + %d = %d tests, fuzz targets and examples\n'     "${#first[@]}" "${#second[@]}" "$i"
}

case "$mode" in
  other)
    run_packages_except ./internal/pose
    exit 0
    ;;
  rest)
    record_whole=yes
    run_packages_except ./internal/pose ./internal/cli
    exit 0
    ;;
esac
if [ -n "$shard_package" ]; then
  pattern="$(slice_pattern "./internal/$shard_package" "$shard_k" "$shard_n")" || exit 1
  # The per-process bound of the other lanes (batch review F4).
  run_selected -timeout 10m -count=1 -run "$pattern" "./internal/$shard_package"
  record_listing "$shard_k $shard_n" "$pattern" "./internal/$shard_package"
  exit 0
fi

if [ "$mode" = all ]; then
  # Every lane runs, and the run fails if any lane failed, so one failure
  # does not hide another, a failed internal/pose inventory included (batch
  # review F1; round 4, F1).
  failed=0
  run_packages_except ./internal/pose || failed=1
  if prepare_pose_shards; then
    run_selected -timeout 10m -count=1 -run "$pose_pattern_0" ./internal/pose || failed=1
    run_selected -timeout 10m -count=1 -run "$pose_pattern_1" ./internal/pose || failed=1
  else
    failed=1
  fi
  if [ "$failed" -ne 0 ]; then
    printf '%s\n' 'test-engine-go: at least one lane failed' >&2
    exit 1
  fi
  exit 0
fi
prepare_pose_shards
case "$mode" in
  pose-0) run_selected -timeout 10m -count=1 -run "$pose_pattern_0" ./internal/pose ;;
  pose-1) run_selected -timeout 10m -count=1 -run "$pose_pattern_1" ./internal/pose ;;
  inventory) ;;
esac
