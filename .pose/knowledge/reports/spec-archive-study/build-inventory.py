"""Enumerate tracked POSE consumers and links; do not mutate either project.

Run from pose-dist, or pass --pose-dist and --harne8 and --out. The inventory
contains conservative candidates, not a claim that every match is reachable.
"""
import argparse, csv, datetime, hashlib, json, posixpath, re, subprocess
from pathlib import Path

p=argparse.ArgumentParser()
p.add_argument('--pose-dist',type=Path,default=Path.cwd())
p.add_argument('--harne8',type=Path)
p.add_argument('--out',type=Path)
a=p.parse_args(); motor=a.pose_dist.resolve(); parent=(a.harne8 or motor.parent).resolve()
out=a.out or motor/'.pose/reports/spec-archive-study'
out.mkdir(parents=True,exist_ok=True)
collections=['specs','roadmaps','review-runs','review-bundles','review-attestations','results','changelogs','starts','transfers','actions','knowledge','assessments','indexes']
literal=re.compile(r'(?:\.pose[/\\](?:archive[/\\])?('+'|'.join(collections)+r')\b)|(?:["\']('+'|'.join(collections)+r')["\'])')
apis={'ListSpecs':'specs','listSpecs':'specs','GetSpec':'specs','VisitSpecs':'specs','specsDir':'specs','normalizeSpecPath':'specs','specFilenameSlug':'specs','reviewBundlePathClass':'specs','ReadSpecFollowups':'specs','ReadSpecFollowupsIn':'specs','ListRoadmaps':'roadmaps','GetRoadmap':'roadmaps','ReadReviewRuns':'review-runs','ReadReviewBundles':'review-bundles','ReadReviewAttestations':'review-attestations','CurrentReviewBundle':'review-bundles','ListActionRequests':'actions','ListKnowledge':'knowledge','ListAssessments':'assessments','listTransfers':'transfers','GetStartStatus':'starts','GetStartRecord':'starts','AmendmentsPath':'specs','LoadAmendments':'specs','pose_list_specs':'specs','pose_get_spec':'specs'}
calls=re.compile(r'\b('+'|'.join(apis)+r')\b')
deployment=re.compile(r'pose-cli-local|pose-hook|pose-mcp-local|sync-pose-sources|HARNE8_POSE_CLI_BIN|POSE_PROJECT_ROOTS|pose-mirror-parity|verify-conductor-issuer-pin|pose-dist|\.pose/bin/pose')
extensions={'.go','.sh','.py','.js','.mjs','.ts','.tsx','.jsx','.json','.yaml','.yml','.md','.html','.toml','.fish','.vue','.svelte'}
rows=[];links=[];claims=[];hashes={};files_read={}
for project,root in [('proj.pose-dist',motor),('proj.harne8',parent)]:
    names=subprocess.check_output(['git','ls-files','-z'],cwd=root).decode().split('\0')
    count=0
    for name in names:
        if not name: continue
        # The motor submodule and vendor snapshots are inventoried separately.
        if project=='proj.harne8' and name.startswith('pose-dist/'): continue
        parts=Path(name).parts
        if any(x in {'node_modules','vendor','.git'} for x in parts): continue
        if name.startswith('.pose/') and not any(name.startswith('.pose/'+x+'/') for x in ['workflows','rules','templates','adr','specs','knowledge','roadmaps','policy']): continue
        file=root/name
        if file.suffix not in extensions and file.name not in {'Makefile','Dockerfile','AGENTS.md','POSE.md'}: continue
        if file.is_symlink() or not file.is_file() or file.stat().st_size>2*1024*1024: continue
        raw=file.read_bytes()
        try: text=raw.decode('utf-8')
        except UnicodeDecodeError: continue
        count+=1;hashes[project+'/'+name]=hashlib.sha256(raw).hexdigest()
        lines=text.splitlines();func=''
        # Historical specs/ADRs are links to preserve, not runtime code readers.
        link_only=name.startswith(('.pose/specs/','.pose/adr/','.pose/knowledge/','.pose/roadmaps/'))
        artifact_level=None
        for number,line in enumerate(lines,1):
            if re.match(r'^(func |def |function )',line):func=line.strip()
            heading=re.match(r'^(#{1,6})\s+(.+?)\s*#*$',line)
            if heading:
                level=len(heading[1])
                if re.fullmatch(r'(?:\d+\.?\s*)?(?:Artifacts|Artefatos)',heading[2],re.I):artifact_level=level
                elif artifact_level is not None and level<=artifact_level:artifact_level=None
            if artifact_level is not None:
                for target in re.findall(r'\.pose/specs/[^\s\x60\x22|<>]+',line):
                    claims.append({'projeto':project,'arquivo_linha':f'{name}:{number}','alvo':target.rstrip('),.;'),'classe':'artifact path claim candidate; resolve through verified relocation, not textual rewrite','codigo':line.strip()[:4096],'codigo_sha256':hashlib.sha256(line.strip().encode()).hexdigest()})
            if file.suffix=='.md':
                for target in re.findall(r'\]\(([^)]+)\)',line):
                    relative=posixpath.normpath(posixpath.join(str(Path(name).parent),target.split('#',1)[0]))
                    if '://' not in target and ('specs/' in target or '/spec:' in target or relative.startswith(('.pose/specs/','pose-dist/.pose/specs/'))):
                        links.append({'projeto':project,'arquivo_linha':f'{name}:{number}','alvo':target,'classe':'link histórico ou de trabalho; preservar resolução por identidade/localização'})
            if link_only: continue
            matches=list(literal.finditer(line));api=list(calls.finditer(line))
            binding=project=='proj.harne8' and deployment.search(line)
            if not matches and not api and not binding: continue
            kinds=sorted({m[1] or m[2] for m in matches}|{apis[m[1]] for m in api})
            if binding:kinds.append('engine-binding')
            role=('fixture/teste' if name.endswith('_test.go') or name.startswith('tests/') else 'documentação/template' if file.suffix=='.md' else 'candidato reader/writer/binding')
            need='Preservar universo completo até justificar seleção; verificar leitor/escritor, perdas e contrato no contexto da função.'
            cls='todas/agregado (conservador)'
            if api and all(m[1] in {'GetSpec','GetRoadmap','GetStartStatus','GetStartRecord','pose_get_spec'} for m in api):cls='lookup pontual'
            if kinds==['engine-binding']:cls='deployment';need='Qualificar revisão, wrapper, hooks, CI/MCP e consumidores; não é listagem direta de specs.'
            code=line.strip()
            rows.append({'projeto':project,'arquivo_linha':f'{name}:{number}','colecao':','.join(kinds),'api':','.join(m[1] for m in api) or 'literal/binding direto','papel':role,'funcao':func[:1024],'classe':cls,'demanda_semantica':need,'codigo':code[:4096],'codigo_sha256':hashlib.sha256(code.encode()).hexdigest(),'codigo_truncated':str(len(code)>4096).lower()})
    files_read[project]=count
fields=['projeto','arquivo_linha','colecao','api','papel','funcao','classe','demanda_semantica','codigo','codigo_sha256','codigo_truncated']
with (out/'inventory-expanded.tsv').open('w') as f:
    w=csv.DictWriter(f,fields,delimiter='\t');w.writeheader();w.writerows(sorted(rows,key=lambda r:(r['projeto'],r['arquivo_linha'])))
with (out/'spec-links.tsv').open('w') as f:
    w=csv.DictWriter(f,['projeto','arquivo_linha','alvo','classe'],delimiter='\t');w.writeheader();w.writerows(links)
with (out/'spec-path-claims.tsv').open('w') as f:
    w=csv.DictWriter(f,['projeto','arquivo_linha','alvo','classe','codigo','codigo_sha256'],delimiter='\t');w.writeheader();w.writerows(claims)
required={'proj.pose-dist':['pose-mcp/internal/pose/index_generation.go','pose-mcp/internal/pose/delivery_integrity.go','pose-mcp/internal/cli/insights.go','pose-mcp/internal/cli/recurrence_effect.go','pose-mcp/internal/cli/semantic_suggest.go','pose-mcp/internal/pose/remediation_lineage.go','tests/release/compat.sh','tests/journeys/install-and-upgrade.sh','tests/e2e/review-bundle/run.sh','tests/install/run.sh','tests/quickstart/first-governed-loop.sh'], 'proj.harne8':['scripts/pose-cli-local.sh','scripts/pose-hook.sh','scripts/pose-mcp-local.sh','scripts/sync-pose-sources.sh','.github/workflows/ci.yml']}
missing=[]
for project,paths in required.items():
    for path in paths:
        if not any(r['projeto']==project and r['arquivo_linha'].startswith(path+':') for r in rows):missing.append(project+'/'+path)
required_locations=[('proj.pose-dist','pose-mcp/internal/pose/index_generation.go',922),('proj.pose-dist','pose-mcp/internal/pose/delivery_integrity.go',597),('proj.pose-dist','pose-mcp/internal/cli/insights.go',504),('proj.pose-dist','pose-mcp/internal/cli/recurrence_effect.go',143),('proj.pose-dist','pose-mcp/internal/cli/semantic_suggest.go',100),('proj.pose-dist','pose-mcp/internal/pose/remediation_lineage.go',159)]
missing_locations=[]
for project,path,line in required_locations:
    if not any(row['projeto']==project and row['arquivo_linha']==f'{path}:{line}' for row in rows):missing_locations.append(f'{project}/{path}:{line}')
if not any(row['projeto']=='proj.harne8' and row['arquivo_linha'].startswith('workers/app/test/onboarding.test.mjs:') for row in rows):missing_locations.append('proj.harne8/workers/app/test/onboarding.test.mjs')
working_trees={}
for project,root in [('proj.pose-dist',motor),('proj.harne8',parent)]:
    status=subprocess.check_output(['git','status','--porcelain=v1','--untracked-files=no'],cwd=root,text=True)
    diff=subprocess.check_output(['git','diff','--binary','HEAD'],cwd=root)
    working_trees[project]={'tracked_status':status.splitlines(),'dirty':bool(status),'tracked_diff_sha256':hashlib.sha256(diff).hexdigest(),'untracked_inputs':'excluded from tracked-consumer inventory; this includes new planning drafts, not production readers'}
meta={'captured_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'tracked_files_read':files_read,'candidate_lines':len(rows),'link_targets':len(links),'artifact_claim_path_candidates':len(claims),'missing_review_r1_consumers':missing,'missing_review_r1_locations':missing_locations,'working_trees':working_trees,'method':'tracked paths with current working-tree bytes and explicit dirty status; source/script/template literals and named APIs; links and artifact-path claims separately; conservative candidates, not reachability proof','revisions':{project:subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip() for project,root in [('proj.pose-dist',motor),('proj.harne8',parent)]},'input_hashes':hashes}
(out/'inventory-expanded-metadata.json').write_text(json.dumps(meta,indent=2,ensure_ascii=False)+'\n')
print(json.dumps({k:v for k,v in meta.items() if k!='input_hashes'},indent=2,ensure_ascii=False))
