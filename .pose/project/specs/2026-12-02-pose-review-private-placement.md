---
slug: pose-review-private-placement
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 27
components: pose-mcp
task_type: adr
delivers: capability:review-private-placement
---

# Spec: Destino e sigilo de review-private no layout novo

## 1. Intent

### Goal

Uma decisão registrada fixa onde `review-private` fica no layout novo e com que regra de acesso e versionamento.

### Business value

São 209 arquivos de dados privados de revisão que o briefing de layout deixou como decisão aberta; movê-los para `evidence/` sem regra de sigilo exporia conteúdo. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Decisão antes de mover; nenhum dado privado vai para um caminho versionado sem a regra.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A ADR compara manter em `evidence/` com regra de acesso e mover para uma família fora do Git.
- R2: A regra escolhida é verificada por um teste (nada privado num caminho versionado quando a regra diz fora).
- R3: O mapa de migração usa a decisão.

- R4: Excluir sessões, credenciais, logs privados e locks do Git, de pacotes exportáveis, de relatórios públicos e do inventário nominal. Publicar somente contagens permitidas. Proteger sessão ativa, retomável ou de dono desconhecido.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Testar diretório já existente, clone sem material privado, permissões incorretas, troca por symlink e processo concorrente. Confirmar ausência dos bytes em logs, pacotes e git ls-files.

### Artifacts
- created: .pose/execution/starts/pose-review-private-placement.json
- created: .pose/project/adr/2026-12-17-review-private-access-and-placement.md
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- created: pose-mcp/internal/pose/review_private_placement_test.go
- modified: .gitignore
- created: .gitattributes
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/delegation_active.go
- created: pose-mcp/internal/pose/review_private_placement.go
- modified: .pose/governance/validation-matrix.json
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:review-private-placement module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Definir permissões, propriedade, migração e compatibilidade em ADR
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

Compare instalação, atualização e retomada em duas worktrees. Exercite permissões e recusa de exposição em cada caminho de exportação. Execute `pose lint-spec pose-review-private-placement --strict --ready-check` e, na implementação, a validação estrita de pose-mcp.

### Requirement trace

- R1 [satisfied] commit:191e860a3
- R2 [satisfied] test:TestReviewPrivatePlacementAccess
- R3 [satisfied] test:TestReviewPrivatePlacement
- R4 [satisfied] test:TestReviewPrivatePlacementConcurrent

## 7. Final Report

### Delivered scope
Decisão aceita em 18/12. A raiz privada nasce restrita e com regra local de exclusão. A retomada verifica o arquivo pelo descritor e recusa material inseguro ou rastreado. A migração preserva as duas raízes. Testes em Git temporário cobrem outra árvore de trabalho, inclusão forçada, exportação, relatório, troca de diretório, links e concorrência. Revisão independente e encerramento pendentes.

### Execution log

2026-12-27 — 191e860a3 e ADR aceita em 2026-12-17. Três testes de localização, acesso e concorrência aprovados também com detector de corridas.
