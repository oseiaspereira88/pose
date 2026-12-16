---
slug: pose-capability-package-pilot-settings
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-settings-and-deferred-gates-mode
remediates:
priority: 18
components: pose-mcp
task_type: refactor
---

# Spec: Piloto de pacote por capacidade: settings

## 1. Intent

### Goal

As configurações do projeto saem de `internal/pose` para um pacote próprio por capacidade, com README, casos de uso tipados usados pela CLI e por `pose check`, e um teste que verifica a direção dos imports.

### Business value

Primeiro passo do briefing `knowledge:pose-dist-architecture-and-capability-map`: mede o custo e o padrão de uma extração num código novo e sem legado, antes de mexer em capacidades críticas.

### Constraints

Sem mudança de comportamento: a saída de `pose settings` e de `pose check` é idêntica antes e depois.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote de settings não importa `internal/pose` nem `internal/cli`; um teste de imports falha se isso mudar.
- R2: A CLI e o check usam as funções do pacote; `internal/pose` só reexporta o que outros pacotes ainda precisam, marcado para remoção.
- R3: O pacote tem um README com finalidade, casos de uso, efeitos e specs de origem.
- R4: A spec registra o custo da extração (arquivos tocados, tempo) para estimar as seguintes.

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
