# Delivery integrity

Reads what each spec declared, what its commits changed, and builds the graph
that compares the two.

Start at `Collector.Collect`. It reads the trailer log, resolves one change set
per spec and returns a `Collection`. `BuildIntegrity` turns a `GraphInput` into
the graph, its findings and its edges. `Collector.SpecChangeSets` answers for
one spec, as `pose artifact-check` asks.

| File | Holds |
| --- | --- |
| [changes.go](changes.go) | decoding of bounded Git output, `ClaimMatchesObserved` |
| [changeset.go](changeset.go), [history.go](history.go) | the change set and its resolution from commits |
| [patches.go](patches.go), [binary_sets.go](binary_sets.go) | the patch digest and its renderings |
| [published.go](published.go), [reuse_guard.go](reuse_guard.go), [digest_cache.go](digest_cache.go) | when a published or cached digest stands for a fresh read |
| [batched_reads.go](batched_reads.go), [revision_batch.go](revision_batch.go) | one Git child for many commits |
| [removals.go](removals.go), [relocations.go](relocations.go), [archivals.go](archivals.go) | later removals, moves and archived fragments |
| [integrity.go](integrity.go), [index_schema.go](index_schema.go) | the graph and its compact index encoding |
| [graph.go](graph.go) | `SelectPath`, the reverse lookup |

## What the caller supplies

A `Repository` is a root, its `Reads` and a `Host`. Without `Reads` Git runs
directly. An operation passes its own, so the bytes count against its read view.
`Host` answers what belongs to the instance: the artifact policy, the spec
catalogue, recorded change sets, the published index, the layout and the local
digest cache. `pose.DeliveryRepository` composes them.

The package starts Git children on raw history and writes only the local digest
cache, when the host gives it one. It authorizes no path and publishes no index.

Run `go test ./internal/delivery` from the module root. Tests in
`delivery_test` compose the package with the instance through `internal/pose`.
See pose-delivery-and-index-leave-the-cli.
