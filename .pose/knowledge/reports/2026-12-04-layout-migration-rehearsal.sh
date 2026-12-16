#!/bin/bash
# usage: layout-migration-rehearsal.sh <pose-ready binary> <name> <source repo> [work dir]
# Clone the source, index and check it, migrate it with a ready engine,
# index and check again, and compare the findings with layout-2 paths mapped
# back to layout 1. The binary is an engine built with
#   -ldflags "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=ready"
# Outputs (check before/after, plan, comparison) are kept under the work dir.
set -u
POSE=$(cd "$(dirname "$1")" && pwd)/$(basename "$1"); name=$2; src=$3; base=${4:-${TMPDIR:-/tmp}/pose-rehearsal}
export LC_ALL=C; unset POSE_PROJECT_ROOT POSE_PROJECT_ROOTS POSE_DEFAULT_PROJECT_ID
W=$base/$name; O=$base/$name-out; R=$O/summary.txt
rm -rf "$W" "$O"; mkdir -p "$O"
git clone -q --recurse-submodules "$src" "$W" 2>/dev/null || git clone -q "$src" "$W" || exit 2
cd "$W" || exit 2
commit() { git -c user.name=rehearsal -c user.email=rehearsal@example.invalid -c commit.gpgsign=false add -A .pose .gitignore >/dev/null 2>&1; git -c user.name=rehearsal -c user.email=rehearsal@example.invalid -c commit.gpgsign=false commit -q --no-verify -m "$1" >/dev/null 2>&1; }
echo "source $(git rev-parse HEAD); engine $("$POSE" version | head -1)" > "$R"
# The baseline gets the same index regeneration the migrated tree gets.
"$POSE" index > "$O/index-before.txt" 2>&1; echo "index before rc=$?" >> "$R"; commit "index before"
"$POSE" check --strict > "$O/check-before.txt" 2>&1; echo "check before rc=$?" >> "$R"
# Historical verification: every done spec's review bundle is verified
# before and after; a spec that verified before must verify after (N7).
grep -l '^status: done' .pose/specs/*.md 2>/dev/null | xargs -r -n1 basename | sed -E 's/^[0-9]{4}-[0-9]{2}-[0-9]{2}-//; s/\.md$//' | sort > "$O/done-specs.txt"
verify_all() { POSE="$POSE" xargs -r -P "$(nproc)" -I{} sh -c 'if "$POSE" review verify "spec:$1" >/dev/null 2>&1; then echo "ok $1"; else echo "fail $1"; fi' _ {} < "$O/done-specs.txt" | sort; }
verify_all > "$O/history-before.txt"; echo "historical verification before: $(grep -c '^ok' "$O/history-before.txt") ok of $(wc -l < "$O/done-specs.txt")" >> "$R"
"$POSE" migrate layout --dry-run --json > "$O/plan.json" 2>&1
digest=$(python3 -I -c "import json,sys;d=json.load(open(sys.argv[1]));p=d.get('plan',d);print(p.get('digest',''))" "$O/plan.json")
"$POSE" migrate layout --apply --plan-digest "$digest" > "$O/apply.txt" 2>&1; rc=$?; echo "apply rc=$rc" >> "$R"
# A failed apply, or one that did not publish layout 2, fails the rehearsal
# (batch round 16 of pose-instance-layout-migrator, N7).
if [ "$rc" -ne 0 ]; then cat "$R" "$O/apply.txt"; echo "REHEARSAL FAILED: apply"; exit 3; fi
lv=$(python3 -I -c "import json,sys;print(json.load(open(sys.argv[1])).get('layout_version',1))" .pose/project.json 2>/dev/null)
echo "layout_version after=$lv" >> "$R"
if [ "$lv" != "2" ]; then cat "$R"; echo "REHEARSAL FAILED: layout 2 not published"; exit 4; fi
commit "migrate layout"
"$POSE" index > "$O/index-after.txt" 2>&1; echo "index after rc=$?" >> "$R"; commit "index after"
"$POSE" check --strict > "$O/check-after.txt" 2>&1; echo "check after rc=$?" >> "$R"
verify_all > "$O/history-after.txt"; echo "historical verification after: $(grep -c '^ok' "$O/history-after.txt") ok of $(wc -l < "$O/done-specs.txt")" >> "$R"
regressed=$(comm -23 <(grep '^ok' "$O/history-before.txt" | sort) <(grep '^ok' "$O/history-after.txt" | sort) | wc -l)
echo "historical verification regressions: $regressed" >> "$R"
python3 -I - "$O" >> "$R" <<'PY'
import json,re,sys
out=sys.argv[1]
d=json.load(open(f'{out}/plan.json')); plan=d.get('plan',d)
pairs=sorted(((m['to'],m['from']) for m in plan.get('moves',[])), key=lambda x:-len(x[0]))
print('moves', len(pairs), 'unknown', len(plan.get('unknown',[])), 'conflicts', len(plan.get('conflicts',[])))
def norm(line):
    for new,old in pairs: line=line.replace(new+'/',old+'/').replace(new+' ',old+' ')
    # The rehearsal's own commits move counts of commits behind HEAD.
    line=re.sub(r'\d+ commits behind','N commits behind',line)
    return re.sub(r'\d+(\.\d+)?s\b','Ns',line)
def findings(path):
    out=[]; cur=None
    for l in open(path,errors='replace').read().split('\n'):
        if l.startswith('[err]') or l.startswith('[!]'): cur=[l]; out.append(cur)
        elif cur is not None and l.startswith('    '): cur.append(l.strip())
        else: cur=None
    return sorted(norm(' '.join(f)) for f in out)
b=findings(f'{out}/check-before.txt'); a=findings(f'{out}/check-after.txt')
ob=[x for x in b if x not in a]; oa=[x for x in a if x not in b]
print('findings before', len(b), 'after', len(a), 'only-before', len(ob), 'only-after', len(oa))
for x in ob[:8]: print('  -', x[:220])
for x in oa[:8]: print('  +', x[:220])
print('comparison', 'same' if not ob and not oa else 'differs')
PY
cat "$R"
# The historical verification and the findings must not get worse (N7).
if [ "$regressed" -ne 0 ]; then echo "REHEARSAL FAILED: historical verification"; exit 5; fi
if grep -q '^comparison differs' "$R"; then echo "REHEARSAL FAILED: findings differ"; exit 6; fi
echo "REHEARSAL PASSED"
