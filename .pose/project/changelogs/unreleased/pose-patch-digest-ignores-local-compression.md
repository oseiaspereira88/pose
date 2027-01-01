---
spec: pose-patch-digest-ignores-local-compression
category: fixed
breaking: false
---

A project whose history holds binary files can be indexed on any machine.
Patch digests included the compressed content of binary files, whose bytes
depend on the compression library installed, so `pose index` could refuse on
one machine what another had published.

New digests use the rendering `show/4`, which identifies a binary file by its
Git object names. Published digests keep their rendering and identity. When a
published set changes a binary file and its digest is not reproduced,
`pose index`, `pose check` and `pose artifact-check` keep it and warn that it
is unverified. Any other divergence is still refused.

Upgrade every machine that publishes the index together: an earlier version
does not know `show/4` and gives new sets with binary files another identity.
