---
slug: pose-spec-phase-events
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 20
components: pose-mcp
task_type: feature
delivers: surface:spec-phase-events
surface: standard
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

Usar os eventos de atividade existentes para start, rodada, decisão e close.
A medição não é autorização. Preservar distinção entre inferência e observação,
indicar cobertura parcial para ausência ou inversão temporal e não copiar prompts.

### Artifacts

- created: .pose/execution/starts/pose-spec-phase-events.json
- created: .pose/project/changelogs/unreleased/pose-spec-phase-events.md
- created: pose-mcp/internal/pose/spec_phases.go
- created: pose-mcp/internal/pose/spec_phases_test.go
- created: pose-mcp/internal/cli/spec_phases.go
- created: pose-mcp/internal/cli/spec_phases_test.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/operation_results_test.go
- modified: pose-mcp/internal/cli/activity.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md

### Delivery targets
- surface:spec-phase-events module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R2
- "Último commit com trailer" passa a ser o último antes da primeira rodada de revisão. Das 69 specs com as duas datas neste repositório, 68 tinham a implementação datada depois do aceite, porque os commits finais são correções e o fechamento. O comando de correção continua valendo.

### Decision D2
- Basis: R1, R3
- Sem evento de fechamento, a data vem do último commit da spec no dia de `completed_at`, marcada como inferida. O journal é local e rotaciona, e em outro clone nenhum fechamento tinha data.

## 6. Validation

### Strategy

R1 confronta o journal e os runs observados em fixtures. R2 testa tasks,
trailer e substituição explícita em Git temporário. R3 compara escopos e
durações por spec. R4 cobre lacunas e ordem inválida no histórico. No piloto
de 02/12, identificar onde a reconstrução ainda depende de artefatos externos.

### Execution log

- self-review: at=2027-01-01T13:30:42Z session=same passes=1 findings=0 fixed=0 stop=clean

2027-01-01 · R1 e R3. Neste repositório, as durações de revisão observáveis passaram de 1 para 69, as de fechamento de 0 para 123 e as specs parciais de 709 para 678. Nenhuma implementação fica datada depois do aceite. Quatro rodadas de um roadmap marcavam o projeto inteiro como parcial. O marco de um só membro, selado como a própria spec, agora é reconhecido, e a cobertura só é parcial quando falta membro da base selada.

2026-12-28 · Continuidade 13. Sem cadeia de filhos, um manifesto federado selado pode provar ownership local qualificado. TestSpecPhasesSealedLocalOwnership exclui projeto externo, pré-requisito, cadeia quebrada e orçamento insuficiente. Duas rodadas de SpecPhases passaram. A cobertura permanece parcial. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Bases locais seladas de milestones antigos sem filhos agora comprovam participação no roadmap. Cadeias quebradas, bases federadas sem qualificação e excesso de orçamento são recusados. Evidências em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. R1 e R3. TestSpecPhasesExternalMembership vincula participantes externos ao manifesto federado por projeto, revisão, escopo e digest. Exibe os vínculos separadamente, sem atribuir eventos locais a membros externos. Lotes sem composição autenticada continuam parciais.

2026-12-28 — knowledge:pose-continuation-08. R1 e R3. TestSpecPhasesSealedChildren percorre roadmap, milestone e spec em filhos locais selados, inclusive com manifesto federado. Confere escopo, ID e digest de cada vínculo. Mantém cobertura parcial por membros externos e isentos. Limite de 10.000 vínculos adicionais por projeção. Sem extrapolar por nome de spec ou composição atual.

2026-12-28 — R1 e R3. TestSpecPhasesReservations reproduziu a ausência do intervalo até approved-with-reservations. A projeção inclui essa observação sem mudar o veredito. TestSpecPhasesHistoricalParticipants confere decisão por membro, duplicata, digest divergente e ausência de composição. Rodadas coletivas locais usam apenas Basis do bundle verificado de roadmap ou milestone. A consulta individual mantém a leitura de transcripts no próprio escopo. Atribuições sem composição selada e lotes em outros diretórios indexados permanecem parciais. Sem reconstrução das datas do piloto.

2026-12-27 — A projeção reaproveita spec.started, review.run.concluded,
review.decision.recorded e spec.closed. Complementa o journal com registros
de início, runs concluídos e trailers de HEAD. Correção explícita altera
apenas a métrica local. A soma por escopo informa amostras por intervalo.
A ausência de eventos no clone não prova duração nula. A primeira fixture de
escopo inválido tentou ler Git antes de recusar o argumento. Validação movida
para antes da consulta.

### Requirement trace

- R1 [satisfied] test:TestCloseApplyJSONSeparatesCompletionFromAlreadySatisfied test:TestAStartThatFailsAfterMovingTheSpecResumesWithTheAdvertisedCommand test:TestASealedAndReviewedSpecLeavesItsActivity test:TestARecordedDecisionLeavesItsActivity test:TestSpecPhasesTimeline test:TestSpecPhasesHistoricalParticipants test:TestSpecPhasesMilestoneOfOneMember
- R2 [satisfied] test:TestSpecPhasesOverride test:TestSpecPhasesInferredFromCommits
- R3 [satisfied] test:TestSpecPhasesTimeline test:TestSpecPhasesInferredFromCommits test:TestSpecPhasesReservations test:TestSpecPhasesSealedChildren test:TestSpecPhasesNestedBasis test:TestSpecPhasesMilestoneOfOneMember
- R4 [satisfied] test:TestSpecPhasesTimeline test:TestSpecPhasesOverride

## 7. Final Report

### Delivered scope
`pose stats phases` mostra, por spec e por escopo, as rodadas e a duração da implementação, da revisão e do fechamento, e distingue data registrada de data inferida.

### Residual risk
Specs sem trailer, sem rodada registrada ou anteriores ao registro de início continuam parciais, 678 de 709 aqui. A data inferida é a do commit, não a do momento em que o trabalho ficou pronto.
