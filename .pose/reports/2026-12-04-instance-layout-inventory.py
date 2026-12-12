#!/usr/bin/env python3
"""Inventory of the .pose/ instances for the layout decision (ADR instance-layout-by-purpose).

Usage: python3 -I inventory.py <engine-root> <name>=<instance-root>...
Lists each top-level .pose/ entry of each instance (files, bytes), its layout-2
family and path, the family's authority, sensitivity and retention, and the
engine source files that name it (its readers and writers)."""
import os, re, subprocess, sys

engine = sys.argv[1]
instances = [a.split("=", 1) for a in sys.argv[2:]]
src = open(os.path.join(engine, "pose-mcp/internal/pose/instance_layout.go")).read()
mapping = dict(re.findall(r'^\s*"([^"]+)":\s*"([^"]+)",', src[src.index("layoutV2Map"):src.index("var layoutVersions")], re.M))
fixed = {"project.json", "schema-version", "LICENSE", "NOTICE", "README.md", "migrations", "cache", "knowledge"}
families = {
    "project": ("intenção e decisões do projeto (autoria humana ou de agente)", "público-interno", "permanente; specs done arquivadas"),
    "governance": ("regras e entradas editadas pelo operador", "público-interno", "permanente"),
    "execution": ("estado retomável de trabalho em curso", "interno", "até a resolução; depois histórico"),
    "evidence": ("prova selada, append-only", "interno (review-private: confidencial)", "permanente"),
    "delivery": ("preparação e prova de entregas", "público-interno", "por release"),
    "knowledge": ("memória entre sessões e relatórios", "público-interno", "expira pelo frontmatter"),
    "index": ("projeção derivada, publicada por geração", "público-interno", "substituída a cada geração"),
    "cache": ("nenhuma: reconstruível", "local, não versionado", "descartável"),
    "root": ("ponto fixo de descoberta", "público", "permanente"),
}

def family_of(name):
    if name in fixed:
        return ("root", ".pose/" + name) if name != "knowledge" else ("knowledge", ".pose/knowledge")
    to = mapping.get(name)
    if to is None:
        best = max((k for k in mapping if name.startswith(k + "/")), key=len, default=None)
        to = mapping[best] + name[len(best):] if best else None
    if to is None:
        return ("sem destino", "(fica onde está; ver ADR)")
    return (to.split("/")[0] if "/" in to else to, ".pose/" + to)

def entries(root):
    base = os.path.join(root, ".pose")
    out = {}
    for name in sorted(os.listdir(base)):
        path = os.path.join(base, name)
        names = [name] if name != "indexes" else ["indexes/" + c for c in sorted(os.listdir(path))]
        for n in names:
            p = os.path.join(base, n)
            files = size = 0
            if os.path.isdir(p) and not os.path.islink(p):
                for d, _, fs in os.walk(p):
                    for f in fs:
                        files += 1
                        try:
                            size += os.lstat(os.path.join(d, f)).st_size
                        except OSError:
                            pass
            else:
                files, size = 1, os.lstat(p).st_size
            out[n] = (files, size)
    return out

def consumers(name):
    # The quoted path, with or without .pose/, and for a nested entry its own
    # last segment joined to its parent; engine code, its command, scripts,
    # release tests and CI workflows. The list is complete, not cut; whether
    # a file reads or writes the entry is not told by a literal search, since
    # writes go through variables (batch review round 3, F3).
    leaf = name.split("/")[-1]
    pats = [r'"(\.pose/)?%s[/"]' % re.escape(name)]
    if "/" in name:
        pats.append(r'"%s"' % re.escape(leaf))
    args = ["git", "-C", engine, "grep", "-n", "-E"]
    for pat in pats:
        args += ["-e", pat]
    args += ["--", "pose-mcp/internal/*.go", "pose-mcp/cmd/*.go", "scripts/*", ".github/workflows/*", "tests/release/*", ":!*_test.go"]
    res = subprocess.run(args, capture_output=True, text=True)
    readers, writers = set(), set()
    for line in res.stdout.splitlines():
        path, _, rest = line.partition(":")
        _, _, code = rest.partition(":")
        if "/" in name and leaf in code and name.split("/")[0] not in code and not re.search(r'"(\.pose/)?%s' % re.escape(name), code):
            # A bare segment counts only in a file that also names the parent.
            parent = subprocess.run(["git", "-C", engine, "grep", "-q", "-F", '"' + name.split("/")[0], "--", path])
            if parent.returncode != 0:
                continue
        readers.add(path)
    return sorted(readers)

data = {n: entries(r) for n, r in instances}
names = sorted(set().union(*[set(d) for d in data.values()]))
print("# Inventário das instâncias `.pose/` (layout de propósito)\n")
print("Gerado por `python3 -I .pose/reports/2026-12-04-instance-layout-inventory.py <motor> " + " ".join(f"{n}=<raiz>" for n, _ in instances) + "`.\n")
# The revisions measured are part of the snapshot: without them the recipe
# cannot rebuild a baseline (batch round 28, Layout11SnapshotPins).
def revision(root):
    try:
        return subprocess.run(["git", "-C", root, "rev-parse", "HEAD"], capture_output=True, text=True, check=True).stdout.strip()
    except Exception:
        return "fora do Git ou ilegível"
pins = [("motor", engine)] + [(n, r) for n, r in instances]
print("Revisões medidas: " + "; ".join(f"{n} `{revision(r)}`" for n, r in pins) + ". Para a instalação nova, registre também a versão do binário que a criou (`pose version`).\n")
print("## Famílias\n\n| Família | Autoridade | Sigilo | Retenção |\n|---|---|---|---|")
for f, (a, s, r) in families.items():
    print(f"| `{f}` | {a} | {s} | {r} |")
print("\n## Entradas por instância\n")
print("A última coluna lista, sem corte, os arquivos do motor, do comando, dos scripts, dos testes de release e dos workflows de CI que citam o caminho entre aspas, com ou sem `.pose/`, ou, para uma entrada aninhada, o último segmento num arquivo que também cita o pai. Ela não separa leitores de escritores, porque as escritas passam por variáveis, e não lista consumidores que chegam ao caminho só pelo resolvedor de layout.\n")
print("| Entrada (layout 1) | Destino (layout 2) | " + " | ".join(n for n, _ in instances) + " | Leitores e escritores no motor |")
print("|---|---|" + "---|" * len(instances) + "---|")
for name in names:
    fam, to = family_of(name)
    cells = []
    for n, _ in instances:
        v = data[n].get(name)
        cells.append(f"{v[0]} arq., {v[1]//1024} KiB" if v else "—")
    shown = ", ".join(f"`{c}`" for c in consumers(name))
    print(f"| `{name}` | `{to}` | " + " | ".join(cells) + f" | {shown or 'nenhum literal; via resolvedor'} |")
