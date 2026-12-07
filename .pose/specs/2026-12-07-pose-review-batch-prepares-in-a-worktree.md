---
slug: pose-review-batch-prepares-in-a-worktree
status: draft
created_at: 2026-12-07
completed_at:
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-prepare
---

# Spec: O motor prepara o lote de revisão num worktree do próprio repositório

## 1. Intent

### Goal

`pose review batch prepare` monta um lote de revisão completo — validação única, índice, selagem dos escopos pendentes, grupos — num worktree do próprio repositório, registrado em `.pose/review-batches/<id>.json`, sem clone e sem passos deixados ao agente.

### Business value

ADR `engine-runs-the-review-batch`: o preparo vivia em scripts do agente líder; cada regra que eles aprenderam custou rodadas, e outro agente não as teria.

### Constraints

Nada do lote reescreve histórico publicado; o HEAD do lote e os bundles selados ficam sempre no histórico.

### Non-goals

Despachar revisões e fechar escopos (spec `pose-review-batch-runs-and-closes`).

## 2. Requirements

- R1: `pose review batch prepare` cria um worktree num branch de lote a partir do HEAD, roda a validação uma vez (`--json-out` nos resultados canônicos), indexa e commita na ordem que os portões de fechamento pedem, com o trailer do lote.
- R2: Sela todo escopo em andamento ainda a revisar; pula, dizendo por quê, o escopo já aprovado, fechado, ou retido por um run interrompido retomável no bundle atual.
- R3: Grava o lote em `.pose/review-batches/<id>.json`: HEAD do lote, worktree, bundles, grupos propostos e o estado de cada escopo; `pose review batch status` o lê.
- R4: Um preparo com um lote anterior ainda aberto recusa, até o lote ser terminado (`pose review batch finish`), que leva o branch do lote ao branch de origem por fast-forward ou merge, sem reescrever nada.
- R5: Um selo sem a execução implementadora recusa o preparo antes de qualquer revisão, como o script fazia.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-batch-prepares-in-a-worktree.md

### Delivery targets
- capability:review-batch-prepare module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [ ] Registro do lote e worktree (R1, R3)
- [ ] Selagem com pulos explicados (R2, R5)
- [ ] Lote aberto e finish (R4)

## 5. Decisions
- D1: Worktree em vez de clone (ADR, decisão 2).

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: Repositório temporário com specs em andamento, uma aprovada e uma com run interrompido: o preparo sela só as pendentes, explica os pulos e grava o lote; um segundo preparo recusa; o finish leva o branch sem reescrita. Medição num lote do pose-dist.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
