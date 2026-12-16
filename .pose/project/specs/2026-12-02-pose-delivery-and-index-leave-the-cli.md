---
slug: pose-delivery-and-index-leave-the-cli
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-capability-package-pilot-settings
remediates:
priority: 19
components: pose-mcp
task_type: refactor
---

# Spec: A coleta de change sets, o grafo de entregas e o índice saem da CLI

## 1. Intent

### Goal

A coleta de change sets, o grafo de entregas e a geração do índice passam de `internal/cli` para pacotes de capacidade, e o MCP os chama diretamente, sem o registro de comandos em processo.

### Business value

Hoje essa lógica de domínio fica em `internal/cli/artifact_integrity.go` e `index.go`, e o MCP só a alcança por nome e argumentos de texto (`RegisterInProcessCommand`). É a fronteira mais errada do motor, segundo o briefing de arquitetura.

### Constraints

Os índices publicados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist e no Harne8.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: As funções de coleta, grafo e índice moram em pacotes de capacidade e não importam `internal/cli`.
- R2: O MCP chama os casos de uso tipados; os comandos em processo correspondentes são removidos.
- R3: `pose index` gera os mesmos arquivos byte a byte no pose-dist e no Harne8.
- R4: O teste de imports cobre os novos pacotes.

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
