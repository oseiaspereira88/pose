---
spec: pose-next-work-queue
category: added
breaking: false
---

`pose next` and the MCP tools `pose_next` and `pose_next_claim` name the next
free implementation or review, or the next action of one spec or review, with
the command that runs it. The requirement trace says when an implementation is
finished, and the review records say what the review needs next. A claim
reserves the item for ten minutes in every worktree of the repository, so two
agents never get the same one.
