---
slug: pose-engine-core-package-and-import-rule
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-capability-package-pilot-settings
remediates:
priority: 28
components: pose-mcp
task_type: refactor
---

# Spec: Núcleo do motor e regra de dependências

## 1. Intent

### Goal

Identidade de artefatos, `Files`, leitura governada, digests e journal de operação formam um pacote `core` que não importa nenhuma capacidade, e um teste de imports impõe a direção das dependências entre pacotes.

### Business value

Sem núcleo e sem regra verificada, cada extração por capacidade volta a acoplar. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist. Efeitos externos (Git, processos, rede, relógio) entram por interfaces pequenas.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote `core` não importa `internal/pose`, `internal/cli` nem pacotes de capacidade.
- R2: Um teste falha quando uma capacidade importa outra contra a direção declarada.
- R3: Git, processos e relógio são acessados por interfaces de `core`, com implementações nativas.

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
