# ADR: Patch digests name binary content by its blobs, and an unreproducible binary set stands with a warning

## Status
Proposed — 2026-12-31. The treatment of published sets (decision 3) was
decided by the maintainer in conversation. To be implemented by the spec
`pose-patch-digest-ignores-local-compression`.
Amends decision 5 of `2026-12-06-patch-rendering-full-index` for the case
below.

## Context

`show/3` renders patches with `git show --binary`, which writes the compressed
content of a binary file. The compression level is pinned; the library that
compresses is not. On 2026-12-31 a full clone in a Linux container could not
index this repository: the only published `show/3` set whose commits touch a
binary did not reproduce its digest, and the refusal stopped the whole command.
The published digest reproduces
with zlib-ng 2.2.5 and 2.3.3, and not with zlib-ng 2.1.5 or classic zlib.

## Decision

1. **A new rendering, `show/4`,** drops `--binary` and keeps `--full-index`.
   A binary change is identified by the full names of its two blobs.
2. **Published digests keep their rendering and identity.** Nothing is
   migrated.
3. **A `show/3` set that touches a binary and does not reproduce stands with a
   warning.** Its digest and identity are kept and reported as unverified, also
   with `--quiet`. This holds only when the ordered commits and the endpoints
   match the history and at least one of those commits changes a binary.
4. **Every other `show/3` divergence is still refused.**

## Consequences

- A project whose history has binaries can be indexed on another machine.
- The engine accepts, without verifying it, a digest it refuses today. The
  commit names still fix the content; the recorded digest is what goes
  unchecked.
- The text of a diff still depends on the installed Git.

## Alternatives considered

- **Keep refusing:** the project can then be indexed only where the digest was
  published.
- **Pin another compression option:** Git has none that selects the library.
- **Render the published set again under `show/4`:** gives it a new identity,
  which sealed bundles and closed specs cite.
