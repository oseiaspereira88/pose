---
slug: pose-knowledge-briefing-type
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 41
components: pose-mcp
task_type: feature
delivers: surface:knowledge-briefing-type
surface: standard
---

# Spec: Briefing como tipo de knowledge

## 1. Intent

### Goal

O knowledge ganha o tipo `briefing`, com as cinco perguntas (problema, evidência, opções, medida de sucesso, decisão) e a promoção que vincula o briefing à spec, ADR ou roadmap resultante.

### Business value

Os briefings já existem na prática (handoffs e relatórios) sem forma nem vínculo de promoção. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

A exploração continua livre; só a promoção exige autoridade e vínculos.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose new-knowledge --type briefing` cria o molde com as cinco perguntas.
- R2: `knowledge-check` valida o tipo e os vínculos de promoção.
- R3: Uma spec, ADR ou roadmap pode declarar o briefing de origem, e o briefing lista o que gerou.

## 3. Technical Plan

### Artifacts
- created: .pose/execution/starts/pose-knowledge-briefing-type.json
- modified: pose-mcp/internal/cli/scaffold.go
- modified: pose-mcp/internal/cli/maintenance.go
- created: pose-mcp/internal/cli/briefing.go
- created: pose-mcp/internal/cli/briefing_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md

### Delivery targets
- surface:knowledge-briefing-type module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 cria um briefing em fixture e confere as cinco perguntas. R2 e R3 cobrem exploração sem promoção e promoção com autoridade, referência recíproca e alvo ausente ou divergente.

### Execution log

2026-12-27 — Briefing bilíngue com cinco perguntas. A exploração dispensa
uma decisão. A promoção exige responsável declarado e referências recíprocas.
O vínculo não é uma aprovação. Testes em diretórios temporários.

### Requirement trace

- R1 [satisfied] test:TestBriefingCreate
- R2 [satisfied] test:TestBriefingPromotion test:TestBriefingCreate
- R3 [satisfied] test:TestBriefingPromotion

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
