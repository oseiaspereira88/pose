# Quickstart

**Doc type:** Tutorial · **Applies to:** POSE v7.4.1 and development where marked

Try a first refusal in chapter 2 or complete the lab to see a reviewer close
the loop. Already have `.pose/`? [Inspect before upgrading](upgrade.md).
Connecting an editor? [Start with stdio](mcp.md).

This lab closes a single spec. On the development branch that is the default
`full` workflow. For a project that queues implemented specs, follow
[deferred review](review-and-trust.md#delivery-modes) after the lab.

## Install

### Verified install

Use Git and an empty lab. The Bash lab also uses Go 1.26 or later, Python 3
and OpenSSH. POSE itself is a native binary. Run the commands in one shell.
Use a trusted machine and a directory outside your existing checkouts.

**Linux and macOS.** The next block replaces `~/.local/bin/pose`.
It checks the archive against exactly one manifest entry. To authenticate
the publisher as well, [verify the release signatures and provenance](https://github.com/oseiaspereira88/pose/blob/v7.4.1/SECURITY.md#verifying-a-release)
before extracting or running the binary.

```bash
(
  set -eu
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  V=7.4.1
  base="https://github.com/oseiaspereira88/pose/releases/download/v${V}"
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) exit 1 ;;
  esac
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  asset="pose_${V}_${os}_${arch}.tar.gz"
  curl -fsSLO "$base/$asset"
  curl -fsSLO "$base/checksums.txt"
  want="$(awk -v n="$asset" '$2 == n {print $1}' checksums.txt)"
  if [ "$os" = darwin ]; then
    got="$(shasum -a 256 "$asset")"
  else
    got="$(sha256sum "$asset")"
  fi
  [ "$want" = "${got%% *}" ] || exit 1
  tar -xzf "$asset" pose
  mkdir -p "$HOME/.local/bin"
  install -m 0755 pose "$HOME/.local/bin/pose"
)
```

Stop on any error. **Windows** users can use the [PowerShell instructions](https://github.com/oseiaspereira88/pose/blob/main/README.md#quickstart)
and put the verified executable on PATH. The lab below uses Bash on Unix.

### Prepare a new repository

```bash
export PATH="$HOME/.local/bin:$PATH"
pose version
lab="$(mktemp -d)"
cd "$lab" && git init -q
git config user.email quickstart@example.invalid
git config user.name Quickstart
mkdir svc
printf 'module example.com/svc\n\ngo 1.26\n' > svc/go.mod
git add svc/go.mod
git commit -qm initial
pose install .
```

Expect a successful strict check. Installation writes manuals, rules,
skills, the project identity, policy and an MCP binding. Use `--skip-mcp`
to omit the binding or `--locale pt-BR` for Brazilian Portuguese.
Use `--project-id` and `--project-name` to override derived values.
If the gate fails, [inspect the partial installation](troubleshooting.md)
before retrying. Leave `--force` off to preserve local manual sections.

## Detect your stacks

The lab already has a Go module. In another project use `pose init --wizard`
to review detected stacks and inspect [the validation plan](monorepo-recipes.md).
Check the number of selected steps before treating success as evidence.

## The first governed delivery

This is the whole point of the quickstart: not to show you twenty commands,
but to walk one piece of work through the lifecycle every later spec follows —
and to watch each gate **refuse for a reason you understand, and then pass**.
Every command below is the one a project runs; no status is edited by hand.
CI runs the five chapters in `tests/quickstart/first-governed-loop.sh` and
replays the Bash blocks with `tests/quickstart/replay.py`. The CSV function
illustrates traceability. Use a proper CSV encoder in production.

**Time budget.** No current budget is established: run
`tests/quickstart/measure-clean-environment.sh` in a clean container to
measure it. A measure excludes setup, reading this page, review and writing
your own spec, which is where a first real use spends its time.

### Chapter 1 — Set up

`pose install` ends by naming the next step:

```
[pose-install] next: `pose setup` — identity, the commit gate and capability decisions, one confirmed step at a time
```

Inspect the checklist without changing it. Generate a disposable test key
**outside** the repository. Use an existing protected key for real work.
The lab uses an unencrypted temporary key and cannot prove physical presence.

```bash
pose setup --no-input
keys="$(mktemp -d)"
ssh-keygen -q -t ed25519 -N "" -f "$keys/id_ed25519"
pose identity add --key "$keys/id_ed25519.pub" \
  --role maintainer --apply
pose hooks install
git status --short
```

Confirm `human:quickstart` is the registered principal. If it differs, use
the value from `pose identity list` in chapter 4. Review staged content
before every commit. Use `git add -A` only in this isolated lab.

```bash
git add -A
git commit -m "Adopt POSE" -m "POSE-Spec: pose-onboarding"
pose doctor
```

Expect no errors. Look for the onboarding spec in `.pose/specs/` on
v7.4.1 or `.pose/project/specs/` on development layout 2. In a real
project use interactive `pose setup` for guided confirmation.

### Chapter 2 — The entry gate

```bash
pose new-spec customer-export
pose lint-spec customer-export --ready-check
```

```
DoR: section Intent is missing, empty, or skeletal
spec.ready=false
```

The spec exists, but nothing about it is decided yet. POSE will not let work
start against a spec that has not said what it is for. Open the dated file printed by `new-spec`. Replace the placeholder text under the existing headings. Fill **Intent**,
one acceptance criterion with a stable ID, and the files the work will touch:

```markdown
### Goal
Export customer records as CSV for audit.

### Business value
Auditors currently request exports by hand.
```

```markdown
- R1: The exporter shall write customer records as CSV.
```

```markdown
### Artifacts
- created: svc/export.go
- created: svc/export_test.go
```

```bash
pose lint-spec customer-export --ready-check
```

### Chapter 3 — Start, implement, prove

After `spec.ready=true`, preview the start and inspect its scope.

```bash
preview="$(pose start spec:customer-export)"
printf '%s\n' "$preview"
```

Proceed only with `start.ready=true` and the current digest.

```bash
digest="$(printf '%s\n' "$preview" | sed -n 's/^start.digest=//p')"
pose start spec:customer-export --apply --digest "${digest:?}"
git add -A
git commit -m "Start customer-export" -m "POSE-Spec: customer-export"
pose suggest feature
```

The recorded start fixes the baseline and moves the spec to `in-progress`.
Create the two declared files in the lab.

```bash
cat > svc/export.go <<'GO'
package svc

import "strings"

// CSV joins customer records into one CSV line.
func CSV(records []string) string { return strings.Join(records, ",") }
GO
cat > svc/export_test.go <<'GO'
package svc

import "testing"

func TestCustomerExportWritesCSV(t *testing.T) {
	if got := CSV([]string{"a", "b"}); got != "a,b" {
		t.Fatalf("got %q", got)
	}
}
GO
```

Run the declared checks. Confirm the Go test actually ran before committing.

```bash
pose validate --strict
```

```bash
git add -A
git commit -m "Export customers" -m "POSE-Spec: customer-export"
```

### Chapter 4 — A decision the agent cannot take alone

Midway, the agent hits a question only the maintainer can answer. It does not
guess; it opens an action request that restricts what the answer affects:

```bash
request="$(pose action open --origin spec:customer-export \
  --kind decision \
  --question "Include inactive customers in the audit export?" \
  --option "include=Auditors see every customer" \
  --option "exclude=Inactive customers are left out" \
  --recommend include --recipient-role maintainer \
  --requested-by agent:impl --target requirement:R1 \
  --effect closeout:block --apply --json)"
printf '%s\n' "$request"
id="$(python3 -c 'import json,sys
print(json.load(sys.stdin)["request"]["id"])' <<<"$request")"
hash="$(python3 -c 'import json,sys
print(json.load(sys.stdin)["request"]["request_digest"])' <<<"$request")"
pose state --attention --actor maintainer
pose close spec:customer-export
```

Expect a refusal naming the open action. This exercises the decision gate.
The lab exporter joins all records supplied to it. It does not select which
customers are in the input. The maintainer can sign the lab decision below
after checking the request, principal and revision.

```bash
pose action resolve "$id" --actor human:quickstart \
  --answer include --request-digest "$hash" \
  --expected-revision 1 --idempotency-key answer-1 \
  --sign "$keys/id_ed25519" --apply
pose action show "$id"
```

Check that the signature is re-verified from the journal, then commit the decision.

```bash
git add -A
git commit -m "Include inactive customers" -m "POSE-Spec: customer-export"
```

An agent can relay the same answer over MCP with `pose_action_resolve`, which
records only an answer the principal signed.

### Chapter 5 — The exit gate, review and close

```bash
pose close spec:customer-export --apply --reviewer agent:reviewer
```

Expect `R1 has no trace entry`. A successful test still needs an explicit
link to the requirement. Replace the sample trace section in the spec.

```markdown
### Requirement trace
- R1 [satisfied] test:TestCustomerExportWritesCSV
```

```bash
git add -A && git commit -m "Trace R1 to its test" -m "POSE-Spec: customer-export"
pose close spec:customer-export --apply --reviewer agent:reviewer
```

**Pause at exit 3.** Look for `closeout_plan.stopped` and
`closeout_plan.attest`. The reviewer checks the sealed evidence, supplies
their own identity and a conclusion per criterion, and runs the printed
attestation only if justified. Do not automate a favorable judgment.
If evidence is missing, [return to review](review-and-trust.md).

**Release v7.4.1** — after approval, resume the plan.

```bash
pose close spec:customer-export --resume
```

**Development only** — instead use the following in this lab. Review
records must enter history before closing. Use the separate, still-open
onboarding scope to avoid changing the reviewed patch. Outside the lab,
choose an authorized open batch or commit the records according to local
policy before resuming. Never borrow a closed spec's trailer.

```bash
pose close spec:customer-export --resume \
  --commit-records pose-onboarding
```

Expect `closeout_plan.result=closed spec:customer-export`. Check the file
for `status: done` and inspect the files named by the result.

```bash
pose lint-spec customer-export --strict
git status --short
```

Refresh the index after the lifecycle change, inspect the diff and commit
the transition and evidence together.

```bash
pose index
git status --short
git add -A
git commit -m "Close customer-export" -m "POSE-Spec: customer-export"
```

If a requirement turned out not to apply, you say that instead — `[waived:
<reason>]` or `[withdrawn: <reason>]`. What you cannot do is stay silent,
which is the option most processes leave open.

## See the first analytics

Recognized CLI/MCP activity is observed automatically and locally. The query
does not count itself:

```bash
pose usage --since-days 30
pose adoption-metrics --json
```

These are product usage and adoption signals. They do not infer deployment
outcomes. To measure delivery, ingest explicit deployment/incident events and
run `pose dora-metrics`; see [Analytics and delivery metrics](analytics.md).

## Keep it healthy

```bash
pose check --strict
pose validate --tolerant
pose followups --open
pose setup --no-input
```

Before changing an existing project, [review the upgrade plan](upgrade.md).

After completing the exercises leave the lab directory. Remove the disposable
checkout and temporary key pair. Keep real project keys under your team’s policy.
