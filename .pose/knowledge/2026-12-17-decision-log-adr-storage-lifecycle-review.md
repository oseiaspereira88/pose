---
type: decision-log
slug: adr-storage-lifecycle-review
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-17
last_reviewed_at: 2026-12-17
expires_at: 2027-03-17
source_refs:
  spec: "spec:pose-storage-lifecycle-decision"
  commands: ["pose storage status --json", "pose index --verify"]
  external_sources: []
---

# Decision log: revisão das garantias de armazenamento

## Context

O contrato base adotado em 17/12/2026 preserva as obrigações dos leitores atuais. O prazo de 90 dias deste lembrete permite rever uma coorte completa da medição de 30 a 89 dias.

## Current state

A ação de R4 registra a aprovação do contrato base. Os três assuntos pendentes devem ter decisões próprias e permanecer desligados até lá.

## Next checks

Antes de sugerir substituição, expiração ou adoção de perfil, conferir o custo total com duas representações, testar a restauração em clone isolado e comparar a auditoria de cada recusa e aprovação com os originais.

## Risks

Divergências de veredito, perda de uma recusa, cobertura parcial ou exigência de credenciais inesperadas bloqueiam a ativação da capacidade afetada. A validade deste lembrete não altera a custódia de nenhum registro.

## Next owner

@pose-maintainers reavalia na primeira proposta de ativação ou no vencimento do lembrete.

## References

- [Contrato base](../project/adr/2026-12-17-storage-lifecycle-and-historical-verification.md)
- [Protocolo de medição](reports/pose-storage-retention/2026-12-17/scale.md)
