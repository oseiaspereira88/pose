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
