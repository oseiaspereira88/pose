"""Replay trusted tutorial snippets in a temporary lab with a supplied CLI."""
from pathlib import Path
import argparse
import os
import re
import subprocess
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--release", action="store_true", help="use the layout-1 resume")
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[2]
    page = (root / "docs-site/docs/quickstart.md").read_text()
    blocks = re.findall(r"```bash\n(.*?)\n```", page, re.S)
    goal, requirement, artifacts, trace = re.findall(r"```markdown\n(.*?)\n```", page, re.S)
    if len(blocks) != 22 or not blocks[0].startswith("(\n"):
        raise SystemExit("Check tutorial block boundaries before running the lab")

    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp)
        binary = home / ".local/bin/pose"
        binary.parent.mkdir(parents=True)
        binary.symlink_to(args.binary.resolve(strict=True))
        env = dict(os.environ, HOME=tmp, TMPDIR=tmp, POSE_LOCALE="en")
        for key in ("POSE_PROJECT_ROOT", "POSE_PROJECT_ROOTS", "POSE_DEFAULT_PROJECT_ID",
                    "HARNE8_PROJECTS_DIR", "GIT_WORK_TREE", "GIT_DIR", "GIT_INDEX_FILE"):
            env.pop(key, None)
        # Use the reader's Markdown examples for both manual editing pauses.
        edit = r"""python3 - <<'PY'
from pathlib import Path
import re
spec, = Path('.pose').glob('**/specs/*-customer-export.md')
text = spec.read_text()
"""
        fill = edit + f"""
text = re.sub(r'### Goal.*?<!-- Why it is worth doing now\\. -->', {goal!r}, text, count=1, flags=re.S)
text = text.replace('- R1: \\n', {requirement!r} + '\\n', 1)
text = text.replace('- modified: path/to/file', {artifacts.split(chr(10), 1)[1]!r})
spec.write_text(text)
PY"""
        link = edit + f"""
text = re.sub(r'### Requirement trace.*?(?=\\n### )', {trace!r} + '\\n', text, count=1, flags=re.S)
spec.write_text(text)
PY"""
        # The fixture's reviewer is synthetic. Never execute shell text from CLI output.
        reviewer = r"""python3 - <<'PY'
import shlex, subprocess
from pathlib import Path
line, = [s for s in Path('../attest').read_text().splitlines() if s.startswith('closeout_plan.attest=')]
command = line.split('=', 1)[1].replace('<id>', 'agent:reviewer')
command = command.replace('<your conclusion>', 'reviewed R1 and its test')
argv = shlex.split(command)
if argv[:3] != ['pose', 'review', 'attest']:
    raise SystemExit('unexpected review command')
subprocess.run(argv, check=True)
PY"""
        script = ["set -euo pipefail"]
        for i, block in enumerate(blocks):
            if i == 0 or i == (17 if args.release else 16):
                continue  # The verified binary is supplied by CI.
            if i in (4, 11, 14, 15):
                before, _, gate = block.rpartition("\n")
                status = 3 if i == 15 else 1
                output = " > ../attest" if i == 15 else ""
                script.extend([before, "code=0", f"{gate}{output} || code=$?",
                               f'test "$code" = {status}'])
            else:
                script.append(block)
            if i in (4, 14, 15):
                script.append({4: fill, 14: link, 15: reviewer}[i])
        lab_script = home / "lab.sh"
        lab_script.write_text("\n".join(script) + "\n")
        subprocess.run(["bash", lab_script], cwd=home, env=env, check=True)


if __name__ == "__main__":
    main()
