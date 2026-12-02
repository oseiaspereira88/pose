---
slug: pose-instance-layout-decision
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 15
components: pose-mcp
task_type: feature
---

# Spec: Decisão do layout da instância .pose/

## 1. Intent

### Goal

Uma ADR fixa a taxonomia do `.pose/` por propósito, o mapa de caminho antigo para novo, a estratégia de migração e um journal de realocação único para a instância.

### Business value

O `.pose/` do pose-dist tem 37 diretórios no mesmo nível, misturando configuração, execução, evidências e derivados; os nomes de evidências não dizem a que escopo pertencem, o que custa ~um quarto da CPU do `check`. Briefing `knowledge:pose-instance-layout-and-migration`, com as contribuições de 2026-12-02.

### Constraints

Decisão antes de código: esta spec entrega a ADR, o inventário por família (dono, autoridade, volatilidade, sigilo, retenção, versionamento, leitores, escritores) e o mapa antigo → novo. O arquivamento de specs e a migração de layout usam o mesmo journal de realocação.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A ADR compara as três estratégias do briefing (layout novo só para novas instâncias; migrador explícito; migrador acionado pelo `pose update` em planos inequívocos) e escolhe uma.
- R2: O inventário cobre todos os diretórios de `.pose/` do pose-dist, do Harne8 e de uma instalação nova, com família, autoridade e consumidores.
- R3: O mapa antigo → novo é versionado e define como a verificação histórica resolve caminhos gravados em registros selados (bundles, runs, atestações).
- R4: A taxonomia separa uma família `cache/` ignorada pelo Git das entradas editáveis de `indexes/`.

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
