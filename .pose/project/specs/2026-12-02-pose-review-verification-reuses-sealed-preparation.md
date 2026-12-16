---
slug: pose-review-verification-reuses-sealed-preparation
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 43
components: pose-mcp
task_type: feature
---

# Spec: A verificação de revisão não reconstrói a preparação do bundle

## 1. Intent

### Goal

A verificação proporcional confere o bundle selado contra os insumos atuais sem refazer a preparação inteira do bundle.

### Business value

Reconstruir a preparação em cada escopo é ~17% da CPU do `check --strict`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Nenhum veredito muda: um insumo diferente do selado continua invalidando.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A verificação compara os digests dos insumos selados com os atuais sem montar um bundle novo.
- R2: Um insumo alterado continua produzindo o mesmo achado de antes.
- R3: A medição mostra o ganho no `check --strict`.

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
