"""Read-only integrity checks for this study; output is only the JSON argument.

Run from pose-dist. This does not qualify the proposed features or close specs.
"""
import argparse,csv,hashlib,json,re
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('--json-out',type=Path);a=p.parse_args()
r=Path.cwd();d=r/'.pose/reports/spec-archive-study'
errors=[]
meta=json.loads((d/'inventory-expanded-metadata.json').read_text())
rows=list(csv.DictReader((d/'inventory-expanded.tsv').open(),delimiter='\t'))
for row in rows:
 root=r if row['projeto']=='proj.pose-dist' else r.parent
 path,line=row['arquivo_linha'].rsplit(':',1);f=root/path
 if not f.is_file():errors.append('missing inventory input: '+str(f));continue
 text=f.read_text().splitlines();n=int(line)
 if n>len(text) or hashlib.sha256(text[n-1].strip().encode()).hexdigest()!=row['codigo_sha256']:errors.append('changed inventory line: '+row['projeto']+'/'+row['arquivo_linha'])
for key,digest in meta['input_hashes'].items():
 project,path=key.split('/',1);f=(r if project=='proj.pose-dist' else r.parent)/path
 if not f.is_file() or hashlib.sha256(f.read_bytes()).hexdigest()!=digest:errors.append('changed inventoried file: '+key)
claims=list(csv.DictReader((d/'spec-path-claims.tsv').open(),delimiter='\t'))
for row in claims:
 root=r if row['projeto']=='proj.pose-dist' else r.parent
 path,line=row['arquivo_linha'].rsplit(':',1);f=root/path
 text=f.read_text().splitlines();n=int(line)
 if n>len(text) or hashlib.sha256(text[n-1].strip().encode()).hexdigest()!=row['codigo_sha256']:errors.append('changed claim path line: '+row['projeto']+'/'+row['arquivo_linha'])
files=[r/'.pose/reports/2026-11-17-spec-archive-and-input-scaling.md',r/'.pose/adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md',r/'.pose/specs/2026-11-10-pose-review-check-time-and-output-regression-test.md']
slugs=['pose-spec-catalogue-indexed-by-identity','pose-spec-discovery-selects-active-work','pose-spec-archive-preserves-reference-history','pose-governance-ledgers-indexed-by-scope','pose-review-evidence-packs-preserve-witnesses']
files += [r/'.pose/specs'/('2026-11-17-'+s+'.md') for s in slugs]
for f in files:
 text=f.read_text()
 for target in re.findall(r'\]\(([^)#]+)(?:#[^)]*)?\)',text):
  if '://' not in target and not (f.parent/target).exists():errors.append('missing relative link: '+str(f.relative_to(r))+' -> '+target)
 if '/specs/' in str(f):
  if not re.search(r'^status: draft$',text,re.M):errors.append('functional spec not draft: '+f.name)
  ids=re.findall(r'^- (R\d+):',text,re.M)
  if len(ids)!=len(set(ids)):errors.append('duplicate requirement ID: '+f.name)
  for path in re.findall(r'^- modified: (.+)$',text,re.M):
   if not (r/path).is_file():errors.append('missing modified artifact: '+f.name+' '+path)
if meta['missing_review_r1_consumers']:errors.append('missing consumers raised by Opus R1')
if meta['missing_review_r1_locations']:errors.append('missing exact source locations raised by Opus R1/R2')
baseline=json.loads((d/'planning-integrity.json').read_text())
preserved=[]
for record in baseline['preserved_inputs']:
 f=Path(record['file']);original=d/'preserved-inputs.sha256'
 # Original digest is stored by the research task; do not replace it with a new one.
 hashes={path.strip().lstrip('*'):h for h,path in (line.split(None,1) for line in original.read_text().splitlines())}
 match=hashlib.sha256(f.read_bytes()).hexdigest()==hashes[str(f)]
 preserved.append({'file':str(f),'matches':match})
 if not match:errors.append('preserved input changed: '+str(f))
result={'outcome':'pass' if not errors else 'fail','candidate_lines':len(rows),'link_targets':meta['link_targets'],'artifact_claim_path_candidates':len(claims),'scope':'planning source/links/claim-paths, draft state, artifact declarations and preserved inputs; not feature validation','preserved_inputs':preserved,'errors':errors}
if a.json_out:a.json_out.write_text(json.dumps(result,indent=2,ensure_ascii=False)+'\n')
print(json.dumps(result,indent=2,ensure_ascii=False))
raise SystemExit(bool(errors))
