"""Failure controls for the storage scale protocol (Linux)."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

from bench_pose_storage import history_check, BUDGET, fixture, sample, summarize, restore_samples


class Controls(unittest.TestCase):
    def test_history_verifies_checkout_and_verdict(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            def git(*args):
                return subprocess.check_output(["git", *args], cwd=root).decode().strip()
            git("init", "-q")
            git("-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "base")
            head = git("rev-parse", "HEAD")
            def run(revision=head):
                return history_check(root, revision, "pose", os.environ, 3, 10)
            verdict = {"schema_version": 1, "command": "check", "outcome": "pass"}
            with patch("bench_pose_storage.sample", return_value=(verdict, (1, 2, 3, 4, 5, 6))) as probe:
                with self.assertRaises(RuntimeError):
                    run(head[:8])
                probe.assert_not_called()
                self.assertFalse(run()["qualified"])
                self.assertEqual(probe.call_count, 3)
                self.assertEqual(probe.call_args.args[0], ["pose", "check", "--no-reuse", "--json"])
                verdict["outcome"] = "partial"
                with self.assertRaisesRegex(RuntimeError, "verdict"):
                    run()
                def mutate(*args):
                    (root / "untracked").touch()
                    raise RuntimeError("command failed")
                probe.side_effect = mutate
                with self.assertRaisesRegex(RuntimeError, "dirty"):
                    run()

    def test_reproducible_counts(self):
        with tempfile.TemporaryDirectory() as folder:
            a = fixture(Path(folder) / "a", 100, BUDGET["seed"])
            b = fixture(Path(folder) / "b", 100, BUDGET["seed"] + 15)
            self.assertEqual(a, b)

    def test_closure_growth_matches_independent_trees(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            # Include a partial proof group, a shared proof and a release.
            for n in (11, 16, 17, 51, 100):
                before, after = root / f"open-{n}", root / f"closed-{n}"
                with patch.dict(BUDGET, active=n):
                    fixture(before, n, BUDGET["seed"])
                _, totals = fixture(after, n, BUDGET["seed"])

                def census(tree):
                    sizes = [p.stat().st_size for p in (tree / ".pose").rglob("*") if p.is_file()]
                    return len(sizes), sum(sizes)

                for key, old, new in zip(("files", "bytes"), census(before), census(after)):
                    self.assertEqual(totals["incremental_" + key], new - old)
                    self.assertLess(new - old, totals["closed_" + key])

    def test_restore_rechecks_every_clone(self):
        with tempfile.TemporaryDirectory() as folder:
            tmp = Path(folder)
            targets = []

            def git(*args, cwd=None):
                if args[0] == "clone":
                    target = Path(args[-1])
                    self.assertIn("--no-local", args)
                    self.assertFalse(target.exists())
                    target.mkdir()
                    targets.append(target)
                if args[0] == "rev-parse":
                    return b"head"
                if args[0] == "status" and len(targets) == 2:
                    return b" M changed"
                return b""

            with self.assertRaisesRegex(RuntimeError, "restore mismatch"):
                restore_samples(tmp, git, "head", 3)
            self.assertEqual(len(targets), 2)
            self.assertFalse(any(t.exists() for t in targets))

    def test_censored_and_slow_samples(self):
        row = (1, 100, 0, 0, 0, 0)
        with self.assertRaisesRegex(RuntimeError, "incomplete"):
            summarize([row] * 2, 100, 3)
        with self.assertRaisesRegex(RuntimeError, "latency"):
            summarize([row, row, (99999, 100, 0, 0, 0, 0)], 100, 3)
        with self.assertRaisesRegex(RuntimeError, "RSS"):
            summarize([row, row, (1, 9999999, 0, 0, 0, 0)], 100, 3)

    def test_session_peak_includes_concurrent_children(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            fixture(root, 100, BUDGET["seed"])
            command = ("import subprocess, sys; "
                       "code = 'import time; data = bytearray(24 * 1024**2); time.sleep(.3)'; "
                       "children = [subprocess.Popen([sys.executable, '-c', code]) for _ in range(2)]; "
                       "assert all(p.wait() == 0 for p in children); print('{}')")
            _, row = sample([sys.executable, "-c", command], root, os.environ, 10)
            report = summarize([row] * 3, 100, 3)
            self.assertGreater(report["sampled_peak_session_rss_kib"], 48 * 1024)

    def test_transient_allocation_before_exit(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            fixture(root, 100, BUDGET["seed"])
            command = ("import os, pathlib, time; "
                       "p = pathlib.Path(os.environ['TMPDIR']) / 'data'; "
                       "p.write_bytes(b'x' * 131072); time.sleep(.1); p.unlink(); print('{}')")
            result, row = sample([sys.executable, "-c", command], root, os.environ, 10)
            self.assertEqual(result, {})
            self.assertGreaterEqual(row[-1], 131072)
            self.assertGreater(row[2], 0)
            self.assertGreater(row[3], 0)

    def test_transcript_access_and_timeout(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            fixture(root, 100, BUDGET["seed"])
            read = ("from pathlib import Path\n"
                    "for f in Path('.pose/review-runs').iterdir(): f.read_bytes()\n"
                    "print('{}')")
            with self.assertRaisesRegex(RuntimeError, "unrelated transcripts"):
                sample([sys.executable, "-c", read], root, os.environ, 10, True)
            with self.assertRaisesRegex(RuntimeError, "timed out"):
                sample([sys.executable, "-c", "import time; time.sleep(30)"], root, os.environ, .05)


if __name__ == "__main__":
    unittest.main()
