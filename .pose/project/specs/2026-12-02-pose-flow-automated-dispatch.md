---
slug: pose-flow-automated-dispatch
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-flow-policy-settings, pose-parallel-spec-execution
remediates:
priority: 40
components: pose-mcp
task_type: feature
delivers: surface:flow-automated-dispatch
surface: standard
---

# Spec: Despacho automático de revisão pela política de fluxo

## 1. Intent

### Goal

Na política em lote ou contínua, o motor despacha a revisão quando o gatilho da política dispara (quantidade, idade ou spec prioritária), em worktrees isolados, com revalidação de evidência após mudança de base.

### Business value

O despacho manual é o próximo gargalo depois do custo dos gates. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Só depois de qualificados o isolamento de worktrees e a revalidação de evidência; recuperação sem duplicar tentativas. Uma revisão despachada usa a versão mais recente do brief (`review-brief/18` ou posterior, spec pose-review-brief-18-names-the-refusal-cause); uma mudança de texto que este despacho precise entra numa versão nova, nunca numa já publicada.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O gatilho da política despacha a revisão do lote ou da fila.
- R2: Uma mudança de base invalida a evidência e pede revalidação antes do despacho.
- R3: Uma interrupção retoma sem duplicar tentativas.
- R4: O despacho só acontece por um comando explícito com `--apply`; sem ele, o comando mostra o gatilho e a ação sem mudar nada (decisão do mantenedor, 2027-01-02).

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-flow-automated-dispatch.json
- created: pose-mcp/internal/pose/flow_dispatch.go
- created: pose-mcp/internal/pose/flow_dispatch_test.go
- created: pose-mcp/internal/cli/review_batch_dispatch.go
- created: pose-mcp/internal/cli/review_batch_dispatch_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/settings/flow.go
- modified: pose-mcp/internal/settings/registry.go
- modified: docs-site/docs/cli.md
- modified: docs-site/docs/settings.md
- modified: docs-site/docs/settings-inventory.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/project/changelogs/unreleased/pose-flow-automated-dispatch.md

### Delivery targets
- surface:flow-automated-dispatch module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 confere cada gatilho com specs e datas fixas. R2, R3 e R4 rodam o lote real sobre uma instância Git sintética, com um revisor simulado que registra cada chamada: a base anda antes e depois do primeiro despacho, o processo para no preparo e no limite de uso, e o número de chamadas prova que nenhuma tentativa se repete. Nenhum revisor real é chamado.

### Execution log

### Requirement trace

- R1 [pending] test:TestDispatchTriggers
- R2 [pending] test:TestDispatchRevalidatesAMovedBase
- R3 [pending] test:TestDispatchResumesWithoutANewAttempt
- R4 [pending] test:TestDispatchPreviewChangesNothing

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
