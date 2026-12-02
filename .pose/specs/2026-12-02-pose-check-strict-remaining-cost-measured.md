---
slug: pose-check-strict-remaining-cost-measured
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 5
components: pose-mcp
task_type: feature
---

# Spec: O custo restante do `check --strict` medido e reduzido

## 1. Intent

### Goal

O tempo que sobra no `pose check --strict` é medido por fase (descoberta de fragments arquivados, hashing do subject, demais) e as maiores fases são reduzidas sem cache de autorização.

### Business value

O `check --strict` caiu de 635 s para cerca de 17 s, mas roda em toda rodada e em todo hook; o resto nunca foi medido por fase (follow-up de `pose-governance-operation-performance`).

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-governance-operation-performance`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose check --strict --timings` (ou equivalente) informa o tempo por fase.
- R2: As duas fases mais caras são reduzidas com a saída idêntica.
- R3: Nenhuma decisão de autorização passa a ser cacheada.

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
