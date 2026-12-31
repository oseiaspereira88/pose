# ADR: Modular engine mirror

## Status
Proposed

## Context
The single-package mirror required by pose-engine-package-stays-mirrorable cannot resolve internal imports after the Store refactoring. The Harness must build from its checkout without a sibling engine checkout.

## Decision
Keep the upstream module identity github.com/harne8/pose-mcp in a local module inside the Harness. Expose the pose package at that module's root. Copy the transitive production packages listed in mirror-packages.txt under their original internal paths. Pin the manifest and module metadata to the gitlink. Verify source bytes after the existing generated header and run upstream tests with all packages overlaid. The Harness selects this module through a relative replace.

## Consequences
Go enforces the same internal boundaries. Adding a dependency requires an explicit inventory update. The consumer must change its imports and use the domain readers and writers. Roll back the gitlink, mirror and consumer together. Flattening the engine would undo 14.12. Rewriting imports would break byte parity. Depending on a live sibling checkout would lose standalone builds.
