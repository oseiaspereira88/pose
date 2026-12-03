---
slug: pose-batch-review-checks-out-the-batch-head
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-groups-share-a-session, pose-settings-and-deferred-gates-mode
remediates:
priority: 7
components: pose-mcp
task_type: feature
---

# Spec: Revisão em lote no HEAD do lote

## 1. Intent

### Goal

No modo adiado, as specs acumuladas podem ser revisadas como lote: cada bundle é selado com o checkout no HEAD do lote, onde está a validação única do lote, e o assunto da revisão é a mudança da spec na árvore final. Como revisar (lote ou por spec) e como formar os lotes são configurações.

### Business value

No lote de 2026-12-02, 24 dos 25 runs delegados foram recusados antes de o revisor começar: cada bundle apontava o checkout para a cabeça do próprio change set, um commit anterior à validação do lote, e a verificação não achava evidência atribuível ao escopo. O motor só move o checkout para o HEAD quando tudo entre os dois é registro derivado, o que nunca vale num lote. Decisão do mantenedor em 2026-12-02 (opção A).

### Constraints

Emenda a ADR da spec `pose-review-subject-includes-its-index` (checkout só sobre registros derivados): no lote, o checkout pode passar por commits de outras specs, que o brief lista. A independência e a procedência de cada run não mudam.

### Non-goals

Despacho automático das revisões (`pose-flow-automated-dispatch`).

## 2. Requirements

- R1: `pose review bundle --seal --batch` (e o fechamento em lote) grava o HEAD como checkout quando ele descende da cabeça do change set; as entradas do assunto são lidas nesse HEAD, e o brief lista os commits de outras specs entre a cabeça e o checkout.
- R2: A evidência da validação do lote, no HEAD, é atribuída a cada escopo do lote cujo material ela cobre.
- R3: `pose settings` registra `review.deferred_mode` (`batch`, `per-spec`, `auto`; padrão `auto`): em `auto`, o motor propõe o modo pelo tamanho e pela correlação do lote e o agente pede o aceite do usuário antes de despachar.
- R4: `pose settings` registra `review.batch_grouping` (`accumulation`, `auto`): em `accumulation`, o lote é o que acumulou até o teto; em `auto`, os grupos vêm de `pose review groups`, julgados pelo agente.
- R5: O lote de 2026-12-02 é revisado por esse caminho, e a medição de tempo e consumo é registrada (R5 de `pose-review-groups-share-a-session`).

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
