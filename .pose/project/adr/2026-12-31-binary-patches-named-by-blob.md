# ADR: Patch digests name binary content by its blobs, and an unreproducible binary set stands with a warning

## Status
Proposed — 2026-12-31. The treatment of published sets (decision 3) was
decided by the maintainer in conversation. Implemented by the spec
`pose-patch-digest-ignores-local-compression`.
Amends decisions 1 and 5 of `2026-12-06-patch-rendering-full-index` for the case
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
   A file is binary by its content, as Git judges it without attributes: a NUL
   in the first 8000 bytes of a blob the patch names. An attribute outside the
   commit therefore never turns a set of text into an exception.
4. **Every other divergence is still refused,** `show/4` ones included.
5. **An unverified set is never marked as read under a safe guard**
   (`diff_origin`), so every later run compares it and warns again.

## Consequences

- A project whose history has binaries can be indexed on another machine.
- The engine accepts, without verifying it, a digest it refuses today. The
  commit names still fix the content; the recorded digest is what goes
  unchecked.
- A patch of text alone has the same bytes in `show/3` and `show/4`: a
  published set of text is verified by the ordinary read, and an earlier
  engine derives the same digest and identity for it.
- An earlier engine does not know `show/4` and computes the set again under
  `show/3`, without a message. For a set that changes a binary this gives a new
  identity; upgrade every machine that publishes the index together.
- Text that a committed attribute marks as binary (`-diff`, `binary`) is also
  compressed in `show/3`. Such a published set is still refused where it does
  not reproduce; `show/4` does not have the problem.
- The text of a diff still depends on the installed Git.

## Alternatives considered

- **Keep refusing:** the project can then be indexed only where the digest was
  published.
- **Pin another compression option:** Git has none that selects the library.
- **Render the published set again under `show/4`:** gives it a new identity,
  which sealed bundles and closed specs cite.
