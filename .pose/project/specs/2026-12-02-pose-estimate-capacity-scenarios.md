---
slug: pose-estimate-capacity-scenarios
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-estimate-throughput, pose-flow-policy-settings
remediates:
priority: 39
components: pose-mcp
task_type: feature
---

# Spec: Cenários de capacidade e pergunta inversa no pose estimate

## 1. Intent

### Goal

`pose estimate` simula o grafo de entrega com vagas por papel (implementadores, revisores), dependências e a política de fluxo, e responde à pergunta inversa ("que capacidade reduz o prazo em N%").

### Business value

O PO quer saber onde vale acrescentar capacidade. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Só depois de calibrada a previsão por ritmo; cenários com concorrência sem histórico são marcados como cenário, não previsão.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `--implementers` e `--reviewers` simulam o grafo restante com as rodadas modeladas.
- R2: `--reduce-by <N%>` busca a menor capacidade adicional que atinge a meta no mesmo percentil, ou diz que não há.
- R3: A saída aponta as atividades que mais frequentemente determinam a data.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
