# Federation

ValidateGraph follows qualified dependencies and redirect costs using a
caller-provided resolver and a budget observer. Finalize orders observations,
normalizes blockers and seals the manifest digest. The caller supplies its
own dependency slice and rechecks revisions before finalizing.

Transfer writes require an authorized, confined path from the coordinator.
WriteExclusive appends one record idempotently. WriteFile checks the previous
digest before staging and renaming a replacement. The adapter retains lock
ordering, project admission, source verification and recovery orchestration.

See pose-federation-package and pose-spec-transfer-completion-and-references. Run
`go test ./internal/federation` from the module root. TestFederationAdapterWrites
checks direct OS writers in the transfer, xref and federation adapters.
