---
slug: pose-storage-evidence-expiry
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-historical-verdicts, pose-storage-cleanup-plans, pose-storage-pack-adoption
priority: 15
components: pose-mcp
task_type: feature
delivers: capability:storage-evidence-expiry
surface: standard
---

# Spec: Decisão e qualificação de expiração de provas detalhadas

## 1. Intent

### Goal
Qualificar em laboratório se um contrato prospectivo permite expirar originais sem enganar os leitores sobre as capacidades restantes.

### Business value
Excluir um transcript recusado hoje invalida history-check. Mudar esse comportamento é uma decisão de produto e confiança distinta da compactação.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não converter runs anteriores, desligar a checagem de violações nem expirar dados em produção nesta spec.

## 2. Requirements

- R1: Exigir ADR específica que registre aceitação ou rejeição da perda de auditoria detalhada, critérios de adoção, autoridades, consumidores e política de rollback. Se rejeitada, demonstrar bloqueio permanente e documentar o resultado.
- R2: Só para contratos futuros explicitamente aceitos antes da gravação, simular retirada com fechamento consolidado e verificado, prazo vencido, cobertura integral, nenhuma obrigação sobre originais e confirmação específica. Preservar rejeições, quotas e proveniência.
- R3: Vincular cada remoção a compromisso prévio, autorização e recibo verificável por objeto. Distinguir falta acidental, corrupção, expiração autorizada e indisponibilidade. Uma exceção não pode cobrir outras exclusões no mesmo commit.
- R4: Provar período de reversão antes do descarte final e recusar expiração de objeto compartilhado ainda necessário. Após o ponto irreversível não prometer restauração. Informar explicitamente que cópias e blobs no Git podem permanecer.
- R5: Se houver aceite, condicionar qualquer habilitação real a qualificação de leitores e escritores, testes de migração e nova autorização de implantação. Audit e contratos legados continuam protegidos.

- R6: Se a decisão for favorável, entregar o caminho de execução inativo por padrão, com autorização separada por objeto, retenção de recibos, confirmação após quarentena e parada imediata. Com veto, entregar teste de recusa e omitir o executor da composição. Documentar os dois resultados no guia de adoção.

## 3. Technical Plan

### Affected areas
Ensaiar em repositórios sintéticos o contrato prospectivo e a recusa de versões incompatíveis. A prova da decisão e o recibo de expiração ficam separados. Reservar namespace novo sem alterar os TTLs dos contratos legados.

### Artifacts
- created: .pose/project/adr/2026-12-17-prospective-evidence-expiry.md
- created: pose-mcp/internal/pose/storage_expiry.go
- created: pose-mcp/internal/pose/storage_expiry_test.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/cli/historycheck.go

### Delivery targets
- capability:storage-evidence-expiry module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Documentar alternativas e obter decisão explícita.
- [ ] Provar recusa e executar o ensaio isolado quando permitido.
- [ ] Registrar garantias perdidas e critério de veto.

## 5. Decisions

Uma decisão negativa é uma saída válida da avaliação. A entrega principal funciona com expiração de provas desativada.

## 6. Validation

### Strategy
Remover o mesmo transcript em três cenários, um legado, um candidato sem consentimento e um sintético autorizado. Só o terceiro pode demonstrar decisão válida com auditoria indisponível. Testar expiração parcial e revogação posterior.

### Deterministic checks
Execute `pose lint-spec pose-storage-evidence-expiry --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
