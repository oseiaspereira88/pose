---
slug: pose-flow-automated-dispatch
status: in-progress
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
- modified: pose-mcp/internal/pose/flow_operations.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/evidence_migration_test.go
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
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R4
- O gatilho é conferido por `pose review batch dispatch`, e só `--apply` despacha. Um agendador ou serviço fica de fora: o mantenedor acumula specs à espera de revisão de propósito.

### Decision D2
- Basis: R1
- Só contam specs com toda tarefa concluída e todo requisito comprovado. Sai da conta uma spec com revisão em curso, ou já revisada e sem mudança desde então: o mesmo conteúdo não volta ao revisor.

### Decision D3
- Basis: R2
- Um lote que nenhum revisor viu é descartado e preparado de novo quando a base anda. Depois do primeiro despacho, o que começou é concluído e nada mais do lote é despachado; o resto é validado pelo despacho seguinte.

## 6. Validation

### Strategy

R1 confere cada gatilho com specs e datas fixas. R2, R3 e R4 rodam o lote real sobre uma instância Git sintética, com um revisor simulado que registra cada chamada: a base anda antes e depois do primeiro despacho, o processo para no preparo e no limite de uso, e o número de chamadas prova que nenhuma tentativa se repete. Nenhum revisor real é chamado.

### Execution log
- self-review: at=2027-01-02T12:45:18Z session=same passes=1 findings=3 fixed=3 stop=clean
- A prévia neste repositório levou 9 min: a leitura de todos os runs listava as evidências de novo a cada caminho migrado. Com uma listagem por leitura, leva 8 s. `TestTheKeyedMigrationMovesResumesAndKeepsTheApproval` conta as listagens.
- A autorrevisão corrigiu: o gatilho era lido depois do descarte do lote, e uma falha de leitura o perdia; a prévia dizia que um preparo ainda em curso tinha parado.
- Nenhum despacho real foi feito neste repositório, só a prévia.

### Requirement trace

- R1 [satisfied] test:TestDispatchTriggers
- R2 [satisfied] test:TestDispatchRevalidatesAMovedBase
- R3 [satisfied] test:TestDispatchResumesWithoutANewAttempt
- R4 [satisfied] test:TestDispatchPreviewChangesNothing

## 7. Final Report

### Delivered scope
`pose review batch dispatch` confere a política e mostra a ação; `--apply` abre, continua ou valida de novo o lote. `flow.dispatch_priority` liga o gatilho de spec prioritária, desligado por padrão.

### Residual risk
Nenhum revisor real foi usado: os testes simulam o revisor. Uma revisão que falhou fica no lote aberto para uma pessoa decidir. O comando não decide follow-ups nem roda `finish`. Abrir um lote exige a sessão que implementou as specs, porque os selos a nomeiam.
