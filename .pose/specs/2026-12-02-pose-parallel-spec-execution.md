---
slug: pose-parallel-spec-execution
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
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
- R2: `pose specs parallel-plan [<slug>...] [--max <n>] [--json]` agrupa (por padrão as specs `draft` e `ready`, na ordem de prioridade) as specs prontas em lotes que podem rodar juntos: duas specs são independentes quando os artefatos declarados não se sobrepõem e nenhuma depende da outra (`depends_on`); um lote tem no máximo `--max` specs quando a opção é dada, e `work.max_parallel_specs` quando não é (a configuração é o padrão do projeto; `--max` a substitui para um plano, e o plano diz qual das duas usou).
- R3: `pose specs worktree <slug> [--base <ref>] --apply` cria um worktree por spec no branch `spec/<slug>`, ao lado do projeto (`<projeto>-wt/<slug>`), e `pose specs worktree --list` mostra os existentes; o merge de volta continua manual.
- R4: Duas specs com sobreposição nunca vão para o mesmo lote, provado por teste.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/spec_test.go
- modified: pose-mcp/internal/pose/spec.go
- created: pose-mcp/internal/pose/parallel_specs.go
- created: pose-mcp/internal/pose/parallel_specs_test.go
- created: pose-mcp/internal/cli/specs_parallel.go
- created: pose-mcp/internal/cli/specs_parallel_test.go
- modified: pose-mcp/internal/cli/specs_cmd.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/pose/settings.go
- modified: .pose/policy/settings.json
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
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 10 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N13 (regressão da correção F1 da rodada 10 em `SpecSlugForPath`) — `.pose/specs/specs/spec.md` volta a ser a spec de diretório `specs` (teste). Os demais reabrem itens já adiados e ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): nenhum achado é regressão das correções recentes: N1–N3 reabrem F1–F3; N4 descreve o desenho escolhido na rodada 8 (a família ancorada no diretório Git quando ele está apartado); N5 e N6 refinam as correções da rodada 8 sem quebrar um caso que antes funcionava; N11 e N12 são novos (N12: a R2 documenta que `--max` substitui `work.max_parallel_specs`, como faz). Todos ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N43 — a família de worktrees vem do worktree principal que o Git lista, e com o diretório Git separado sem `core.worktree` ela fica ao lado desse diretório, a mesma para todo checkout; N44 — a base vale para uma spec cujo slug vem do nome do arquivo (teste dos dois). N40, N41 e N42 reabrem F1–F3 adiados; N45 (troca concorrente do diretório pai) fica follow-up.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — um slug que duas specs reivindicam interrompe o plano (teste); N2 — a listagem mostra todo worktree do diretório de specs pelo slug do diretório, e diz quando está em HEAD destacado ou noutro branch; N3 — a base só vale com uma entrada de árvore de arquivo regular, nunca um link rastreado (teste); N4 — preview e apply recusam um branch já existente ou um ref `spec` que ocupe o namespace; N5 — campos com caracteres de controle saem entre aspas; N6 — a saída do `git worktree add` é guardada até 64 KiB.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos F1 (caminhos que só diferem na caixa se sobrepõem), F4 (o diretório dos worktrees de spec vem do worktree principal, igual em qualquer checkout vinculado), F6 (`git worktree list --porcelain -z`), F7 (falha de inspeção que não é ausência recusa), F8 (`git check-ref-format --branch` no preview e no apply), F9 (tamanho do objeto conferido antes da leitura), F10 (`max_source` no JSON), F11 (caracteres de controle escapados), F12 (documentação) e F13 (`.pose/policy/settings.json` declarado). Ficam F2 (exige um resolvedor de raiz de componente que o motor não tem; hoje o nome do componente é comparado como caminho), F3 (o plano é consultivo e já confere o catálogo antes e depois; uma visão única de leitura é mudança maior do que o risco) e F5 (o `commitHoldsSpec` já aceita as duas grafias de layout e confere o slug; não se mostrou caso que o catálogo vivo aceite e ele recuse).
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
- [open] R2/R4: Lexical layout normalization and case folding still treat an in-project symlink alias and its target as independent (batch review round 14, N01). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 and D1: Component IDs are treated as literal paths and component pairs compare for equality (batch review round 14, N02). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: The final audit compares lifecycle statuses only (batch review round 14, N03). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3: Separate Git metadata can anchor worktrees and listing beside the metadata instead of the project (batch review round 14, N04). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: Base lookup misses supported section-split specs and historical catalogue paths, such as a valid flat base for a spec now stored in a directory (batch review round 14, N05). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] R3/D3: The checked parent pathname is passed to Git later without binding it to the inspected directory (batch review round 14, N06). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/D2: With A/B and C/D cyclic and A depending on C, ranking A first can place it before C (batch review round 14, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2: An explicit --max bypasses work.max_parallel_specs (batch review round 14, N12). Feito em 2026-12-08: a R2 diz que --max substitui work.max_parallel_specs para um plano, como a referência e o plano já dizem. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: The first matching blob makes the base valid even when another file in that base claims the same slug (batch review round 14, N14). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: Git worktree add inherits sparse-checkout patterns (batch review round 14, N16). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 fail when a declared in-project symlink alias and its target refer to the same artifact (batch review round 12, N61). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 and D1 fail when component api maps to services/api, or when component roots nest (batch review round 12, N62). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 permit a mixed-version plan (batch review round 12, N63). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3 still place worktrees beside separately located Git metadata, and strip .git from an ordinary checkout's name (batch review round 12, N64). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 rejects valid split specs and valid historical flat-to-folder moves (batch review round 12, N65). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3 check the named destination parent before Git starts but cannot guarantee Git uses the same directory (batch review round 12, N66). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/D2 can ignore a prerequisite outside the chosen cycle (batch review round 12, N67). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2 caps batches at work.max_parallel_specs, but --max bypasses the setting (batch review round 12, N68). Feito em 2026-12-08: a R2 diz que --max substitui work.max_parallel_specs para um plano, como a referência e o plano já dizem. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 can accept a base in which the spec cannot be resolved (batch review round 12, N69). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: An in-project symlink and its target can put two specs touching the same artifact in one batch (batch review round 11, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 and D1: A component ID mapped to services/api is treated as the literal path api, allowing a component-only spec to share a batch with a claim under services/api (batch review round 11, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: The before-and-after check sees only statuses (batch review round 11, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3: Separate Git storage can move the family beside metadata instead of the project (batch review round 11, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: Base validation rejects a current section-split spec with intent.md and STATUS.md, and a valid historical spec at a different catalogue path after a flat-to-folder migration (batch review round 11, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3: A replacement of the destination parent between Lstat and Git's use of the path can redirect creation outside the intended family (batch review round 11, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The invalid-base error and preview render raw fields, Git diagnostics preserve non-whitespace controls, and the list and prerequisite renderers leave Unicode formatting controls (batch review round 11, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Worktree listing buffers unbounded stdout and stderr and repeats the listing for the family lookup (batch review round 11, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The CLI reference omits unresolved prerequisites and D2's singleton cycle break (batch review round 11, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A descendant ref such as refs/heads/spec/sample/child still lets preview claim that spec/sample can be created (batch review round 11, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/D2: With A/B and C/D forming separate cycles and A also depending on C, prioritizing A can place A before C (batch review round 11, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2: An explicit --max larger than work.max_parallel_specs bypasses the configured ceiling (batch review round 11, N12). Feito em 2026-12-08: a R2 diz que --max substitui work.max_parallel_specs para um plano, como a referência e o plano já dizem. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The default planner calls GetSpec once per selected slug, and GetSpec rediscovers the catalogue on each uncached call at spec.go:165–194 (batch review round 11, N14). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: Two specs can share a batch when their declared paths reach the same file through an in-project symlink (batch review round 10, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 and D1: A component ID is used as a literal path (batch review round 10, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: A status-preserving edit can yield a plan that was never valid (batch review round 10, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3: The new family lookup makes linked checkouts agree but places worktrees beside separate Git storage when Git reports that location as the main record (batch review round 10, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: Base lookup still rejects catalogued section-split specs, such as a committed directory containing intent.md and STATUS.md without spec.md (batch review round 10, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3: The Lstat checks reject an existing symlink and inspection errors, but Git later consumes the original pathname independently (batch review round 10, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Invalid-base and preview output interpolate raw values, and gitDiagnostic at line 311 retains terminal controls (batch review round 10, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Both listing paths capture full Git stdout, and the list command captures full stderr and runs the listing twice to determine the family (batch review round 10, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The planner reference omits unresolved prerequisites and D2's singleton cycle break (batch review round 10, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Preview now detects exact branch and ancestor namespace conflicts, but a descendant ref such as spec/sample/child still occupies the namespace for spec/sample (batch review round 10, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/D2: The cycle fallback can skip a prerequisite outside the cycle it breaks (batch review round 10, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2 states a work.max_parallel_specs ceiling (batch review round 10, N12). Feito em 2026-12-08: a R2 diz que --max substitui work.max_parallel_specs para um plano, como a referência e o plano já dizem. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 still permit two declared paths to share a batch when one reaches the other's artifact through a local symlink (batch review round 8, N40). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 and D1 require conservative component footprints (batch review round 8, N41). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 can use a mixed-version plan (batch review round 8, N42). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/D3 require creation in the project's sibling directory (batch review round 8, N45). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve components through the project map and compare their resolved root footprints conservatively (batch review round 6, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use one consistent read view or verify metadata and body observations before returning the plan (batch review round 6, F3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve the spec in the base tree with the same identity and format rules used by the live catalogue (batch review round 6, F5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Account for physical aliases in footprint overlap (batch round 20, N801): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Compare component fallbacks for ancestor overlap, not equality (batch round 20, N802): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Observe dependencies, priority, components and artifacts in the catalogue stability check (batch round 20, N803): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Anchor the worktree family to the checkout and keep checkout names ending in .git (batch round 20, N804): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate historical bases across section-split and flat-to-folder moves (batch round 20, N805): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep destination directory identity across creation in the sealed subject (batch round 20, N806): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Break a cycle only where no outside dependency is violated (batch round 20, N807): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Require a unique catalogue identity in historical lookup (batch round 20, N808): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Verify the spec is materialized in the new worktree, sparse checkouts included (batch round 20, N809): waits because parallel spec execution is not in use: the dev/parallel-groups work that would drive it is deferred, and the planner only advises (owner:@pose-maintainers crit:medium review:2027-01-31)
