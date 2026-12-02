---
slug: pose-mcp-server-thin-adapter
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-delivery-and-index-leave-the-cli, pose-validate-leaves-the-cli
remediates:
priority: 36
components: pose-mcp
task_type: refactor
---

# Spec: Servidor MCP como adaptador fino

## 1. Intent

### Goal

`mcpserver/server.go` (3.829 linhas) é dividido em transporte, autenticação e despacho, e cada ferramenta chama um caso de uso tipado, sem o registro de comandos em processo.

### Business value

O MCP alcança parte das capacidades por nome e argumentos de texto; a paridade CLI/MCP depende de convenção. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Transporte, autenticação e despacho ficam em arquivos ou pacotes separados.
- R2: Nenhuma ferramenta MCP usa `RegisterInProcessCommand`.
- R3: Um teste de paridade compara saída da CLI e do MCP para cada capacidade comum.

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
