# Specs and roadmaps

Parse and ParseRoadmap turn supplied text into lifecycle metadata and
milestones. BuildIndex sorts a private slice and marks conflicting slugs
with a negative position. Clone isolates mutable fields on reads.
ParseRequirementTrace binds tests and optional mutations to requirements.
ParseFollowupMeta and FollowupUnresolved interpret remaining work.

This package does no I/O. Adapters still confine paths, resolve split files,
limit discovery, audit captured inputs and authorize lifecycle changes.
See pose-specs-and-roadmaps-package and pose-spec-catalogue-indexed-by-identity.

Run `go test ./internal/specs` from the module root. TestCatalogueProjection
checks conflicts, incomplete headers and copy isolation. TestRoadmapGateProjection
checks milestone boundaries and multiline gates.
