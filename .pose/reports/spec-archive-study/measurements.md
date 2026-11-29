# Medições exploratórias de 2026-11-17

Uma amostra por comando/cenário; timeout não é sucesso. CPU concorrente não controlada.
Process exit=0 em MCP não comprova sucesso do tool; consulte o resumo de resultados abaixo.

| Comando/cenário | Parede s | Limite s | Exit | Censurado |
|---|---:|---:|---:|---|
| build | 4.876 | 180 | 0 | não |
| build-info | 0.004 | 90 | 0 | não |
| baseline-specs | 0.032 | 90 | 0 | não |
| baseline-doctor | 1.015 | 90 | 0 | não |
| baseline-closeout | 20.109 | 90 | 0 | não |
| baseline-review | 17.493 | 90 | 0 | não |
| baseline-check | 90.265 | 90 | -15 | sim |
| baseline-index | 90.016 | 90 | -15 | sim |
| hidden-done-specs | 0.015 | 90 | 0 | não |
| hidden-done-doctor | 0.815 | 90 | 1 | não |
| hidden-done-closeout | 0.064 | 90 | 1 | não |
| hidden-done-review | 0.064 | 90 | 1 | não |
| hidden-done-check | 7.579 | 90 | 1 | não |
| hidden-done-index | 4.822 | 90 | 0 | não |
| baseline-mcp | 17.894 | 90 | 0 | não |
| hidden-done-mcp | 0.064 | 90 | 0 | não |
| harne8-baseline-doctor | 90.032 | 90 | -15 | sim |
| harne8-baseline-mcp | 53.761 | 90 | 0 | não |
| harne8-hidden-done-doctor | 90.004 | 90 | -15 | sim |
| harne8-hidden-done-mcp | 36.678 | 90 | 0 | não |

## MCP: resultado lógico

```json
{
  "baseline-mcp": {
    "rpc_error": null,
    "tool_error": false,
    "scope": "spec:pose-doctor-recommends-the-commit-graph",
    "terminal": true,
    "lifecycle_done": true,
    "blockers": [],
    "read_view_freshness": "current"
  },
  "hidden-done-mcp": {
    "rpc_error": null,
    "tool_error": true,
    "message": "pose: spec \"pose-doctor-recommends-the-commit-graph\" not found"
  },
  "harne8-baseline-mcp": {
    "rpc_error": null,
    "tool_error": false,
    "scope": "spec:harne8-follow-pose-dist-1d235ba",
    "terminal": false,
    "lifecycle_done": false,
    "blockers": [
      "lifecycle status is not done",
      "no passed structured validation evidence is attributed to the review scope"
    ],
    "read_view_freshness": "current"
  },
  "harne8-hidden-done-mcp": {
    "rpc_error": null,
    "tool_error": false,
    "scope": "spec:harne8-follow-pose-dist-1d235ba",
    "terminal": false,
    "lifecycle_done": false,
    "blockers": [
      "governance read view is unknown; closeout inputs were not proven stable",
      "lifecycle status is not done",
      "no passed structured validation evidence is attributed to the review scope"
    ],
    "read_view_freshness": "unknown"
  }
}
```

O move experimental mudou os resultados. Nenhuma diferença acima é um speedup qualificado.
