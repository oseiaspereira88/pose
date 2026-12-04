#!/bin/bash
# usage: layout-rehearsal.sh <name> <source-repo> — clone, check, migrate with a ready engine, check again, compare.
source /var/tmp/closeout/batch-env.sh
name=$1; src=$2; W=/var/tmp/pose-work-go/rehearsal-$name; R=/var/tmp/pose-work-go/rehearsal-$name.out
rm -rf $W; git clone -q --recurse-submodules "$src" $W 2>/dev/null || git clone -q "$src" $W || exit 2
cd $W || exit 2
: > $R
# The baseline gets the same index regeneration the migrated tree gets.
/var/tmp/pose-work-go/pose-ready index > /dev/null 2>&1; git -c user.name=t -c user.email=t@t -c commit.gpgsign=false add -A .pose >/dev/null 2>&1; git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -q --no-verify -m "index before" >/dev/null 2>&1
s=$(date +%s); /var/tmp/pose-work-go/pose-ready check --strict > ../rehearsal-$name-before.txt 2>&1; echo "before rc=$? $(( $(date +%s)-s ))s errs=$(grep -c '^\[err\]' ../rehearsal-$name-before.txt) warns=$(grep -c '^\[!\]' ../rehearsal-$name-before.txt)" >> $R
digest=$(/var/tmp/pose-work-go/pose-ready migrate layout --dry-run --json 2>/dev/null | python3 -I -c "import json,sys;d=json.load(sys.stdin);p=d.get('plan',d);print(p.get('digest',''), len(p.get('moves',[])), len(p.get('unknown',[])), len(p.get('conflicts',[])))")
echo "plan $digest" >> $R
/var/tmp/pose-work-go/pose-ready migrate layout --apply --plan-digest ${digest%% *} > ../rehearsal-$name-apply.txt 2>&1; echo "apply rc=$?" >> $R
# As the real flow does: commit the migration, regenerate the index, commit it.
git -c user.name=t -c user.email=t@t -c commit.gpgsign=false add -A .pose >/dev/null 2>&1; git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -q --no-verify -m "migrate layout" >/dev/null 2>&1; echo "commit rc=$?" >> $R
/var/tmp/pose-work-go/pose-ready index > ../rehearsal-$name-index.txt 2>&1; echo "index rc=$?" >> $R
git -c user.name=t -c user.email=t@t -c commit.gpgsign=false add -A .pose >/dev/null 2>&1; git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -q --no-verify -m "index" >/dev/null 2>&1
s=$(date +%s); /var/tmp/pose-work-go/pose-ready check --strict > ../rehearsal-$name-after.txt 2>&1; echo "after rc=$? $(( $(date +%s)-s ))s errs=$(grep -c '^\[err\]' ../rehearsal-$name-after.txt) warns=$(grep -c '^\[!\]' ../rehearsal-$name-after.txt)" >> $R
python3 -I - "$name" >> $R <<'PY'
import re,sys,json
name=sys.argv[1]
src=open('/home/go/IdeaProjects/harne8/.pose/bin/batch-20261118/pose-engine-validate-reuse/pose-mcp/internal/pose/instance_layout.go').read()
m=dict(re.findall(r'^\s*"([^"]+)":\s*"([^"]+)",', src[src.index("layoutV2Map"):src.index("var layoutVersions")], re.M))
pairs=sorted(((".pose/"+v, ".pose/"+k) for k,v in m.items() if k!=v), key=lambda x:-len(x[0]))
def norm(line):
    for new,old in pairs: line=line.replace(new+"/",old+"/").replace(new+" ",old+" ")
    return re.sub(r'\d+(\.\d+)?s\b','Ns',line)
def findings(path):
    lines=open(path,errors='replace').read().split('\n'); out=[]; cur=None
    for l in lines:
        if l.startswith('[err]') or l.startswith('[!]'):
            cur=[l]; out.append(cur)
        elif cur is not None and l.startswith('    '):
            cur.append(l.strip())
        else: cur=None
    return sorted(norm(' '.join(f)) for f in out)
b=findings(f'/var/tmp/pose-work-go/rehearsal-{name}-before.txt'); a=findings(f'/var/tmp/pose-work-go/rehearsal-{name}-after.txt')
only_b=[x for x in b if x not in a]; only_a=[x for x in a if x not in b]
print('findings before', len(b), 'after', len(a), 'only-before', len(only_b), 'only-after', len(only_a))
for x in only_b[:8]: print('  -', x[:220])
for x in only_a[:8]: print('  +', x[:220])
PY
echo REHEARSAL_DONE >> $R
