---
slug: pose-instance-cache-family
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-path-resolver
remediates:
priority: 25
components: pose-mcp
task_type: feature
---

# Spec: Família cache/ fora do Git

## 1. Intent

### Goal

Gerações de índice, projeções regeneráveis, resultados de validação não canônicos, memos do runtime e o veredito reaproveitado ficam em `.pose/cache/`, ignorado pelo Git, e as entradas editáveis de `indexes/` vão para `governance/`.

### Business value

Hoje `indexes/` mistura entradas do operador com projeções regeneráveis (45 MiB só em `generations/`), e regenerar o diretório apaga configuração. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nada em `cache/` é autoridade: apagar a família inteira só custa recomputar.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O scaffold e o `pose update` declaram `.pose/cache/` no `.gitignore` da instância.
- R2: `validation-matrix.json`, `module-metadata.json` e `extensions.lock.json` são lidos de `governance/` no layout novo, e o conjunto publicado do índice de `index/` (ADR `instance-layout-by-purpose`).
- R3: Apagar `.pose/cache/` e rodar `pose index` e `pose check` dá o mesmo resultado.
- R4: Resultados de validação citados por selos (`results_path`) continuam versionados em `delivery/`.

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
