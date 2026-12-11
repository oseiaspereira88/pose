---
slug: pose-review-gitlink-stores-are-bounded-at-admission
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

# Spec: Stores privados de gitlink limitados na admissão

## 1. Intent

### Goal
Cada limite dos stores privados de gitlink (bytes de tree, entradas de metadados, integridade dos controles) é cobrado na admissão, antes da verificação recursiva, e os fixtures exercitam o caminho real.

### Business value
A rodada 26 deixou limites cobrados tarde ou só em parte: a listagem de folhas não limita os bytes de trees sem folhas, o teto de entradas de metadados privados não é cobrado na admissão, a integridade da administração privada é conferida só em parte antes da verificação recursiva, e a guarda de índice do Git antigo inspeciona repositórios aninhados não relacionados. Esses achados foram adiados na rodada 26 com motivo próprio; esta spec os reúne para que não fiquem só como follow-ups.

### Constraints
Nenhum contrato público muda; os limites e prazos existentes continuam valendo.

### Non-goals
Mudar o formato dos stores privados.

## 2. Requirements

- R1: A listagem de folhas limita os bytes serializados de trees sem folhas (GL14-TreeBytes).
- R2: O teto de entradas de metadados privados é cobrado na admissão (GL14-StoreEntries, GL14-Duplicate).
- R3: A integridade completa da administração privada é estabelecida antes da verificação recursiva (GL14-StoreControls).
- R4: A guarda de índice do Git antigo inspeciona só os repositórios aninhados que o sujeito sela (GL14-IndexScope).
- R5: Fixtures exercitam o remédio do índice e a preservação da geração, o lançamento do adaptador (não só a reserva) e a diferença entre tamanho por stat e bytes lidos (GL14-IndexFixture, GL14-LaunchFixture, GL14-InventoryFixture).

## 3. Technical Plan

### Artifacts

A definir ao iniciar a spec.

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da correção.

## 7. Final Report

### Execution log

- 2026-12-11: aberta como rascunho a partir do rejulgamento por mérito dos follow-ups da rodada 26.
