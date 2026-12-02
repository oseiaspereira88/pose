---
slug: pose-instance-path-resolver
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision, pose-instance-relocation-journal
remediates:
priority: 24
components: pose-mcp
task_type: refactor
---

# Spec: Resolvedor de caminhos por família e versão de layout

## 1. Intent

### Goal

Todo leitor e escritor do motor obtém caminhos de `.pose/` por um resolvedor por família (`project`, `governance`, `execution`, `evidence`, `delivery`, `knowledge`, `cache`) que lê a `layout_version` em `.pose/project.json`.

### Business value

Hoje os caminhos de `.pose/` estão espalhados como literais pelo motor; migrar o layout sem um ponto único exigiria tocar cada leitor duas vezes. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nesta spec o resolvedor devolve os caminhos atuais para a versão 1; a versão 2 é a do layout novo. Um motor que não conhece a versão para com instrução clara.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Nenhum literal de caminho sob `.pose/` resta fora do resolvedor, verificado por um teste de fonte.
- R2: `.pose/project.json` declara `layout_version`; ausente vale 1.
- R3: Um motor diante de uma `layout_version` maior que a que conhece recusa com a instrução de atualizar.
- R4: Com a versão 1, saídas e índices ficam idênticos byte a byte.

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
