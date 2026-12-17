"""Check the retention census against the published tree without checking it out."""
from collections import Counter, defaultdict
import csv
import graphlib
import json
from pathlib import Path
import subprocess

source = Path(__file__).resolve().parent
root = Path.cwd()
snapshot = "e049d2984cc57ad6fa342b13b9ed8b45cf4e5c83"


def rows(name):
    with (source / (name + ".csv")).open(encoding="utf-8", newline="") as stream:
        return list(csv.DictReader(stream))


def require(check, message):
    if not check:
        raise ValueError(message)


def check_snapshot():
    raw = subprocess.check_output(
        ["git", "ls-tree", "-lrz", snapshot, "--", ".pose"], cwd=root
    )
    sizes = {}
    tracked = Counter()
    total = Counter()
    for entry in raw.split(b"\0"):
        if not entry:
            continue
        meta, path = entry.decode().split("\t", 1)
        size = sizes[path] = int(meta.split()[3])
        for parent in Path(path).parents:
            tracked[parent.as_posix()] += 1
            total[parent.as_posix()] += size
    directories = rows("pastas")
    per_dir = {row["pasta"]: row for row in directories}
    require(len(per_dir) == len(directories), "duplicate directory")
    children = Counter()
    for name, row in per_dir.items():
        require(int(row["versionados"]) == tracked[name], name)
        require(int(row["bytes_versionados"]) == total[name], name)
        children[Path(name).parent.as_posix()] += int(row["arquivos"])
    for name, row in per_dir.items():
        require(children[name] + int(row["arquivos_diretos"]) == int(row["arquivos"]), name)
    require((tracked[".pose"], total[".pose"]) == (19181, 1217000746), "Git snapshot")
    require(sum(int(r["arquivos_diretos"]) for r in directories) == 19224, "local files")
    specs = rows("specs")
    require(len({r["slug"] for r in specs}) == len(specs) == 687, "spec identities")
    for row in specs:
        prefix = ".pose/evidence/spec/" + row["slug"]
        require(row["spec"] in sizes, row["spec"])
        require(int(row["bytes_em_evidence_spec"]) == total[prefix], prefix)
        require(int(row["arquivos_em_evidence_spec"]) == tracked[prefix], prefix)
    require(sum(int(r["bytes_em_evidence_spec"]) for r in specs) == total[".pose/evidence/spec"], "unmapped scope")
    candidates = rows("triagem")
    require(len({r["arquivo"] for r in candidates}) == len(candidates) == 1004, "triage")
    require(sum(int(r["listado_como_antigo"]) for r in candidates) == 130, "reports")
    for row in candidates:
        require(sizes[row["arquivo"]] == int(row["bytes"]), row["arquivo"])
    print("snapshot:", snapshot, tracked[".pose"], "files,", total[".pose"], "bytes")


def check_dependencies():
    index = root / ".pose/index"
    graph = json.loads((index / "spec-graph.json").read_text(encoding="utf-8"))
    roadmaps = json.loads((index / "roadmaps.json").read_text(encoding="utf-8"))["roadmaps"]
    dependencies = defaultdict(set)
    for edge in graph["edges"]:
        dependencies[edge["from"]].add(edge["to"])
    members = set()
    for roadmap in ("pose-storage-sustainability", "pose-instance-layout"):
        milestones = roadmaps[roadmap]["milestones"]
        groups = {m["id"]: m["specs"] for m in milestones}
        for m in milestones:
            for spec in m["specs"]:
                require(spec not in members, "duplicate membership: " + spec)
                members.add(spec)
                for ref in m.get("after", []):
                    dependencies[spec].update([ref[5:]] if ref.startswith("spec:") else groups[ref])
    def ancestors(node):
        pending = [node]
        seen = set()
        while pending:
            current = pending.pop()
            if current in seen:
                continue
            require(current in graph["specs"], "unknown spec: " + current)
            seen.add(current)
            pending.extend(dependencies[current])
        return seen
    closure = set().union(*(ancestors(spec) for spec in members))
    list(graphlib.TopologicalSorter({s: dependencies[s] for s in closure}).static_order())
    pack = "pose-review-evidence-packs-preserve-witnesses"
    require(pack in members and "pose-storage-evidence-expiry" in members, "missing scope")
    require("pose-storage-evidence-expiry" not in ancestors(pack), "pack requires expiry")
    print("dependencies:", len(closure), "specs, acyclic, packing independent of expiry")


if __name__ == "__main__":
    check_snapshot()
    check_dependencies()
