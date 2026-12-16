---
slug: pose-evidence-ledgers-keyed-by-scope
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision, pose-instance-layout-migrator
remediates:
priority: 17
components: pose-mcp
task_type: feature
---

# Spec: Evidências de revisão agrupadas por escopo e bundle

## 1. Intent

### Goal

Bundles, atestações, conclusões e runs ficam num caminho derivado do escopo e do bundle, e cada operação de escopo abre só os seus registros.

### Business value

Hoje cada operação de escopo abre as 1.782 atestações e os 1.890 bundles do pose-dist para achar os seus; no `check --strict` isso é ~um quarto da CPU (medido em 2026-12-02). O mantenedor aprovou a mudança com migração em 2026-12-02.

### Constraints

Os leitores aceitam os dois layouts durante a transição; registros selados não são reescritos; o registro de run separa o registro (consultado sempre) do transcript e dos eventos (consultados para verificar integridade).

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Os escritores gravam bundle, atestações, conclusões e runs sob `evidence/<kind>/<slug>/<bundle-id>/` (ou o caminho que a ADR fixar).
- R2: Uma leitura de escopo abre só os registros do escopo; uma leitura global continua cobrindo todos.
- R3: Registros no layout antigo continuam lidos e verificados até a migração.
- R4: A medição no pose-dist mostra o ganho no `check --strict` e numa rodada de revisão.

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
