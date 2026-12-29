# Repository map

IndexedModulesFromInventory consumes a sorted module discovery inventory and
returns the ordered modules for repo-map.json. Callers own discovery limits,
metadata reads and generation publication. This projection does no I/O.
See pose-delivery-and-index-leave-the-cli.

Run `go test ./internal/index` from the module root. TestModuleInventoryProjection
covers manifest precedence, Android detection and Dockerfile placement.

SpecGraph builds the spec nodes and ordered dependency edges from catalog
inputs. It rejects duplicate slugs. Resolution slices are shared with the
caller until the publication source check completes. The caller supplies
the authorized project identity and retains responsibility for locking,
binding inputs and publishing the generation.

RepositoryMap merges per-module metadata with defaults and partitions apps,
services and packages. Encode builds seven newline-terminated outputs in
memory. Delivery supplies its own compact encoder through IndexJSON.

Call PublishCaptured inside the project write guard. Capture must complete
the final read audit before returning. Publication receives the resulting
bytes and input bindings together, only if project roots and references
are still covered by the preflight. A PublishError can include a committed
receipt. Check that receipt before retrying.

Collector snapshots spec resolutions and roadmap acceptance in source order
after sorting by slug. Its projection and source records come from one pass.
The adapter resolves authorized roots and checks revision requirements.

Reader opens the descriptor before and after reading a generation. It uses
a legacy file only when its digest matches the missing generation file.
Publisher.PublishLocked runs under the caller's generation lock, verifies
written files and reused projections, rechecks inputs and conditionally
commits the descriptor. Prune does not remove live or recent generations.
A cleanup error does not invalidate an already committed receipt.
