---
slug: pose-next-work-queue
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-flow-policy-settings
remediates:
priority: 8
components: pose-mcp
task_type: feature
---

# Spec: Próximo trabalho livre e próxima ação, para implementação e revisão

## 1. Intent

### Goal

Uma porta única responde, para agentes e pessoas, qual a próxima spec livre para implementar, qual a próxima revisão livre para puxar, e qual a próxima ação pendente de uma implementação ou de uma revisão dadas, reservando o item de forma atômica para que dois agentes não peguem o mesmo.

### Business value

Com o modo adiado, as pendências de implementação e as de revisão passam a ser filas distintas, e vários agentes trabalham em paralelo (`work.max_parallel_specs`). Hoje a pergunta "o que puxo agora" exige cruzar `pose specs`, `pose specs parallel-plan`, `pose state attention`, a trava de start e o ledger de tentativas de revisão, e nada impede dois agentes de escolher o mesmo item antes de reservá-lo. Pedido do mantenedor em 2026-12-02.

### Constraints

Reaproveita o que já existe: a trava atômica de `pose start` (reserva de implementação), a reserva de tentativa do ledger de revisões (reserva de revisão), a projeção de obrigações (`pose state attention`), o plano de fechamento (`pose close` em prévia) e `pose review groups`. A fila respeita `flow.policy` e `review.deferred_mode`.

### Non-goals

Despachar sozinho (`pose-flow-automated-dispatch`).

## 2. Requirements

- R1: `pose next implementation [--claim] [--agent <id>]` devolve a próxima spec livre para implementar: rascunho pronto para start ou spec em andamento sem dono, com dependências satisfeitas, em ordem de prioridade; `--claim` faz o start atômico em nome do agente.
- R2: `pose next review [--claim] [--agent <id>]` devolve a próxima revisão livre: spec em andamento com implementação concluída e sem tentativa de revisão viva, ou o próximo grupo de revisão no modo em lote; `--claim` reserva a tentativa (ou o grupo) em nome do agente.
- R3: `pose next spec:<slug>` devolve a próxima ação pendente da implementação (completar a spec, iniciar, implementar, validar, escrever o relatório, selar, pedir revisão, fechar), com o comando que a executa.
- R4: `pose next review:<escopo>` devolve a próxima ação pendente da revisão (selar, despachar, concluir, corrigir os achados da rodada, fechar), com o comando.
- R5: Dois agentes que pedem `--claim` ao mesmo tempo nunca recebem o mesmo item; uma reserva abandonada expira pelas regras que a trava de start e o ledger já têm.
- R6: Saída `--json` estável e a mesma resposta pela ferramenta MCP correspondente.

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
