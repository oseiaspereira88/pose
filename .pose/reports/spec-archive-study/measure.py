import collections, hashlib, json, os, pathlib, re, signal, subprocess, time

BASE = pathlib.Path('/tmp/pose-archive-measure')
SOURCE = pathlib.Path('/home/go/IdeaProjects/harne8/pose-dist')
BASE.mkdir(exist_ok=True)
ENV = {k:v for k,v in os.environ.items() if not k.startswith(('POSE_', 'HARNE8_'))}
ENV.update(LC_ALL='C', LANGUAGE='C')

def run(name, argv, cwd, limit=90, input_path=None):
    start = time.monotonic()
    with (BASE/(name+'.stdout')).open('wb') as out, (BASE/(name+'.stderr')).open('wb') as err:
        incoming = open(input_path,'rb') if input_path else subprocess.DEVNULL
        p = subprocess.Popen(argv, cwd=cwd, env=ENV, stdin=incoming, stdout=out, stderr=err, start_new_session=True)
        expired = False
        try: code = p.wait(timeout=limit)
        except subprocess.TimeoutExpired:
            expired = True
            os.killpg(p.pid, signal.SIGTERM)
            try: p.wait(timeout=3)
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)
                p.wait()
            code = p.returncode
        if input_path: incoming.close()
    rec = dict(name=name, argv=list(map(str,argv)), cwd=str(cwd), wall_seconds=round(time.monotonic()-start,3), limit_seconds=limit, timed_out=expired, exit_code=code)
    for stream in ('stdout','stderr'):
        data = (BASE/(name+'.'+stream)).read_bytes()
        rec[stream+'_sha256'] = hashlib.sha256(data).hexdigest()
        rec[stream+'_bytes'] = len(data)
    with (BASE/'measurements.jsonl').open('a') as f: f.write(json.dumps(rec)+'\n')
    print(json.dumps(rec),flush=True)
    return rec

if __name__ == '__main__':
    clone = BASE/'repo'
    if not clone.exists():
        subprocess.run(['git','clone','-q','--shared','--single-branch',str(SOURCE),str(clone)],check=True,env=ENV)
    binary = BASE/'pose'
    if not binary.exists():
        rec = run('build',['go','build','-o',str(binary),'./cmd/pose'],clone/'pose-mcp',180)
        if rec['exit_code'] != 0: raise SystemExit('build failed')
    run('build-info',['go','version','-m',str(binary)],clone)
    revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=clone,text=True).strip()
    (BASE/'revision.txt').write_text(revision+'\n')
    counts = {}
    for rootname, root in [('pose-dist',SOURCE),('harne8',SOURCE.parent)]:
        counts[rootname] = {}
        for kind in ('specs','roadmaps','review-runs','review-bundles','review-attestations','results','changelogs','starts','transfers','actions','knowledge','assessments'):
            entries = list((root/'.pose'/kind).rglob('*')) if (root/'.pose'/kind).exists() else []
            files = [p for p in entries if p.is_file() and not p.is_symlink()]
            counts[rootname][kind] = {'files':len(files),'bytes':sum(p.stat().st_size for p in files)}
        statuses = collections.Counter()
        for p in (root/'.pose/specs').rglob('*.md'):
            m=re.search(r'^status:\s*([^#\n]+)',p.read_text(errors='replace'),re.M)
            if m: statuses[m[1].strip()] += 1
        counts[rootname]['spec_statuses']=dict(statuses)
    (BASE/'inventory.json').write_text(json.dumps(counts,indent=2)+'\n')
    commands = [('specs',['specs','--json']),('doctor',['doctor','--json']),('closeout',['closeout-check','spec:pose-doctor-recommends-the-commit-graph']),('review',['review-check','spec:pose-doctor-recommends-the-commit-graph']),('check',['check','--strict']),('index',['index'])]
    for name,args in commands: run('baseline-'+name,[str(binary)]+args,clone)
    archive=clone/'.pose/archive/specs'
    archive.mkdir(parents=True,exist_ok=True)
    moved=[]
    for p in (clone/'.pose/specs').glob('*.md'):
        if re.search(r'^status:\s*done\b',p.read_text(errors='replace'),re.M):
            moved.append(p.name)
            p.rename(archive/p.name)
    (BASE/'moved-specs.json').write_text(json.dumps(moved,indent=2)+'\n')
    for name,args in commands: run('hidden-done-'+name,[str(binary)]+args,clone)
