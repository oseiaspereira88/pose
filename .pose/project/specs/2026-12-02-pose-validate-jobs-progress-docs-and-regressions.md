---
slug: pose-validate-jobs-progress-docs-and-regressions
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 8
components: pose-mcp
task_type: feature
---

# Spec: Progresso ao vivo, documentação e regressões do `validate --jobs`

## 1. Intent

### Goal

O `pose validate` paralelo mostra o progresso dos checks em andamento, documenta o `--jobs` e ganha os testes de regressão pedidos na revisão.

### Business value

Com o paralelismo maior (`pose-machine-use-settings`), uma matriz com vários checks simultâneos fica opaca; o follow-up F3/F4 de `pose-validate-concurrent-steps` pede progresso, documentação e regressões.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-validate-concurrent-steps`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Em terminal, o validate mostra os checks em andamento e o tempo de cada; fora de terminal, nada muda.
- R2: A saída diz que `jobs` é um máximo, o que conta como executado quando um check é cancelado antes de começar, e o que `wall_seconds` cobre.
- R3: O site documenta `--jobs`.
- R4: Regressões cobrem cancelamento perto de slots e barreiras, limites de saída concorrente e a comparação com a saída serial.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

---

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
