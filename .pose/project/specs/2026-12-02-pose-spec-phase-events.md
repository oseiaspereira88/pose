---
slug: pose-spec-phase-events
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 20
components: pose-mcp
task_type: feature
---

# Spec: Eventos de fase por spec

## 1. Intent

### Goal

Cada spec registra quando começou, ficou com implementação pronta, passou por cada rodada de revisão, foi aceita e foi fechada, ligando os runs de revisão existentes à fase.

### Business value

Só 170 de 527 specs `done` têm arquivo de início e nada registra "implementação pronta"; sem as fases, uma previsão de prazo é ruído. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Piloto (decisão do mantenedor, 2026-12-02): o lote de desempenho de 2026-12-02, reconstruído a partir dos commits e dos runs da revisão em lote.


Os eventos são gravados pelos comandos que já mudam a fase (start, close, delegate review, conclude); nenhum comando novo é exigido do usuário além de, se decidido, marcar implementação pronta. Sem conteúdo de prompts ou transcrições.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: start, conclusão de rodada, aceite e close gravam um evento com spec, fase, data e hora e referência ao run quando houver.
- R2: "Implementação pronta" é inferida das tasks marcadas e do último commit com trailer da spec, o que vale também para as specs já fechadas; um comando opcional sobrescreve a inferência quando ela erra (decisão do mantenedor, 2026-12-02).
- R3: `pose stats` (ou equivalente) mostra, por spec e por escopo, a duração de cada fase e o número de rodadas.
- R4: Specs antigas sem eventos aparecem como cobertura parcial, nunca como duração zero.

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
