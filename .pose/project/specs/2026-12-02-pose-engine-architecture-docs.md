---
slug: pose-engine-architecture-docs
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 29
components: pose-mcp
task_type: doc-update
delivers: capability:engine-architecture-docs
surface: standard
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

### Artifacts
- created: pose-mcp/ARCHITECTURE.md
- modified: README.md
- modified: pose-mcp/internal/settings/README.md
- created: .pose/execution/starts/pose-engine-architecture-docs.json
- modified: pose-mcp/internal/core/core_test.go

### Delivery targets
- capability:engine-architecture-docs module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 e R3 validam links relativos e fluxos contra os fontes. R2 e R4 exigem README legível por capacidade, com teste de ausência em fixture. Executar o check de documentação e o build correspondente.

### Execution log

2026-12-27 — Mapa do motor e links de entrada, separando o estado atual
das extrações previstas. Os 32 links relativos do mapa resolveram. Oito
testes locais, vet de core e build passaram. O teste inclui uma capacidade
sem README em fixture. Validação restrita aos arquivos e pacotes afetados.

### Requirement trace

- R1 [satisfied] code:pose-mcp/ARCHITECTURE.md
- R2 [satisfied] code:pose-mcp/internal/settings/README.md
- R3 [satisfied] code:README.md
- R4 [satisfied] test:TestCapabilityReadmes

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
