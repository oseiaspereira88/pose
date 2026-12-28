---
slug: pose-review-package-selection-decision-audit
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule, pose-delivery-and-index-leave-the-cli
remediates:
priority: 30
components: pose-mcp
task_type: refactor
delivers: capability:review-package-selection-decision-audit
surface: standard
---

# Spec: Pacote de revisão em seleção, decisão e auditoria

## 1. Intent

### Goal

Os 36 arquivos `review_*` viram um pacote de revisão em que a seleção de insumos, a decisão (função pura sobre os insumos) e a auditoria de frescor são etapas separadas.

### Business value

A verificação de fechamento lê, decide e audita no mesmo fluxo, o que impede reaproveitar ou otimizar uma etapa isolada; é o que viabiliza o reaproveitamento do veredito. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A decisão de fechamento é uma função sobre um conjunto de insumos selecionados, testável sem repositório.
- R2: A seleção declara os insumos que usa; o digest do veredito é calculado sobre eles.
- R3: `review_bundle.go` é dividido por responsabilidade (coleta, selagem, atestação, verificação).
- R4: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts
- created: .pose/execution/starts/pose-review-package-selection-decision-audit.json
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_bundle.go
- created: pose-mcp/internal/pose/review_bundle_seal.go
- created: pose-mcp/internal/pose/review_bundle_attest.go
- created: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/live_policy_reads_test.go
- modified: pose-mcp/internal/pose/source_coverage_round5_test.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- modified: pose-mcp/internal/pose/review_brief_preflight_tie_test.go
- created: pose-mcp/internal/review/decision.go
- created: pose-mcp/internal/review/decision_test.go
- created: pose-mcp/internal/review/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md

### Delivery targets
- capability:review-package-selection-decision-audit module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 e R2 exercitam a decisão pura e a vinculação do digest a todos os fatos selecionados. R3 compara funções antes e depois da divisão, executa testes de selagem e auditoria em fixtures e compara CLI e MCP. R4 executa a guarda de imports.

### Execution log

A seleção separa os fatos já apurados da decisão terminal e das ações textual
e estruturada. O digest interno vincula os campos selecionados e a versão da
decisão. Ele não substitui o digest selado ou a auditoria e não autoriza reúso.
Os corpos das 191 funções de bundle ficaram idênticos ao recompor os quatro
arquivos sem os blocos de import. Os testes de inspeção de código acompanham
as funções movidas. No POSE, closeout-check da spec de core preservou 21444
bytes, stderr vazio e saída 1 com a limitação de frescor anterior. Em stdio
initialize, tools/list e pose_closeout_state preservaram 101818 bytes.
Selagem idempotente em fixture, sem re-selar bundles reais. O adaptador ainda
lê os fatos e audita o frescor, sem cache de decisão.

### Requirement trace

- R1 [satisfied] test:TestDecisionPrecedence
- R2 [satisfied] test:TestDecisionBindsEverySelectedField
- R3 [satisfied] test:TestReviewBundleSealIsAtomicIdempotentAndDetectsSubjectChange
- R4 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
