# Review commands

**Doc type:** Reference · **Applies to:** POSE development · [command index](cli.md)


## Verified review authority

For the daily procedure, use [Review and trust](review-and-trust.md). The
sections below retain CLI-specific flags and record formats.

Review independence and identity assurance are separate. With
`identity_assurance: verified`, a reviewer prefix is only a declaration: the
attestation must carry a trusted, signed authority claim bound to the sealed
bundle, project audience, reviewer principal and required executions. Human
claims need a separate authority grant. Legacy bundles remain auditable under
the assurance mode sealed when they were created.

### Guided setup

Use [Operate an instance](operate.md#inspect-before-adopting) for setup,
capability decisions and configuration-review requests. The command table at
the start of this reference lists the read-only inspection forms.

### Delegated review

`pose review brief <bundle-id|scope>` prepares a deterministic brief for a
review, adjudication or smoke run (`--kind review|adjudication|smoke`).
`pose delegate review|adjudicate|smoke <bundle-id|scope>` launches the agent
configured in `.pose/governance/policy/delegation.json` in a disposable worktree at the
sealed commit; `--dry-run` previews it and reserves nothing. Without
`--agent`, routing prefers an agent of the vendor opposite to the
implementation the bundle sealed, then falls back through
`routing.on_unavailable` (another model of the same vendor, a bounded wait for
a known usage-limit reset, the same model); `--agent <name>` bypasses it. Each
run records the routing decision and the independence it achieved, and
`pose delegate ls`, `resume`, `cancel` and `agents` follow the runs; `agents`
shows each agent as available, limited until a reset, missing or with a failed
probe. `pose review bundle <scope> --seal --lead <vendor>[/<model>]` declares
the implementation identity a seal records when the sealing session cannot be
detected. `pose review dispatch`, `resume` and `status` were removed;
`pose delegate` replaces them. The returned review remains subject to the
bundle's criteria, identity requirements and verification gates; dispatch
does not itself approve or close the spec.
A dispatch needs Git 2.31 or later, and a Git that never fetches a missing
object (`GIT_NO_LAZY_FETCH`: 2.44.1, 2.45.1, or 2.46 and later) whatever the
clone; each nested repository a bundle seals must be initialized in the
origin with its pin, tree and nested pins present locally, and is checked out
at that pin, never fetched — see "Sealed gitlinks in a dispatch" in
`POSE.md`.

`pose review groups [--json]` proposes groups of related in-progress scopes
and the command for each. A review group, `pose delegate review --group <name> <scope>...`, reviews
its members in order in one process. From the second member on, each round
continues the session of the member before it when the agent is the same and
that session can be resumed; otherwise it opens a new session and the run
says why. A continuation the agent refuses (it launched, exited non-zero, drafted
nothing and answered with a message), or whose provider says the continued
session itself expired or is unknown, is reviewed once more in a new
session, as a new attempt within the adapter's ceiling; the refused run
stays recorded and reported. A run that answered nothing, or whose events
hold any other provider error or a usage limit, is a failure and is not
retried.

In the [deferred workflow](review-and-trust.md#delivery-modes), `per-spec`
keeps each review at its own sealed commit. For a shared batch revision,
use the batch workflow or explicitly select the batch head for a dispatch.
`pose delegate review <scope> --batch-head` (or
`--group <name> --batch-head <scope>...`) makes the worktree at the
repository's HEAD instead of the sealed commit, when HEAD descends from it.
That is where the batch's one validation and index live, so each scope's
evidence is found there. The run records the commits of other specs in
between and the subject entries whose content differs, and the brief lists
them as data. A group pins one HEAD and checks every member against it before
any run starts. `review.deferred_mode` (`auto`, `batch`, `per-spec`) and
`review.batch_grouping` (`auto`, `accumulation`) choose how the waiting specs
are reviewed; `pose settings` shows the proposal, and under `auto` the agent
asks the person to accept it before dispatching. Groups hold at most
`review.batch_group_max_members` members (default 6), and when the run's
parallelism exceeds the number of groups, prepare splits the largest group,
each part recorded as `split to fit N workers` in the batch record and in
`pose review batch status`. Validate and seal every
member at the batch head first.

#### Development branch: dispatch snapshot integrity

**Unreleased, in progress as of 2026-10-20.** The following describes pending
snapshot hardening rather than the published v7.4.1 implementation.

Dispatch verifies the sealed inputs in both the selected origin and the
disposable worktree before starting. After the command exits, it checks the
worktree's HEAD, materialized content (including ignored files), current bundle
and adapter configuration again. An unavailable Git observation fails the run;
`assume-unchanged` and `skip-worktree` do not authorize hidden edits. An unrelated
documentation commit does not stale a bundle whose semantic inputs still match.

Keep adapter output outside the worktree, using `{output}` or stdout. Adapters
cannot authenticate a regeneration producer, so writing assessments, indexes,
results or review artifacts inside the worktree fails the run. A directory name
does not grant permission. Disk comparison reads at most 100,000 entries and
256 MiB; exceeding either limit fails with an unavailable snapshot diagnostic.
Retry after resolving the reported cause; every attempt rechecks preconditions.

A completed run records observations at completion. It grants no current
fulfillment or attestation authority and does not isolate an adapter from the
host filesystem. If the origin becomes stale during execution, its transcript
is retained as a stale historical run and cannot fulfill the current review.

### Signed action answers

A project can verify who answered an action request without any external
service. Each principal registers the SSH public keys it signs with:

```bash
pose identity add --key ~/.ssh/id_ed25519_sk.pub --role maintainer --apply
pose identity list
pose identity remove human:ada --fingerprint SHA256:... --apply
```

With no principal, `identity add` suggests `human:<name>` from the git
identity; the name is only a name — the registered key is the proof. Keys live
in `.pose/governance/policy/actions.json` under `keys`; only `ssh-ed25519` and
`sk-ssh-ed25519@openssh.com` are accepted, and a key belongs to one principal.
`pose action resolve … --sign <private key>` signs the answer with the user's
own `ssh-keygen -Y sign` (namespace `pose-action-answer`; POSE never reads the
key), and `--signature <file>` attaches a signature made elsewhere over the
bytes `pose action statement <act-id> --actor <p> --answer <a> --idempotency-key <k>`
prints. The statement binds project, request id and digest, actor, answer and
idempotency key. POSE verifies the SSHSIG natively, records the statement,
signature and key in the journal, and `pose action show` verifies it again.
Under `identity_assurance: verified`, an answer needs such a signature or a
trusted issuer's claim (Harne8 is one such issuer); a security key also records
whether it was touched, and `require_presence` refuses a human answer without
it. `pose doctor` reports human role holders that cannot prove an answer.

### Native attestation issuers

A project with POSE alone can sign review attestations. An issuer is an
Ed25519 key that lives outside the project, under `$POSE_ISSUER_HOME` or the
user config directory (`pose/issuers`), readable only by its owner; POSE never
prints it.

```bash
pose issuer init maintainer
pose issuer pin maintainer --attestations --apply
pose adopt signed-attestations --apply
pose review attest spec:my-spec --reviewer agent:reviewer-a --decision approved \
  --evidence unit:pkg --sign maintainer \
  --authority --review-execution review-2 \
  --implementation-principal agent:impl --implementation-execution impl-1 --apply
```

Grant `--human-authority` only to an issuer protected for that role; an account-local
key readable by agents is not proof of a person's confirmation.

`pin` adds `<name>#sha256:<public-key-digest>` to `trusted_attestation_issuers`
and, with `--human-authority`, to `human_authority_issuers`, keeping every pin
already there; it sets `authority_audience` and `authority_project` only when
they are empty. Native and external issuers coexist: a developer working with
the repository and POSE signs natively, one also using Harne8 signs through its
Conductor, and either pinned issuer's envelope counts. An envelope from an
unpinned key is refused. `--sign` produces the same envelope an external issuer
does and records it through the same verification; `--authority` adds the
reviewer authority claim that `verified-identity` reads. `pin name:<base64
public key>` trusts an issuer whose key is on another machine, and `pose issuer
rotate <name> --apply` replaces a key and pins the new one beside the old, so
attestations signed before the rotation keep verifying until the old pin is
removed. `pose issuer list` shows the pinned issuers and the keys on this
machine.

A project with history adopts signed attestations through the same command.
Signing stays required for every bundle, old ones included, so `pose adopt
signed-attestations` also seals the attestations recorded without a signature
into a ledger under `.pose/evidence/review-ledgers/`, signed by the local issuer pinned
for attestations (`--issuer <name>` when there are several). The ledger names
each attestation by its full content digest: those, unchanged, keep counting;
one recorded or changed afterwards does not, and no ledger can be sealed once
signing is required. The preview shows how many attestations will be sealed
and by which issuer.

### Retrospective ABM replay

`pose stats replay --json` scans local historical attestations and the newest sealed subject of each spec without writing project artifacts. It compares frozen contracts with hypothetical explicit judgment and structural causality invariants. Counts retain invalid inputs, unknown structural coverage, unbaselined nodes and denominators. Use `--limit N` (1–20000) to bound work; incomplete reports cannot support an exhaustive adoption claim. A counterfactual does not revoke historical approvals, record a baseline or prove reviewer utility. Experimental judgments remain opt-in.
