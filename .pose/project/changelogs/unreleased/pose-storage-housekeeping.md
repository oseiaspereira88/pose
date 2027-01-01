---
spec: pose-storage-housekeeping
category: added
breaking: false
---

Automatic maintenance after a review batch stops at its time limit even when a
read blocks, and collects directories with many files, which the limit of 128
entries used to leave in place. `POSE_MAINTENANCE_TREE_ENTRIES` bounds the
files read. `pose doctor` shows the bytes released on disk, and
`pose storage cleanup` lists the reproducible caches and the leftovers under
TMPDIR.
