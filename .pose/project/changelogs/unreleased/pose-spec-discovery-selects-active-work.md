---
spec: pose-spec-discovery-selects-active-work
category: changed
breaking: true
---

`pose specs` now shows active work, including blocked specs. Update scripts that need the complete array to use `pose specs --visibility all --json`. Use `--visibility historical` for closed work and `--envelope` for coverage and counts. The MCP tool retains its complete listing unless the caller negotiates `spec-discovery/v2`.
