"""Check generated reference sections. Pass --write to refresh them."""
import argparse
from collections import Counter, defaultdict
import json
from pathlib import Path
import re

root = Path(__file__).resolve().parents[1]


def risks():
    catalog = root / "pose-mcp/internal/mcpserver/testdata/tool-catalog.golden.json"
    tools = json.loads(catalog.read_text())["governance"]
    counts = Counter(row["risk"] for row in tools.values())
    yield f"**{len(tools)} tools** · " + " · ".join(
        f"{counts[key]} {key}" for key in sorted(counts)
    )
    yield ""
    yield "| Tool | Risk | Activation |"
    yield "|---|---|---|"
    for name, row in sorted(tools.items(), key=lambda pair: (pair[1]["risk"], pair[0])):
        activation = row["activation"] if row.get("optional") else "Standard"
        yield f"| `{name}` | `{row['risk']}` | {activation} |"


def commands():
    manual = (root / "POSE.md").read_text()
    forms = defaultdict(list)
    for block in re.findall(r"```bash\n(.*?)\n```", manual, re.S):
        # Continue argument lists on indented lines, excluding annotated prose.
        block = re.sub(r"\n +(?=\[--)", " ", block)
        for line in block.splitlines():
            if not line.startswith("pose "):
                continue
            for invocation in line.split("#")[0].split(" | pose "):
                form = invocation.strip().removeprefix("pose ")
                if form and form not in forms[form.split()[0]]:
                    forms[form.split()[0]].append(form)
    for letter in sorted({key[0] for key in forms}):
        yield f"### {letter.upper()}"
        yield ""
        for name in sorted(forms):
            if name.startswith(letter):
                for form in forms[name]:
                    yield f"- `pose {form}`"
        yield ""


def roadmaps():
    yield "| Roadmap | Recorded status |"
    yield "|---|---|"
    for path in sorted((root / ".pose/project/roadmaps").glob("*.md")):
        fields = path.read_text().split("---", 2)[1]
        status = re.search(r"^status:\s*([\w-]+)", fields, re.M)[1]
        url = f"https://github.com/oseiaspereira88/pose/blob/main/{path.relative_to(root)}"
        yield f"| [{path.stem}]({url}) | `{status}` |"


def check_examples():
    tutorial = (root / "docs-site/docs/quickstart.md").read_text()
    install = re.search(r"```bash\n(.*?)\n```", tutorial, re.S)[1]
    for name in ("README.md", "README.pt-BR.md"):
        if install not in (root / name).read_text():
            raise SystemExit(f"Verified installation differs in {name}")
    for name in ("spec", "roadmap", "knowledge"):
        def keys(folder):
            header = (root / folder / f"{name}.md").read_text().split("---", 2)[1]
            return re.findall(r"^(\w+):", header, re.M)

        if keys(".pose/governance/templates") != keys("locales/pt-BR/.pose/templates"):
            raise SystemExit(f"Portuguese template fields differ for {name}")
    history = (root / "docs-site/historical-links.md").read_text()
    for link in re.findall(r"\]\((\.\./[^)#]+)", history):
        if not (root / "docs-site" / link).is_file():
            raise SystemExit(f"Historical file moved again: {link}")


# Labels and pinned examples that name the published baseline. Statements of
# fact about a release ("measured with v7.4.1") stay as written.
BASELINE_LABELS = re.compile(
    r"(?:compare with|Applies to:\*\* POSE|unavailable in|published baseline) v?(\d+\.\d+\.\d+)"
    r"|releases/download/v(\d+\.\d+\.\d+)"
    r"|/(?:blob|tree)/v(\d+\.\d+\.\d+)"
    r"|pose_(\d+\.\d+\.\d+)_"
)


def check_baseline():
    """Every page that names the published baseline names the one the engine
    builds from, so a release that moves the baseline fails here until the
    pages follow it."""
    source = (root / "pose-mcp/internal/version/version.go").read_text()
    baseline = re.search(r'^var Version = "(\d+\.\d+\.\d+)"', source, re.M)[1]
    stale = []
    for path in sorted((root / "docs-site/docs").rglob("*.md")):
        for number, line in enumerate(path.read_text().splitlines(), 1):
            for match in BASELINE_LABELS.finditer(line):
                named = next(group for group in match.groups() if group)
                if named != baseline:
                    stale.append(f"{path.relative_to(root)}:{number} names v{named}")
    if stale:
        raise SystemExit(
            f"The published baseline is v{baseline}; these pages name another "
            "(the settings page comes from pose-mcp/internal/pose/settings_reference.go):\n"
            + "\n".join(stale)
        )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true")
    args = parser.parse_args()
    check_examples()
    check_baseline()
    for page, rows in [("cli", commands), ("mcp", risks), ("product-roadmaps", roadmaps)]:
        path = root / f"docs-site/docs/{page}.md"
        old = path.read_text()
        key = rows.__name__
        start = f"<!-- generated:{key} -->"
        end = f"<!-- end:{key} -->"
        head, rest = old.split(start)
        _, tail = rest.split(end)
        body = "\n".join(rows()).strip()
        new = f"{head}{start}\n\n{body}\n\n{end}{tail}"
        if old != new:
            if not args.write:
                raise SystemExit(f"{path.name} is stale. Run python3 docs-site/reference.py --write")
            path.write_text(new)


if __name__ == "__main__":
    main()
