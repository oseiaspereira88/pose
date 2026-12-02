---
slug: pose-federation-package
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-specs-and-roadmaps-package
remediates:
priority: 34
components: pose-mcp
task_type: refactor
---

# Spec: Pacote de federação entre projetos

## 1. Intent

### Goal

Projetos, xref, aceitação federada e transferência de specs formam um pacote próprio.

### Business value

Federação toca autoridade entre projetos; isolá-la torna a fronteira de autorização revisável num lugar só. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Aceitação federada, resolução de xref e transferência moram no pacote.
- R2: Nenhuma escrita em outro projeto ocorre fora do pacote, verificado por teste.
- R3: O teste de imports cobre o pacote.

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
