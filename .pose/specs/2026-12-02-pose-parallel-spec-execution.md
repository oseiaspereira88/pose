---
slug: pose-parallel-spec-execution
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:parallel-spec-execution
---

# Spec: Specs independentes executadas em paralelo

## 1. Intent

### Goal

O motor diz quais specs abertas podem ser implementadas ao mesmo tempo e prepara um worktree para cada uma, até um máximo configurável.

### Business value

No modo de gates adiados as specs se acumulam e são independentes na maior parte; implementá-las uma por vez desperdiça a máquina e o tempo do mantenedor (2026-12-02).

### Constraints

A independência é julgada pelo que a spec declara: sem artefatos declarados, os componentes valem como pegada, o que no pose-dist (tudo em `pose-mcp`) põe cada draft num lote próprio até ela ser completada. Implementada no modo de gates adiados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma configuração `work.max_parallel_specs` (inteiro ≥ 1, padrão 1) é registrada em `pose settings`.
- R2: `pose specs parallel-plan [<slug>...] [--max <n>] [--json]` agrupa (por padrão as specs `draft` e `ready`, na ordem de prioridade) as specs prontas em lotes que podem rodar juntos: duas specs são independentes quando os artefatos declarados não se sobrepõem e nenhuma depende da outra (`depends_on`); um lote tem no máximo `work.max_parallel_specs` specs.
- R3: `pose specs worktree <slug> [--base <ref>] --apply` cria um worktree por spec no branch `spec/<slug>`, ao lado do projeto (`<projeto>-wt/<slug>`), e `pose specs worktree --list` mostra os existentes; o merge de volta continua manual.
- R4: Duas specs com sobreposição nunca vão para o mesmo lote, provado por teste.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/parallel_specs.go
- created: pose-mcp/internal/pose/parallel_specs_test.go
- created: pose-mcp/internal/cli/specs_parallel.go
- created: pose-mcp/internal/cli/specs_parallel_test.go
- modified: pose-mcp/internal/cli/specs_cmd.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/pose/settings.go
- modified: docs-site/docs/cli.md

### Delivery targets
- capability:parallel-spec-execution module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/specs_parallel.go

## 5. Decisions
- D1: Sem artefatos declarados, os componentes valem como pegada, e uma spec sem componentes conflita com todas. Motivo: o plano só junta specs quando pode provar que não colidem.
- D2: Um ciclo de dependência entre as specs planejadas põe a primeira sozinha num lote, para o plano sempre terminar.
- D3: O worktree fica fora do projeto (`<projeto>-wt/<slug>`), para não aparecer como arquivo não rastreado nem entrar nos índices do POSE.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes do planejador (sobreposição, dependência, máximo, ciclo) e da CLI (configuração, flag, worktree em repositório temporário).

### Requirement trace
- R1 [satisfied] test:TestSpecsParallelPlanReadsTheSetting
- R2 [satisfied] test:TestParallelSpecPlanKeepsOverlapsAndDependenciesApart test:TestParallelPlanReadsDependenciesAndCycles
- R3 [satisfied] test:TestSpecsWorktreePreviewsThenCreatesAndLists test:TestSpecsWorktreeValidatesItsBase
- R4 [satisfied] test:TestParallelSpecPlanEndsOnADependencyCycle test:TestFootprintsConflictWhereTheyMayOverlap

### Execution log
- 2026-12-06 (revisão em lote, rodada 6, run rrn-3ba5a8739325446d, sob a regra de convergência do mantenedor): nenhum achado cita um requisito ou um contrato; todos ficam como follow-ups.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-1cfee8f898f38139): F1 — pré-requisitos que o planejador não resolve (referência malformada, spec de outro projeto, roadmap, milestone) bloqueiam a spec e aparecem em `blocked`; F2 — caminhos comparados pela identidade canônica entre os dois layouts; F3 — a base precisa conter a spec com o mesmo slug, no caminho de qualquer um dos layouts; F4 — destino existente, ou pai que é link, é recusado; F5 — declaração ilegível é nomeada, nunca ecoada; F6 — uma observação do catálogo seleciona e dá os status, e uma segunda confirma que nada mudou; F7 — spec terminada não é planejada; F8 — a listagem identifica as worktrees pelo local e mantém o motivo de `prunable`; F9 — a prévia cita cada argumento. Testes novos no planejador e no CLI.
- 2026-12-04 (revisão em lote, run rrn-28cb7438e1741c00): F1 — `depends_on` lido pela gramática compartilhada de referências; F2 — um pré-requisito fora do plano que não está done bloqueia o dependente, listado como bloqueado e nunca agendado; F3 — política ilegível é erro, e uma declaração de artefatos ilegível conflita com tudo; F4 — componentes comparados sem caixa e contra os caminhos da outra spec; F5 — slug repetido planejado uma vez; F6/F7 — `--base` resolvido para commit, recusado se parece opção ou não contém a spec; F8 — a listagem não aceita outros modos; F9 — registros completos do worktree, com os podáveis rotulados; F10 — a origem do limite diz quando o valor guardado foi descartado; F11 — a referência diz a precedência de `--max`; F12 — o desempate de ciclo escolhe um membro do ciclo e o informa; F13 — erros do Git preservados.
- 2026-12-02: implementada no modo de gates adiados; testes de `internal/pose` e `internal/cli` passam. No pose-dist, as 35 drafts e specs ready caem em lotes de uma (sem artefatos declarados, todas em `pose-mcp`); o plano passa a juntar specs quando elas declaram artefatos. A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
`pose specs parallel-plan` e `pose specs worktree`, com `work.max_parallel_specs`.

### Files and modules changed
`pose-mcp` (planejador, CLI, settings) e a referência da CLI no site.

### Validation executed
Testes de `internal/pose` e `internal/cli`. Revisão e fechamento aguardam o lote.

### Residual risks
O plano é tão bom quanto os artefatos declarados; specs sem artefatos ficam em série.

### Follow-ups
- [open] Compare physical or conservatively equivalent artifact identities and cover both alias cases (batch review round 6, F1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve components through the project map and compare their resolved root footprints conservatively (batch review round 6, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use one consistent read view or verify metadata and body observations before returning the plan (batch review round 6, F3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use a stable project worktree root shared across linked checkouts (batch review round 6, F4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve the spec in the base tree with the same identity and format rules used by the live catalogue (batch review round 6, F5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Read NUL-delimited Git worktree porcelain and test an unusual parent path (batch review round 6, F6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fail closed on lookup errors and preserve the verified directory boundary through creation (batch review round 6, F7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Validate branch names in preview and apply and define the supported mapping for valid POSE slugs (batch review round 6, F8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Apply the size bound while reading the Git object or verify its size before buffering it (batch review round 6, F9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Carry the limit source and a bounded fallback diagnostic into the JSON response (batch review round 6, F10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Report a bounded, escaped prerequisite diagnostic (batch review round 6, F11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Document the scheduling exceptions and worktree prerequisites and preview behavior (batch review round 6, F12). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Declare the instance settings change in the spec's Artifacts section (batch review round 6, F13). (owner:@pose-maintainers crit:low review:2027-01-31)
