---
slug: pose-specs-and-roadmaps-package
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 32
components: pose-mcp
task_type: refactor
delivers: capability:specs-and-roadmaps-package
surface: standard
---

# Spec: Pacote de specs e roadmaps

## 1. Intent

### Goal

Catálogo, parse, ciclo de vida, trace e follow-ups de specs e roadmaps formam um pacote próprio.

### Business value

É a capacidade mais consultada por todas as outras e hoje é parte do `Store`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Parse, catálogo, ciclo de vida, trace e follow-ups moram no pacote.
- R2: As outras capacidades consultam specs por esse pacote.
- R3: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/closeout_adr_associations.go
- modified: pose-mcp/internal/pose/estimate_test.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- created: pose-mcp/internal/specs/lifecycle.go
- created: pose-mcp/internal/specs/lifecycle_test.go
- created: pose-mcp/internal/specs/roadmap_catalogue.go
- created: pose-mcp/internal/specs/split.go
- created: pose-mcp/internal/specs/split_test.go
- created: .pose/execution/starts/pose-specs-and-roadmaps-package.json
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_catalogue.go
- modified: pose-mcp/internal/pose/roadmaps.go
- modified: pose-mcp/internal/pose/remediation_lineage.go
- modified: pose-mcp/internal/pose/trace.go
- modified: pose-mcp/internal/pose/trace_mutations.go
- modified: pose-mcp/internal/pose/followups_parse.go
- created: pose-mcp/internal/specs/spec.go
- created: pose-mcp/internal/specs/catalogue.go
- created: pose-mcp/internal/specs/roadmaps.go
- created: pose-mcp/internal/specs/trace.go
- created: pose-mcp/internal/specs/trace_mutations.go
- created: pose-mcp/internal/specs/followups.go
- created: pose-mcp/internal/specs/spec_test.go
- created: pose-mcp/internal/specs/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md

### Delivery targets
- capability:specs-and-roadmaps-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 cobre parse de ciclo de vida, índices por identidade, roadmaps, trace, mutantes e metadados de follow-up. R2 compara consumidores e leituras com a versão anterior. R3 executa a guarda de imports.

### Execution log

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. O catálogo usa a visão de arquivos do chamador. A transição de início valida os dois digests e permite retomar a publicação interrompida. TestTransitionStartResume cobre retomada e conflito. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. A leitura ordenada das seções legadas usa a visão
de arquivos fornecida pelo adaptador. Em três fixtures (status presente,
ausente ou link pendente), specs, filtro por status, followups e next
geraram 12 pares idênticos de stdout, stderr e código de saída frente a
24d079f60. Inclui recusa por catálogo incompleto e perda de cobertura.

Parse de specs e marcos, índice e cópias isoladas, filtros, interpretação de
follow-ups e trace com mutantes foram extraídos. As consultas pelo adaptador
usam o mesmo pacote. A leitura de specs divididas, o controle da descoberta e
as mutações de ciclo de vida continuam no Store. A comparação preservou 359301
bytes em specs --visibility all --json e 880 no lint estrito da spec de core.
Duas sessões stdio sobre essa spec coincidiram byte a byte (67864 e 62362
bytes, incluindo initialize e tools/list).

### Requirement trace

- R1 [deferred-integration: ainda falta o ciclo de escrita] test:TestCatalogueProjection test:TestSplitSpecReadPort
- R2 [deferred-integration: consultas passam pela fachada de compatibilidade] test:TestSpecCatalogueResolverRebindingAndConcurrentReads
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
