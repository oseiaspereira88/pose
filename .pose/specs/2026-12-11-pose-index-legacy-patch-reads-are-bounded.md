---
slug: pose-index-legacy-patch-reads-are-bounded
status: draft        # draft | in-progress | done | superseded | abandoned; blocked = operational wait, not terminal
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: bugfix # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Leituras de patch legadas limitadas e avisos por operação

## 1. Intent

### Goal
As leituras de patch de change sets legados (show/2) leem cada commit compartilhado uma vez por operação, ficam dentro da memória e do orçamento declarados, e os avisos de deriva pertencem à operação que os produziu.

### Business value
A rodada 26 carregou achados das specs de orçamento do índice e de renderização: cada spec legada percorre o log de trailers inteiro e relê commits compartilhados, consumindo o orçamento compartilhado; filhos recursivos ficam num mapa antes do hash e podem passar de 64 MiB; a fila de avisos de deriva é global e duas operações sobrepostas podem zerar ou drenar a da outra; e a cobertura legada é de helpers, não de index e check --no-reuse. Esses achados foram adiados na rodada 26 com motivo próprio; esta spec os reúne para que não fiquem só como follow-ups.

### Constraints
Nenhum contrato público muda; os limites e prazos existentes continuam valendo.

### Non-goals
Mudar a identidade publicada de um change set.

## 2. Requirements

- R1: Um commit compartilhado por várias specs legadas é lido uma vez por operação (Patch10LegacyFanout).
- R2: A memória retida pelos filhos recursivos antes do hash fica dentro do limite declarado (ISB10Memory).
- R3: Os avisos de deriva pertencem à operação que os produziu; uma operação sobreposta não zera nem drena os da outra (ISB10Drift, Patch10DriftScope).
- R4: Um fixture publica uma geração show/2 e passa por pose index e pose check --no-reuse com deriva real e falha de stream (Patch10LegacyCoverage); o rastreio da R3 de pose-index-streamed-budget-follows-history passa pela seleção de produção e pelas flags (ISB10Trace).

## 3. Technical Plan

### Artifacts

A definir ao iniciar a spec.

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da correção.

## 7. Final Report

### Execution log

- 2026-12-11: aberta como rascunho a partir do rejulgamento por mérito dos follow-ups da rodada 26.
