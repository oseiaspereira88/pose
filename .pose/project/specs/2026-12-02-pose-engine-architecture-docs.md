---
slug: pose-engine-architecture-docs
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 29
components: pose-mcp
task_type: doc-update
---

# Spec: Documentação navegável da arquitetura do motor

## 1. Intent

### Goal

Um `ARCHITECTURE.md` no `pose-mcp` descreve o mapa de capacidades, a regra de dependências e os fluxos principais, e cada pacote de capacidade tem um README.

### Business value

O briefing de arquitetura mede o sucesso pelo tempo de um agente localizar a regra e rodar o primeiro teste relevante. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

O desenho observado e a proposta ficam em seções separadas; links relativos para as fontes.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `ARCHITECTURE.md` cobre capacidades, direção dos imports e os fluxos de fechamento, revisão delegada e índice.
- R2: Cada pacote de capacidade tem README com finalidade, casos de uso, efeitos, testes e specs de origem.
- R3: O README principal indexa as capacidades.
- R4: Um check acusa pacote de capacidade sem README.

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
