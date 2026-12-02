---
slug: pose-lint-spec-validates-delivery-profiles
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-ready-check-refuses-duplicate-trace
remediates:
priority: 47
components: pose-mcp
task_type: bugfix
---

# Spec: O lint-spec recusa um perfil de entrega desconhecido

## 1. Intent

### Goal

O `lint-spec` (e o `--ready-check`) recusa um alvo de entrega cujo `profile:` o motor não conhece, com a mesma mensagem que o `pose index` dá.

### Business value

Em 2026-12-02 uma spec com `profile:governance-decision` passou no `lint-spec` e só falhou no `pose index`, depois de commitada e publicada, deixando a `main` com o índice desatualizado.

### Constraints

O conjunto de perfis válidos vem da mesma fonte que o índice usa.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O lint recusa um perfil desconhecido ou incompatível com o tipo do alvo, com a mensagem do índice.
- R2: Um teste prova que lint e índice concordam para o mesmo alvo.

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
