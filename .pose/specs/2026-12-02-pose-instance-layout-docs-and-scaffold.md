---
slug: pose-instance-layout-docs-and-scaffold
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-migrator
remediates:
priority: 26
components: pose-mcp
task_type: doc-update
---

# Spec: Documentação e scaffold do layout novo

## 1. Intent

### Goal

Um `.pose/README.md` ensina os percursos comuns (retomar uma spec, verificar uma revisão, achar a evidência de uma entrega), e o manual, os templates, as skills e o scaffold usam o layout novo.

### Business value

Consumidores fora do motor (manuais, templates, scripts, CI, Action) ensinam caminhos de `.pose/`; sem atualizá-los, o layout novo quebra quem segue a documentação. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

O manual descreve as duas versões durante a transição.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `.pose/README.md` existe no scaffold e descreve cada família e três percursos comuns.
- R2: POSE.md (nas duas línguas), templates e skills não citam caminhos do layout antigo, salvo na seção de transição.
- R3: Uma instalação nova nasce com `layout_version: 2`.
- R4: O gate de documentação acusa caminho de `.pose/` inexistente.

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
