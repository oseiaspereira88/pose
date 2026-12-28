"""Failure controls for the storage scale protocol (Linux)."""
import os
from pathlib import Path
import sys
import tempfile
import unittest

from bench_pose_storage import BUDGET, fixture, sample, summarize


class Controls(unittest.TestCase):
    def test_reproducible_counts(self):
        with tempfile.TemporaryDirectory() as folder:
            a = fixture(Path(folder) / "a", 100, BUDGET["seed"])
            b = fixture(Path(folder) / "b", 100, BUDGET["seed"] + 15)
            self.assertEqual(a, b)

    def test_censored_and_slow_samples(self):
        row = (1, 100, 0, 0, 0)
        with self.assertRaisesRegex(RuntimeError, "incomplete"):
            summarize([row] * 2, 100, 3)
        with self.assertRaisesRegex(RuntimeError, "latency"):
            summarize([row, row, (99999, 100, 0, 0, 0)], 100, 3)
        with self.assertRaisesRegex(RuntimeError, "RSS"):
            summarize([row, row, (1, 9999999, 0, 0, 0)], 100, 3)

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
