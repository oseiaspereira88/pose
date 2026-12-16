---
slug: pose-estimate-throughput
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-spec-phase-events
remediates:
priority: 21
components: pose-mcp
task_type: feature
---

# Spec: Previsão de prazo por ritmo, com rodadas de revisão modeladas

## 1. Intent

### Goal

`pose estimate <escopo>` dá P50 e P85 para implementação pronta e para entrega aceita, por Monte Carlo sobre o ritmo histórico, modelando o número de rodadas de revisão pela distribuição medida do projeto.

### Business value

No pose-dist, o número de rodadas (1 a 26 por escopo) move a data mais que o tamanho da spec. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Mostra amostra, cobertura e o que mudou desde a previsão anterior; uma spec sem histórico comparável usa a distribuição do projeto e é sinalizada. Simulação por grafo e pergunta inversa ficam fora.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose estimate` aceita projeto, roadmap e milestone, e usa o trabalho comprometido e suas dependências como recorte padrão.
- R2: O resultado traz P50 e P85 para os dois marcos, a data de referência, o tamanho da amostra e a cobertura.
- R3: Uma calibração retroativa recria previsões passadas e compara os percentis com as entregas observadas.
- R4: A saída diz o que mudou desde a previsão anterior por escopo, ritmo ou rodadas.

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
