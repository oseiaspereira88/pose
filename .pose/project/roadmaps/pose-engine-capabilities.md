---
slug: pose-engine-capabilities
status: draft
created_at: 2026-12-02
depends_on:
---

# Roadmap: Motor organizado por capacidade

**Resultado:** o motor dividido em pacotes por capacidade sobre um núcleo, com a direção das dependências verificada, CLI e MCP como adaptadores finos e a arquitetura documentada.

Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

## Milestone: pilot-and-core
- after: 
- target_start:
- target_due:
- specs: pose-capability-package-pilot-settings, pose-engine-core-package-and-import-rule, pose-engine-architecture-docs

**Exit gate:** piloto extraído com custo medido; núcleo sem dependências; teste de imports ativo; ARCHITECTURE.md publicado.

## Milestone: cli-boundary
- after: pilot-and-core
- target_start:
- target_due:
- specs: pose-delivery-and-index-leave-the-cli, pose-validate-leaves-the-cli

**Exit gate:** nenhuma lógica de domínio de índice, entregas ou validação em `internal/cli`.

## Milestone: capability-packages
- after: cli-boundary
- target_start:
- target_due:
- specs: pose-review-package-selection-decision-audit, pose-delegation-package, pose-specs-and-roadmaps-package, pose-release-package, pose-federation-package

**Exit gate:** cada capacidade em pacote próprio, com README e caso de uso tipado.

## Milestone: thin-adapters
- after: capability-packages
- target_start:
- target_due:
- specs: pose-mcp-server-thin-adapter, pose-store-facade-retired, pose-cli-tests-run-in-parallel

**Exit gate:** MCP sem comandos em processo; `Store` sem métodos de capacidade; testes da CLI em paralelo.

## Risk controls

- Cada extração compara índices e bundles re-selados byte a byte com o motor anterior.
- A extração de `review/` vem depois das fronteiras mais simples.
