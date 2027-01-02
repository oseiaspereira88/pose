---
spec: pose-mcp-server-thin-adapter
category: fixed
breaking: false
---
`pose_delivery_integrity` returns an empty list, not `null`, for the edges of an index that has none, as `pose surface-check --json` does.
