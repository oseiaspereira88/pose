# Federation

Federation resolves references between projects, accepts the work a roadmap
or spec consumes from another project, and moves the authority over a spec
from one project to another. It is the only package that orders a write in
another project.

## Acceptance

ValidateGraph follows qualified dependencies and redirect costs using a
caller-provided resolver and a budget observer. Acceptance.Report walks the
edges of a coordinator: it checks the consumer's trust, the gitlink, the
revision and the source proof of every dependency, then the ownership of each
spec. SourceReader.Prove judges one scope of a source by its close, its review
and the evidence its delivery targets require. Finalize orders observations,
normalizes blockers and seals the manifest digest.

The adapter in internal/pose supplies what these read: roadmaps, resolution,
trust, Git revisions and the closeout of the source. Opening a project is its
decision, because the registry holds the authorization.

## Transfer

Transfers previews, applies and resumes a move. TransferRecords reads and
writes the plan, the phase records and the redirect under the layout of each
project. Transfer writes require an authorized, confined path from the
coordinator. WriteExclusive appends one record idempotently. WriteFile checks
the previous digest before staging and renaming a replacement. LockRoots and
LockSpecs order unique targets and unwind in reverse. GovernanceSource checks
bounded working files against committed blobs before returning any proof.

Two effects stay with their owners and run only when this package asks: the
lock a spec shares with start and close, and the action journal, which records
the requests a transfer invalidates.

## Checks

Run `go test ./internal/federation` from the module root.

- TestForeignProjectWrites follows, with types resolved, every function of the
  adapters that opens another project, and fails when one leads to a write it
  is not named for.
- TestFederationAdapterWrites and TestFederationHelperWrites check the
  transfer, xref and federation files on every platform.
- TestFederatedAcceptanceLeavesTheSourceUntouched, in internal/pose, compares
  the source byte by byte around its proof.

See pose-federation-package and pose-spec-transfer-completion-and-references.
