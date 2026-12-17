---
slug: pose-review-private-placement
status: draft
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
- created: .pose/project/adr/2026-12-17-review-private-access-and-placement.md
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- created: pose-mcp/internal/pose/review_private_placement_test.go
- modified: .gitignore

### Delivery targets
- capability:review-private-placement module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Definir permissões, propriedade, migração e compatibilidade em ADR
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

Compare instalação, atualização e retomada em duas worktrees. Exercite permissões e recusa de exposição em cada caminho de exportação. Execute `pose lint-spec pose-review-private-placement --strict --ready-check` e, na implementação, a validação estrita de pose-mcp.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
