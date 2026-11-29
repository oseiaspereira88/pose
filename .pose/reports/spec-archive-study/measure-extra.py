import importlib.util, json, pathlib, re, subprocess
spec=importlib.util.spec_from_file_location('measure','/tmp/pose-archive-measure.py')
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
base=m.BASE; repo=base/'repo'; binary=base/'pose'
def request(project,scope,name):
    path=base/(name+'.request.jsonl')
    path.write_text(json.dumps({'jsonrpc':'2.0','id':1,'method':'tools/call','params':{'name':'pose_closeout_state','arguments':{'project_id':project,'scope':scope}}})+'\n')
    return path
archive=repo/'.pose/archive/specs'
for filename in json.loads((base/'moved-specs.json').read_text()):
    (archive/filename).rename(repo/'.pose/specs'/filename)
subprocess.run(['git','restore','--','.pose/indexes'],cwd=repo,check=True)
m.ENV.update(POSE_PROJECT_ROOT=str(repo),POSE_DEFAULT_PROJECT_ID='proj.pose-dist',POSE_PROJECT_ROOTS=json.dumps({'proj.pose-dist':str(repo)}))
req=request('proj.pose-dist','spec:pose-doctor-recommends-the-commit-graph','mcp-pose-dist')
m.run('baseline-mcp',[str(binary),'serve-mcp','--stdio'],repo,input_path=req)
for filename in json.loads((base/'moved-specs.json').read_text()):
    (repo/'.pose/specs'/filename).rename(archive/filename)
m.run('hidden-done-mcp',[str(binary),'serve-mcp','--stdio'],repo,input_path=req)
harne8=base/'harne8'
if not harne8.exists(): subprocess.run(['git','clone','-q','--shared','--single-branch',str(m.SOURCE.parent),str(harne8)],check=True)
child=harne8/'pose-dist'
pin=subprocess.check_output(['git','rev-parse','HEAD:pose-dist'],cwd=harne8,text=True).strip()
if not (child/'.git').exists():
    subprocess.run(['git','clone','-q','--shared',str(m.SOURCE),str(child)],check=True)
    subprocess.run(['git','switch','-q','--detach',pin],cwd=child,check=True)
(base/'harne8-revisions.json').write_text(json.dumps({'harne8':subprocess.check_output(['git','rev-parse','HEAD'],cwd=harne8,text=True).strip(),'source_pin':pin,'engine':(base/'revision.txt').read_text().strip()},indent=2)+'\n')
m.ENV.update(POSE_PROJECT_ROOT=str(harne8),POSE_DEFAULT_PROJECT_ID='proj.harne8',POSE_PROJECT_ROOTS=json.dumps({'proj.harne8':str(harne8),'proj.pose-dist':str(child)}))
scope='spec:harne8-follow-pose-dist-1d235ba'
req=request('proj.harne8',scope,'mcp-harne8')
m.run('harne8-baseline-doctor',[str(binary),'doctor','--json'],harne8)
m.run('harne8-baseline-mcp',[str(binary),'serve-mcp','--stdio'],harne8,input_path=req)
hararchive=harne8/'.pose/archive/specs'; hararchive.mkdir(parents=True,exist_ok=True)
moved=[]
for p in (harne8/'.pose/specs').glob('*.md'):
    if re.search(r'^status:\s*done\b',p.read_text(errors='replace'),re.M):
        moved.append(p.name);p.rename(hararchive/p.name)
(base/'harne8-moved-specs.json').write_text(json.dumps(moved,indent=2)+'\n')
m.run('harne8-hidden-done-doctor',[str(binary),'doctor','--json'],harne8)
m.run('harne8-hidden-done-mcp',[str(binary),'serve-mcp','--stdio'],harne8,input_path=req)
