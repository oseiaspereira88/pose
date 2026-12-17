"""Measure isolated index commits and check offline readers on a synthetic layout 2."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

STAMP = "2026-12-17T00:00:00Z"
INDEX = Path(".pose/index")
DESC = "generation.json"
VERSION = "v1.0.0"


def check(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def partition(files):
    """Model content-defined line blocks. Keep all bytes, including whitespace."""
    blocks, manifest = {}, {}
    for name, data in sorted(files.items()):
        ids = []
        block = bytearray()
        for line in data.splitlines(keepends=True):
            block.extend(line)
            if int(digest(line)[:2], 16) < 16:
                ids.append(digest(block))
                blocks[ids[-1]] = bytes(block)
                block.clear()
        if block:
            ids.append(digest(block))
            blocks[ids[-1]] = bytes(block)
        check(b"".join(blocks[key] for key in ids) == data, "partition changed bytes")
        manifest[name] = ids
    return blocks, json.dumps(manifest, separators=(",", ":")).encode()


def measure(root, binary, reader):
    env = dict(PATH=os.environ["PATH"], HOME=str(root.parent), LC_ALL="C",
               GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
               GIT_ALLOW_PROTOCOL="file", GIT_NO_LAZY_FETCH="1", POSE_USAGE_SUPPRESS_CLI="1")
    for role in ("AUTHOR", "COMMITTER"):
        env.update({f"GIT_{role}_NAME": "Fixture", f"GIT_{role}_EMAIL": "fixture@example.org",
                    f"GIT_{role}_DATE": STAMP})

    def run(*args, cwd=root, data=None, fail=False):
        p = subprocess.run(args, cwd=cwd, env=env, input=data, capture_output=True, timeout=90)
        check(p.returncode > 0 if fail else p.returncode == 0,
              f"{args} returned {p.returncode}: {p.stdout[-500:]!r} {p.stderr[-500:]!r}")
        if fail:
            check(b"delivery-integrity.json" in p.stdout + p.stderr, "unexpected verification failure")
        return p.stdout

    def git(*args, **kw):
        return run("git", *args, **kw)

    def write(path, body):
        path = root / path
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body, encoding="utf-8")

    def commit(subject, *paths):
        git("add", "--", *paths)
        git("commit", "-qm", subject)

    def spec(name):
        write(f".pose/project/specs/{name}.md",
              f"---\nslug: {name}\nstatus: done\ncreated_at: 2020-01-01\n"
              f"completed_at: 2020-01-02\n---\n# Spec: {name}\n\n## 3. Technical Plan\n"
              f"\n### Artifacts\n- created: {name}.txt\n")
        write(name + ".txt", name + "\n")

    def add_specs(*names):
        for name in names:
            spec(name)
        commit("add specs\n\n" + "\n".join("POSE-Spec: " + n for n in names),
               ".pose/project/specs", *(n + ".txt" for n in names))

    def read_set(cwd):
        directory = cwd / INDEX
        desc = json.loads((directory / DESC).read_bytes())
        return {n: (directory / n).read_bytes() for n in
                [DESC] + [f["name"] for f in desc["files"]]}

    def identity(name):
        st = (root / INDEX / name).stat()
        return st.st_ino, st.st_mtime_ns

    rows = []

    def publish(case):
        old = read_set(root) if (root / INDEX / DESC).exists() else {}
        stats = {n: identity(n) for n in old}
        start = git("rev-parse", "HEAD").strip()
        run(binary, "index")
        new = read_set(root)
        changed = {n for n in new if new[n] != old.get(n)}
        written = {n for n in new if identity(n) != stats.get(n)}
        check(changed <= written, "missed write")
        check(bool(changed) == (case != "identical"), "unexpected generation change")
        if changed:
            generation = json.loads(new[DESC])["generation_id"]
            commit("chore(pose): index\n\nPOSE-Index: " + generation,
                   *(INDEX / name for name in new))
        run(binary, "index", "--verify")
        end = git("rev-parse", "HEAD").strip()
        revs = end + b"\n^" + start + b"\n"
        objects = git("rev-list", "--objects", "--no-object-names", "--stdin", data=revs)
        sizes = git("cat-file", "--batch-check=%(objectsize)", data=objects).splitlines()
        churn = git("diff", "--numstat", start, end).splitlines()

        def pack():
            return git("pack-objects", "--stdout", "--revs", "--threads=1",
                       "--no-reuse-delta", "--no-reuse-object", data=revs)

        payload = pack() if changed else b""
        check(not changed or pack() == payload, "unstable pack")
        previous, prev_manifest = partition(old)
        blocks, manifest = partition(new)
        partition_delta = sum(len(blocks[k]) for k in blocks.keys() - previous.keys())
        if manifest != prev_manifest:
            partition_delta += len(manifest)
        rows.append(dict(case=case, tree=git("rev-parse", "HEAD^{tree}").decode().strip(),
                         checkout=sum(map(len, new.values())), files_written=len(written),
                         written=sum(len(new[n]) for n in written),
                         changed=sum(len(new[n]) for n in changed),
                         descriptor_only=len(new[DESC]) if DESC in changed else 0,
                         with_identity=sum(len(new[n]) for n in changed
                                           if n in (DESC, "delivery-integrity.json")),
                         partition_delta=partition_delta, objects=len(sizes),
                         raw=sum(map(int, sizes)), pack=len(payload), sha256=digest(payload),
                         added=sum(int(line.split()[0]) for line in churn),
                         removed=sum(int(line.split()[1]) for line in churn)))

    git("init", "-q", "-b", "main", "--object-format=sha1")
    write(".gitignore", ".pose/index/generations/\n")
    write(".pose/project.json", '{"layout_version":2,"schema_version":2,'
          '"project_id":"proj.cost","name":"cost"}\n')
    write(".pose/governance/policy/release.json",
          '{"schema_version":1,"adopted_at":"2026-08-03","provider":"github",'
          '"repository":"owner/repo","allow_empty":true,'
          '"version_source":{"path":"VERSION","kind":"text"}}\n')
    write("VERSION", "1.0.0\n")
    write(".pose/project/changelogs/unreleased/example.md",
          "---\nspec: example\ncategory: added\nbreaking: false\n---\nExample\n")
    spec("example")
    commit("fixture\n\nPOSE-Spec: example", ".")
    publish("initial")
    publish("identical")
    add_specs("second")
    publish("one")
    run(binary, "release", "prepare", "--version", VERSION, "--apply")
    release = Path(".pose/delivery/releases") / VERSION
    # Freeze only wall-clock fields in this disposable fixture.
    manifest = json.loads((root / release / "manifest.json").read_bytes())
    manifest["prepared_at"] = STAMP
    write(release / "manifest.json", json.dumps(manifest, indent=2) + "\n")
    for journal in (root / ".pose/project/relocations").glob("*.json"):
        write(journal, json.dumps(dict(json.loads(journal.read_bytes()), at=STAMP), indent=2) + "\n")
    commit("freeze", ".pose/project/changelogs", ".pose/project/relocations", release)
    git("tag", "-a", VERSION, "-m", VERSION)
    evidence = dict(schema_version=1, provider="github", repository="owner/repo",
                    version=VERSION, tag=VERSION, commit=git("rev-parse", "HEAD").decode().strip(),
                    published_at=STAMP, assets={"fixture": "sha256:" + digest(b"fixture")},
                    url="https://github.com/owner/repo/releases/tag/v1.0.0")
    write("evidence.json", json.dumps(evidence))
    for event in ("tagged", "published"):
        run(binary, "release", "record", "--version", VERSION, "--event", event,
            "--evidence", "evidence.json")
    events = release / "events.jsonl"
    records = (root / events).read_text().splitlines()
    write(events, "".join(json.dumps(dict(json.loads(r), recorded_at=STAMP)) + "\n" for r in records))
    commit("publish", events)
    publish("release")
    projection = json.loads(read_set(root)["releases.json"])["releases"][0]
    check(projection["state"] == "published" and not projection["gaps"], projection["gaps"])
    add_specs(*(f"batch-{i:02d}" for i in range(25)))
    publish("batch")
    git("switch", "-qc", "topic")
    add_specs("topic")
    git("switch", "-q", "main")
    add_specs("trunk")
    git("merge", "-q", "--no-ff", "topic", "-m", "merge")
    publish("merge")
    expected = read_set(root)
    graph = json.loads(expected["delivery-integrity.json"])
    check(graph["claims"] and graph["edges"] and graph["change_sets"], "empty graph")
    clone, worktree = root.parent / "clone", root.parent / "review"
    git("clone", "-q", "--no-local", root, clone)
    git("worktree", "add", "-q", "--detach", worktree)
    for cwd in (clone, worktree):
        for engine in dict.fromkeys([reader, binary]):
            check(not (cwd / INDEX / "generations").exists(), "warm cache")
            run(engine, "index", "--verify", cwd=cwd)
            missing = cwd / INDEX / "delivery-integrity.json"
            missing.unlink()
            run(engine, "index", "--verify", cwd=cwd, fail=True)
            missing.write_bytes(expected[missing.name])
        # Exercise a hypothetical local-only projection without relying
        # on the tracked files or an ignored immutable copy as input.
        for name in expected:
            if name != DESC:
                (cwd / INDEX / name).unlink()
        run(binary, "index", cwd=cwd, fail=True)
        git("restore", "--", INDEX / "delivery-integrity.json", cwd=cwd)
        run(binary, "index", cwd=cwd)
        check(read_set(cwd) == expected, "offline reconstruction changed published bytes")
        run(reader, "index", "--verify", cwd=cwd)
    return rows


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--reader", type=Path, help="also verify using an earlier binary")
    parser.add_argument("--require-reuse", action="store_true",
                        help="fail if an unchanged tracked projection is replaced")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp) / "fixture"
        repo.mkdir()
        results = measure(repo, args.binary.resolve(), (args.reader or args.binary).resolve())
        if args.require_reuse:
            for row in results:
                check(row["written"] == row["changed"], f"redundant publication: {row}")
        print(json.dumps(results, indent=2))
