---
slug: pose-instance-relocation-journal
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 23
components: pose-mcp
task_type: feature
---

# Spec: Journal de realocação único da instância

## 1. Intent

### Goal

Um journal versionado registra cada artefato movido (caminho antigo, caminho novo, digest do conteúdo, operação, commit), e a verificação histórica resolve por ele qualquer caminho gravado num registro selado.

### Business value

Bundles e runs selados guardam caminhos que os digests cobrem; arquivamento de specs e migração de layout precisam movê-los sem reescrever os registros. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Um único journal para arquivamento e migração; append-only; entradas de ramos diferentes se reconciliam deterministicamente.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Toda realocação feita pelo motor grava uma entrada com identidade, caminho antigo e novo, digest e operação.
- R2: A verificação de um bundle, run ou atestação resolve um caminho antigo pelo journal quando o arquivo não está mais nele, e recusa quando o digest diverge.
- R3: Duas cópias do journal de ramos diferentes se combinam sem conflito quando tratam identidades diferentes, e conflitam quando divergem sobre a mesma.
- R4: O índice cobre o journal como insumo.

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
