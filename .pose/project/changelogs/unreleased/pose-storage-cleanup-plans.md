---
spec: pose-storage-cleanup-plans
category: added
breaking: false
---

`pose storage cleanup` plans every expired note, stale report, finished
checkpoint and investigation in one preview, with the reason for each. With the
digest of that preview it archives and removes in one batch, and stops at the
first item it cannot confirm. Only archived reports older than 365 days that
the current commit still holds are removed. A coverage gap bound to one scope
no longer blocks unrelated documents.
