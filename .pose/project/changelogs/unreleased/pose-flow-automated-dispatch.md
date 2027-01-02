---
spec: pose-flow-automated-dispatch
category: added
breaking: false
---
`pose review batch dispatch` shows whether `flow.policy` asks for a review of the finished specs, and `--apply` opens, continues or validates again the batch. A batch whose base moved before any review is validated on the new base, and a repeated call resumes an interrupted run instead of starting another. `flow.dispatch_priority` lets an urgent spec trigger a batch.
