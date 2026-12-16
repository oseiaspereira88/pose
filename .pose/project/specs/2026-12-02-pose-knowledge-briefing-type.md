---
slug: pose-knowledge-briefing-type
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 41
components: pose-mcp
task_type: feature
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
