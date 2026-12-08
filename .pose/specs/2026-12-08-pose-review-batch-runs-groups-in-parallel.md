---
slug: pose-review-batch-runs-groups-in-parallel
status: draft
created_at: 2026-12-08
completed_at:
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-parallel-groups
---

# Spec: O lote de revisão pode revisar grupos em paralelo, por configuração

## 1. Intent

### Goal

`pose review batch run` revisa até N grupos ao mesmo tempo, com N vindo de uma configuração do projeto (`pose settings`). O padrão continua sendo um grupo por vez.

### Business value

Os scripts que o motor substituiu revisavam três grupos simultâneos: um lote de 40 specs terminava em uma fração do tempo. Quem tem cota folgada no agente revisor quer esse adiantamento; quem tem uma licença básica quer a sequência, porque grupos simultâneos esgotam a cota mais cedo e param juntos no limite.

### Constraints

O padrão (1) mantém o comportamento atual. As conclusões, os commits de registros e os closes continuam em série, na ordem dos grupos: só o despacho dos agentes é paralelo. Um limite de uso em qualquer grupo impede que outro grupo comece; os que já rodam terminam ou param no limite deles. O paralelismo não muda o brief: cada grupo renderiza a mesma versão que renderizaria em série (a partir de `review-brief/18`, spec pose-review-brief-18-names-the-refusal-cause).

### Non-goals

Paralelizar membros dentro de um grupo (um grupo é uma sessão do agente). Escolher N automaticamente pela cota do agente.

## 2. Requirements

- R1: Uma configuração `review.batch_parallel_groups` (inteiro ≥ 1, padrão 1) é registrada em `pose settings`; `pose review batch run --parallel <n>` a sobrepõe numa execução, sem passar do teto que a configuração declara.
- R2: Com N > 1, o run despacha até N grupos pendentes ao mesmo tempo; cada grupo que termina libera a vaga para o próximo.
- R3: Conclusões, commits sob o trailer do lote, closes e a gravação do registro do lote acontecem em série, um grupo por vez, depois que o despacho do grupo termina; o registro do lote nunca é gravado por dois grupos ao mesmo tempo.
- R4: Um grupo que para no limite de uso impede que novos grupos comecem; o run espera os grupos em andamento, assenta o que concluíram e para com o horário de liberação.
- R5: `pose review batch status` mostra os grupos em andamento e o paralelismo em uso.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-batch-runs-groups-in-parallel.md

### Delivery targets
- capability:review-batch-parallel-groups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [ ] Configuração e flag (R1)
- [ ] Despacho paralelo com assentamento em série (R2, R3)
- [ ] Parada no limite (R4)
- [ ] Status (R5)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`; os scripts anteriores provaram que despachos simultâneos no mesmo clone são suportados pelo motor (rodadas 4 a 13).
- D2: O teto vem da configuração, como `work.max_parallel_specs`: a flag não passa dele, para que um projeto com cota curta não seja esgotado por engano.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: lote de fixture com três grupos e agente que registra os instantes de início e fim; com N = 2 dois grupos se sobrepõem e o terceiro só começa depois que um termina; com N = 1 nenhum se sobrepõe; um limite no primeiro grupo impede o terceiro de começar.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
