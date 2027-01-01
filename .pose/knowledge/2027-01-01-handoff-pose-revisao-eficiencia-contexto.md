---
type: handoff
slug: pose-revisao-eficiencia-contexto
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2027-01-01
last_reviewed_at: 2027-01-01
expires_at: 2027-04-01
source_refs:
  spec: "spec:pose-common-domain-and-cli-mcp-handoff"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose suggest knowledge"
    - "pose knowledge-check --strict"
    - "pose knowledge-housekeeping list-expired"
  external_sources: []
---

# Revisão independente do consumo de contexto no POSE

## Context

Depois da integração das frentes que afetam os fluxos de desenvolvimento,
a CLI e o MCP, reavalie se vale abrir uma frente de eficiência de contexto.
A spec de origem documenta a relação entre as interfaces na época do estudo.
A proposta de melhoria ainda aguarda decisão.

## Current state

O [prompt de revisão](reports/pose-context-efficiency/README.md) e o kit
histórico estão versionados juntos. A análise inicial usou a revisão
`17a1383278f3b24f1eef7d65036a2a33b39a6296`. O prazo de 90 dias permite
retomar o trabalho após as entregas em curso. Ao vencer, confira se o
estudo ainda se aplica antes de reutilizá-lo.

## Next checks

1. Abra apenas o prompt em uma sessão nova e confirme a revisão a avaliar.
2. Registre o diagnóstico independente antes de abrir o arquivo histórico.
3. Confira o SHA-256 indicado no prompt e siga as etapas de comparação e parecer.

## Risks

Uma sessão que já conhece as conclusões anteriores pode repetir suas
premissas. Registre qualquer exposição prévia. Evite confundir a revisão
que contém o material de apoio com a revisão em que as entregas ocorreram.

## Next owner

@pose-maintainers seleciona o revisor independente e decide o destino da
proposta após receber o parecer.
