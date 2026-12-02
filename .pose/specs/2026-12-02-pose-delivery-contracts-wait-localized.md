---
slug: pose-delivery-contracts-wait-localized
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 44
components: pose-mcp
task_type: bugfix
---

# Spec: A espera de checkDeliveryContracts localizada e reduzida

## 1. Intent

### Goal

Os ~47 s de espera de `checkDeliveryContracts` (65 s de relógio para ~18 s de CPU) são localizados e reduzidos.

### Business value

É a segunda fase mais lenta do `check --strict`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Saída idêntica.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição localiza a espera (processos, E/S ou laço serial).
- R2: A fase cai, medida com `pose check --timings`.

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
