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

1. Leia o [prompt](reports/pose-context-efficiency/README.md) e os achados
   iniciais. Confira o SHA-256 do [kit histórico](reports/pose-context-efficiency/POSE-kit-integrado-v3.zip)
   e consulte as evidências desde o início.
2. Confirme o SHA das entregas e registre, antes de medir, como cada hipótese
   poderia ser refutada. Inclua casos novos e medições por método próprio.
3. Confronte as evidências, explique divergências e emita um parecer sobre a
   necessidade da frente, seu escopo e suas prioridades.

## Risks

O volume produzido por um comando pode diferir do contexto recebido pelo
modelo. Verifique o que cada agente leu desde a implementação inicial.
Questione a seleção dos casos anteriores e a própria proposta de agrupar
fluxos, CLI e MCP. Registre também resultados negativos ou inconclusivos.

## Next owner

@pose-maintainers seleciona o revisor independente e decide o destino da
proposta após receber o parecer.
