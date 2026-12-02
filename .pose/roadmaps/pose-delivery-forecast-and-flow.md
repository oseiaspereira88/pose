---
slug: pose-delivery-forecast-and-flow
status: draft
created_at: 2026-12-02
depends_on:
---

# Roadmap: Previsão de entrega e política de fluxo

**Resultado:** o PO vê quando um escopo deve terminar, o que muda o prazo e quanto paralelismo vale, e o projeto escolhe sua política de fluxo.

Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

## Milestone: phases-measured
- after: 
- target_start:
- target_due:
- specs: pose-spec-phase-events

**Exit gate:** cada spec registra início, implementação pronta, rodadas, aceite e fechamento.

## Milestone: forecast
- after: phases-measured
- target_start:
- target_due:
- specs: pose-estimate-throughput, pose-flow-policy-settings

**Exit gate:** previsão P50/P85 calibrada retroativamente; política de fluxo configurável.

## Milestone: capacity-and-dispatch
- after: forecast
- target_start:
- target_due:
- specs: pose-estimate-capacity-scenarios, pose-flow-automated-dispatch

**Exit gate:** cenários de capacidade e pergunta inversa; despacho automático qualificado.

## Milestone: vision
- after: capacity-and-dispatch
- target_start:
- target_due:
- specs: pose-knowledge-briefing-type, pose-project-vision-artifact

**Exit gate:** briefings com promoção vinculada; visão versionada com evidência de resultado.

## Risk controls

- Cenários com concorrência sem histórico são apresentados como cenário, não previsão.
- O despacho automático só depois de qualificados isolamento e revalidação.
