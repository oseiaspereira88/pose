"""Linux storage benchmark. Use bench_governance.py storage --help."""
import argparse
import ctypes
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import shutil
import statistics
import struct
import subprocess
import tempfile
import time

BUDGET = json.loads(Path(__file__).with_name("pose-storage-budgets.json").read_text())


def check(condition, reason):
    if not condition:
        raise RuntimeError(reason)


def spec_text(slug, digest, closed):
    return f"""---
slug: {slug}
status: {'done' if closed else 'in-progress'}
created_at: 2020-01-01
completed_at: {'2020-02-01' if closed else ''}
depends_on:
priority: 2
components: example
task_type: feature
---
# Spec: {slug}
## 1. Intent
Check the synthetic example.
## 2. Requirements
- R1: Verify example {digest}.
## 3. Technical Plan
Record the example.
## 4. Tasks
- [{'x' if closed else ' '}] Verify R1.
## 5. Decisions
Preserve the input.
## 6. Validation
Run TestExample.
### Requirement trace
- R1 [satisfied] test:TestExample
## 7. Final Report
Synthetic fixture.
"""


def fixture(root, count, seed):
    """Layout 1 synthetic histories. Auxiliary records model byte cost only."""
    base = root / ".pose"
    for folder in ("specs", "review-runs", "reports", "releases", "review-run-proofs"):
        (base / folder).mkdir(parents=True)
    (root / "example_test.go").write_text('package example\nimport "testing"\nfunc TestExample(t *testing.T) {}\n')
    active = set()
    totals = {"files": 0, "bytes": 0, "closed_files": 0, "closed_bytes": 0,
              "incremental_files": 0, "incremental_bytes": 0}

    def write_fixture_file(folder, name, text, previous=None):
        data = text.encode()
        (base / folder / name).write_bytes(data)
        totals["files"] += 1
        totals["bytes"] += len(data)
        if closed:
            totals["closed_files"] += 1
            totals["closed_bytes"] += len(data)
            totals["incremental_files"] += int(previous is None)
            totals["incremental_bytes"] += len(data) - (len(previous.encode()) if previous is not None else 0)

    for i in range(count):
        closed = i >= BUDGET["active"]
        slug = f"unit-{i:05d}"
        if not closed:
            active.add(slug)
        digest = hashlib.sha256(f"{seed}-{i}".encode()).hexdigest()
        proof = i // 8
        # The spec already existed. Shared records count at their first closure.
        write_fixture_file("specs", slug + ".md", spec_text(slug, digest, closed),
                           previous=spec_text(slug, digest, False) if closed else None)
        if closed:
            if i == BUDGET["active"] or i % 8 == 0:
                write_fixture_file("review-run-proofs", f"{proof}.json", json.dumps({"proof": proof}))
            attempts = 1 + int((i + seed) % 3 == 0)
            for attempt in range(attempts):
                write_fixture_file("review-runs", f"{slug}-{attempt}.transcript",
                     json.dumps({"proof": proof, "verdict": "rejected" if attempt + 1 < attempts else "accepted",
                                 "sample": digest * 32}))
            if (i + seed) % 5 == 0:
                write_fixture_file("reports", slug + ".json", json.dumps({"amendment": slug, "at": BUDGET["clock"]}))
            if i % 50 == 0:
                write_fixture_file("releases", slug + ".json", json.dumps({"release": slug}))
    return active, totals


def transient_bytes(scratch, out, err):
    """Sample the child TMPDIR and the two anonymous capture files."""
    blocks = sum(os.fstat(f.fileno()).st_blocks for f in (out, err))
    seen = set()
    for name in Path(scratch).rglob("*"):
        try:
            st = name.lstat()
        except FileNotFoundError:
            continue  # the child released it before the sample
        key = (st.st_dev, st.st_ino)
        if key not in seen:
            blocks += st.st_blocks
            seen.add(key)
    return blocks * 512


def session_rss_kib(leader):
    """Sum resident pages in the isolated session, including concurrent Git children.

    Short-lived processes may escape sampling and shared pages count once
    per process. Keep wait4's independent high-water mark for budget checks.
    """
    pages = 0
    for pid in os.listdir("/proc"):
        if not pid.isdecimal():
            continue
        try:
            if os.getsid(int(pid)) != leader:
                continue
            # stat field 6 is the session, 24 is RSS. Recheck session in
            # the same read as RSS in case the PID was recycled.
            fields = Path("/proc", pid, "stat").read_bytes().rsplit(b")", 1)[1].split()
            if int(fields[3]) == leader:
                pages += max(0, int(fields[21]))
        except (FileNotFoundError, ProcessLookupError):
            continue
    return pages * os.sysconf("SC_PAGE_SIZE") // 1024


def sample(command, root, env, timeout, scoped=False):
    # Observe actual reads on the flat synthetic transcript directory.
    # Any access (including an overflow) invalidates a scoped sample.
    libc = ctypes.CDLL(None)
    fd = libc.inotify_init1(os.O_NONBLOCK | os.O_CLOEXEC)
    check(fd >= 0, "inotify unavailable")
    try:
        directory = root / ".pose" / "review-runs"
        if scoped:
            check(libc.inotify_add_watch(fd, os.fsencode(directory), 1) >= 0, "watch unavailable")
        with tempfile.TemporaryDirectory() as scratch, tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
            start = time.monotonic()
            with subprocess.Popen(command, cwd=root, env=dict(env, TMPDIR=scratch), stdout=out, stderr=err,
                                  start_new_session=True) as proc:
                try:
                    # Some Linux hosts deny opening /proc/<pid>/io after exit.
                    # Bind the descriptor to our live child, then read the final
                    # counters while waitid still pins the zombie.
                    peak = session_peak = 0
                    with Path(f"/proc/{proc.pid}/io").open() as counters:
                        while True:
                            done = os.waitid(os.P_PID, proc.pid, os.WEXITED | os.WNOWAIT | os.WNOHANG)
                            session_peak = max(session_peak, session_rss_kib(proc.pid))
                            peak = max(peak, transient_bytes(scratch, out, err))
                            check(time.monotonic() - start < timeout, f"sample timed out: {command[1]}")
                            if done:
                                break
                            time.sleep(0.002)
                        elapsed = (time.monotonic() - start) * 1000
                        io = dict(line.split(": ") for line in counters.read().splitlines())
                    _, status, usage = os.wait4(proc.pid, 0)
                    proc.returncode = os.waitstatus_to_exitcode(status)
                finally:
                    if proc.returncode is None:
                        try:
                            os.killpg(proc.pid, 9)
                        except ProcessLookupError:
                            pass
            check(proc.returncode == 0, "command failed: " + command[1])
            if scoped:
                seen = set()
                while True:
                    try:
                        events = os.read(fd, 65536)
                    except BlockingIOError:
                        break
                    offset = 0
                    while offset < len(events):
                        _, mask, _, size = struct.unpack_from("iIII", events, offset)
                        offset += 16
                        check(not (mask & 0x4000), "inotify queue overflow")
                        if not mask & 0x40000000:
                            seen.add(events[offset:offset+size])
                        offset += size
                check(len(seen) <= BUDGET["max_scoped_transcript_reads"],
                      f"{command[1]} touched {len(seen)} unrelated transcripts")
            out.seek(0)
            return json.load(out), (elapsed, usage.ru_maxrss, int(io["rchar"]), int(io["syscr"]), session_peak, peak)
    finally:
        os.close(fd)


def timings(times, runs):
    check(len(times) == runs and runs >= BUDGET["minimum_repetitions"], "incomplete sample")
    return {"first_ms": times[0], "warm_median_ms": statistics.median(times[1:]),
            "p50_ms": statistics.median(times), "p95_ms": sorted(times)[math.ceil(.95 * runs) - 1],
            "stdev_ms": statistics.stdev(times)}


def summarize(rows, n, runs):
    check(len(rows) == runs and runs >= BUDGET["minimum_repetitions"], "incomplete sample")
    times, rss, *_ = zip(*rows)
    stats = timings(times, runs)
    check(stats["p95_ms"] <= BUDGET["max_p95_ms"][str(n)], "latency over budget")
    check(max(rss) <= BUDGET["max_rss_kib"], "RSS over budget")
    return resources(rows, stats)


def resources(rows, stats):
    _, rss, reads, calls, sessions, peaks = zip(*rows)
    return {**stats, "max_rss_kib": max(rss),
            "max_rchar": max(reads), "max_read_calls": max(calls),
            "sampled_peak_session_rss_kib": max(sessions),
            "sampled_peak_transient_bytes": max(peaks)}


def restore_samples(tmp, git, head, runs):
    """Time a fresh transfer and its Git verification, excluding the space census."""
    clones, verified = [], []
    for i in range(runs):
        with tempfile.TemporaryDirectory(dir=tmp) as folder:
            restore = Path(folder) / "restored"
            start = time.monotonic()
            git("clone", "-q", "--no-local", str(tmp / "source"), str(restore))
            clones.append((time.monotonic() - start) * 1000)
            check(git("rev-parse", "HEAD", cwd=restore).decode().strip() == head, "restore revision")
            git("fsck", "--full", cwd=restore)
            check(not git("status", "--porcelain", cwd=restore), "restore mismatch")
            verified.append((time.monotonic() - start) * 1000)
            if i == 0:
                # Preserve the historical source + one clone observation.
                allocated = sum(p.stat().st_blocks * 512 for p in tmp.rglob("*") if p != Path(folder))
    return {"restore_ms": clones[0], "clone": timings(clones, runs),
            "restore_git_verified": timings(verified, runs), "coexisting_allocated_bytes": allocated}


def run(tmp, n, binary, env, runs, timeout):
    start = time.monotonic()
    root = tmp / "source"
    active, totals = fixture(root, n, BUDGET["seed"])

    def git(*args, cwd=root):
        return subprocess.check_output(["git", *args], cwd=cwd, env=env, timeout=timeout,
                                       stderr=subprocess.DEVNULL)

    git("init", "-q", "--object-format=sha1")
    git("add", ".")
    git("-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "user.name=Bench", "-c", "user.email=bench@example.org", "commit", "-qm", "fixture")
    git("repack", "-adq")
    pack = sum(f.stat().st_size for f in (root / ".git/objects/pack").glob("*.pack"))
    closed = n - len(active)
    report = {"specs": n, "active_count": len(active), "setup_ms": (time.monotonic() - start) * 1000,
              "head": git("rev-parse", "HEAD").decode().strip(), "pack_bytes": pack,
              "bytes_per_closed": totals["closed_bytes"] / closed,
              "files_per_closed": totals["closed_files"] / closed, **totals}
    for key in ("files", "bytes"):
        report["incremental_" + key + "_per_closed"] = totals["incremental_" + key] / closed
    for metric in ("bytes_per_closed", "files_per_closed"):
        check(report[metric] <= BUDGET["max_" + metric], metric)
    commands = {"active": ["specs", "--status", "in-progress"],
                "single": ["lint-spec", f"unit-{n-1:05d}", "--strict"],
                "global": ["lint-spec", "--all", "--strict"],
                "inventory": ["storage", "status"]}
    for name, args in commands.items():
        rows = []
        for _ in range(runs):
            result, row = sample([binary, *args, "--json"], root, env, timeout, name in ("single", "active"))
            if name == "active":
                check(len(result) == len(active) and {s["slug"] for s in result} == active, "wrong active set")
            elif name == "inventory":
                expected = {k: totals[k] for k in ("files", "bytes")}
                check(result["complete"] and result["logical"] == expected, "local census mismatch")
                check(all(result["git"]["head"][k] == v for k, v in expected.items()), "HEAD mismatch")
            else:
                check(result["outcome"] == "pass" and result["counts"]["specs_checked"] ==
                      (n if name == "global" else 1), "wrong lint verdict or coverage")
            rows.append(row)
        try:
            report[name] = summarize(rows, n, runs)
        except RuntimeError as exc:
            raise RuntimeError(f"{n} specs, {name}: {exc}") from exc
    report.update(restore_samples(tmp, git, report["head"], runs))
    return report


def history_check(root, head, binary, env, runs, timeout):
    def verify():
        def git(*args):
            return subprocess.check_output(["git", *args], cwd=root, env=env, timeout=timeout).strip()
        check(git("rev-parse", "--show-toplevel") == os.fsencode(root)
              and git("rev-parse", "HEAD") == head.encode()
              and not git("status", "--porcelain", "--untracked-files=all"), "dirty or unexpected checkout")

    rows = []
    for _ in range(runs):
        verify()
        try:
            result, row = sample([binary, "check", "--no-reuse", "--json"], root, env, timeout)
        finally:
            verify()
        check(result.get("schema_version") == 1 and result.get("command") == "check"
              and result.get("outcome") == "pass", "missing successful check verdict")
        rows.append(row)
    return {"mode": "history", "head": head, "runs": runs, "qualified": False,
            **resources(rows, timings([row[0] for row in rows], runs))}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", default="pose")
    parser.add_argument("--runs", type=int, default=3)
    parser.add_argument("--timeout", type=float, default=240)
    parser.add_argument("--qualification", action="store_true")
    parser.add_argument("--history", type=Path, help="authorized clean checkout for full checks")
    parser.add_argument("--expect-head", help="full commit ID required with --history")
    args = parser.parse_args(argv)
    if bool(args.history) != bool(args.expect_head) or (args.history and args.qualification):
        parser.error("use --history and --expect-head together, separately from --qualification")
    limit = 7200 if args.history else 900
    binary = shutil.which(args.binary)
    if not binary or platform.system() != "Linux" or not 3 <= args.runs <= 100 or not 0 < args.timeout <= limit:
        parser.error(f"requires Linux, a POSE development binary, 3..100 runs and a timeout up to {limit}s")
    env = {"PATH": os.environ["PATH"], "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
           "GIT_AUTHOR_DATE": BUDGET["clock"], "GIT_COMMITTER_DATE": BUDGET["clock"],
           "POSE_USAGE_SUPPRESS_CLI": "1", "LC_ALL": "C"}
    if args.history:
        print(json.dumps(history_check(args.history.resolve(strict=True), args.expect_head,
                                       str(Path(binary).resolve()), env, args.runs, args.timeout)))
        return 0
    mode = "qualification" if args.qualification else "smoke"
    for n in BUDGET[mode]:
        with tempfile.TemporaryDirectory(prefix="pose-scale-") as tmp:
            result = run(Path(tmp), n, str(Path(binary).resolve()), env, args.runs, args.timeout)
            print(json.dumps({"mode": mode, "runs": args.runs, **result}), flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
