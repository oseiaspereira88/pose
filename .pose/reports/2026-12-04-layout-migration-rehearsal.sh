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
"$POSE" migrate layout --dry-run --json > "$O/plan.json" 2>&1
digest=$(python3 -I -c "import json,sys;d=json.load(open(sys.argv[1]));p=d.get('plan',d);print(p.get('digest',''))" "$O/plan.json")
"$POSE" migrate layout --apply --plan-digest "$digest" > "$O/apply.txt" 2>&1; echo "apply rc=$?" >> "$R"
commit "migrate layout"
"$POSE" index > "$O/index-after.txt" 2>&1; echo "index after rc=$?" >> "$R"; commit "index after"
"$POSE" check --strict > "$O/check-after.txt" 2>&1; echo "check after rc=$?" >> "$R"
python3 -I - "$O" >> "$R" <<'PY'
import json,re,sys
out=sys.argv[1]
d=json.load(open(f'{out}/plan.json')); plan=d.get('plan',d)
pairs=sorted(((m['to'],m['from']) for m in plan.get('moves',[])), key=lambda x:-len(x[0]))
print('moves', len(pairs), 'unknown', len(plan.get('unknown',[])), 'conflicts', len(plan.get('conflicts',[])))
def norm(line):
    for new,old in pairs: line=line.replace(new+'/',old+'/').replace(new+' ',old+' ')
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
PY
cat "$R"
