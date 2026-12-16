---
slug: pose-machine-use-settings
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:machine-use-settings
---

# Spec: Uso da máquina configurável e mais agressivo por padrão

## 1. Intent

### Goal

Os comandos que paralelizam (`pose validate`, as leituras paralelas do `check`, o `index`) leem o paralelismo de uma configuração de `pose settings`, e o padrão usa a máquina inteira, limitado pela memória disponível.

### Business value

Hoje o `pose validate` usa metade das CPUs, limitada pela memória: numa máquina com 16 threads e 30 GB, a matriz deixa núcleos ociosos enquanto a rodada leva cerca de 14 min. O mantenedor quer usar a máquina toda quando isso acelera o trabalho, e ajustar quando não quiser (2026-12-02).

### Constraints

O padrão `auto` não muda para projetos que não configuram nada: um padrão agressivo travaria máquinas pequenas, onde cada `go test` já usa todos os núcleos. Implementada no modo de gates adiados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma configuração `machine.jobs` (`auto`, `all` ou um inteiro ≥ 1) é registrada em `pose settings`; `auto` mantém o padrão conservador do motor (metade dos núcleos, no máximo 8), `all` usa todos os núcleos que a memória permite (cerca de 1,5 GiB por check), e um número fixa o paralelismo.
- R2: `pose validate` usa `machine.jobs` quando `--jobs` não é dado; `--jobs` continua tendo precedência.
- R3: Um `machine.jobs` numérico limita os workers dos laços paralelos do `check`; `POSE_CHECK_WORKERS` continua tendo precedência.
- R4: A saída diz o paralelismo efetivo e de onde ele veio (flag, configuração ou automático).

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/validate_concurrent_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/settings_test.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_results.go
- modified: pose-mcp/internal/cli/check_parallel.go
- modified: pose-mcp/internal/cli/check_workers_test.go
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/cli/validate_machine_jobs_test.go
- modified: .pose/policy/settings.json
- created: pose-mcp/internal/cli/validate_cgroup_containment_test.go
- created: pose-mcp/internal/cli/check_worker_override_test.go

### Delivery targets
- capability:machine-use-settings module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/validate.go

## 5. Decisions
- D1: `auto` continua sendo o padrão conservador e `all` é a opção que usa a máquina inteira. Motivo: o padrão vale para qualquer projeto que instale o POSE; o pose-dist e o Harne8 escolhem `all`.
- D2: O `index` não ganha limite próprio nesta spec: seus laços usam `GOMAXPROCS` dentro do pacote `pose` e o custo dele é Git, tratado em `pose-index-batches-trailer-commit-reads`.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes da configuração, da escolha de jobs do validate e dos workers do check.

### Requirement trace
- R1 [satisfied] test:TestMachineJobsAcceptsAWordOrANumber
- R2 [satisfied] test:TestValidateAppliesMachineJobsFromTheProject test:TestAllValidationJobsUsesEveryCoreTheMemoryAllows
- R3 [satisfied] test:TestCheckWorkersFollowAFixedMachineJobs
- R4 [satisfied] test:TestValidateAppliesMachineJobsFromTheProject

### Execution log
- 2026-12-09 (lows da rodada 19, julgados pelo mérito): N1101–N1109 ficam follow-ups.
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 10 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): N59 (regressão do commit 20a713df0) — um limite herdado abaixo de todo limite visível vem de um ancestral oculto e deixa o orçamento não resolvido, mesmo com a raiz v1 visível; um limite herdado que algum diretório visível define continua resolvido (casos na tabela). O resto fica follow-up.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): regressões do commit 05dda36ca corrigidas — N51: num host híbrido a memória é do v1, e a raiz v2 sem o controlador não deixa o orçamento não resolvido; N53: com a raiz v1 visível, um limite herdado menor é de um ancestral visível, cujo limite e uso foram lidos; N54: uso que não se pode ler não conta como zero (casos novos na tabela). N52 (namespace v1 que mostra uma subárvore como raiz) não tem como ser detectado: follow-up com os demais.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): v2-root-without-memory-controller — uma visão v2 cuja raiz não lista `memory` em `cgroup.controllers` é um namespace sem o controlador delegado, e o orçamento fica não resolvido; v1-hidden-ancestor-headroom — um limite herdado menor que o local vem de um ancestral partilhado com irmãos invisíveis: não resolvido; v1-incomplete-memory-sample — sem o campo herdado, não resolvido (casos novos na tabela, fixtures v1 completadas com `memory.stat`). Os baixos ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N2 — no cgroup v1 o limite herdado de ancestrais ocultos vem de `hierarchical_memory_limit` em `memory.stat` (caso novo na tabela); N4 — a descrição de `all` diz o teto de no máximo 4 e o piso de 1; N7 — um `machine.jobs` fixo não amostra a máquina. N1 (raiz de namespace v2 sem `memory.max` quando o pai não delegou o controlador) não tem interface do kernel que mostre o ancestral: fica follow-up. N3, N5 (a seção de grupos de revisão entrou em `cli.md` num commit desta spec, na rodada 7; o histórico não é reescrito) e N6 ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — o `check` comum imprime a escolha de workers (commit da spec `pose-check-strict-remaining-cost-measured`); N2 — uma visão v2 cuja raiz tem `memory.max` é um namespace mostrando uma subárvore como raiz, e o orçamento fica não resolvido (caso novo na tabela); N3 — a referência diz o teto de 4 do `all` sem orçamento e o piso de 1; N4 — os pools usam a escolha da execução sem reler configurações; N5 — o rótulo do `all` diz quando caiu no teto de 4. O mesmo commit de `cli.md` leva a descrição dos grupos de revisão (spec `pose-review-groups-share-a-session`).
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos memory-limit-read-twice (uma leitura do limite é julgada e usada) e machine-jobs-cli-reference (a referência diz as duas políticas de memória e que `--verbose` roda uma check por vez).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-ca8ebead9edb1bb3, sob a regra de convergência): all-misses-hidden-cgroup-ancestors — uma visão de cgroup só de subárvore deixa o orçamento não resolvido, porque esconde os ancestrais (caso novo na tabela); check-omits-worker-choice-by-default — a escolha de workers é resolvida uma vez por execução, usada por todas as fases e registrada em todo resultado (`workers`, `workers_source`). Os não bloqueantes ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-cfbdb4f36f4c81a6, sob a regra de convergência do mantenedor): memory-limit-read-failure — um arquivo de limite que existe mas não pode ser lido, ou que não traz número nem `max`, deixa o orçamento não resolvido (caso novo na tabela); check-reports-worker-ceiling — `check --timings` diz o teto efetivo do fechamento de revisão, além do tamanho do pool. O baixo fica como follow-up.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-e7bd9873e0a8bb01): F1 — limite finito com uso ilegível, ou membership ilegível com cgroups montados, deixam o orçamento não resolvido, e `all` cai no padrão conservador (casos novos na tabela de orçamento); F2 — `jobs_source` é só um rótulo e não copia o valor recusado; F3 — `pose check --timings` informa o tamanho do pool e a origem (padrão, `machine.jobs` ou `POSE_CHECK_WORKERS`); F4 — a descrição embutida de `machine.jobs` diz que `auto` e `all` dimensionam o `validate`, e que `all` cai para 4 sem orçamento.
- 2026-12-04 (revisão em lote, run rrn-1aaec85ff85fa9fc): F1 — `all` sem orçamento de memória efetivo (cgroup não resolvido ou plataforma sem leitura de memória) fica no teto conservador do `auto`; F2/F3 — `MachineJobsIn` devolve o modo, o valor validado (aparado como o `Resolve` apara), a origem e o motivo de um valor descartado, e o `validate` os reporta; F4 — a referência diz que só um número limita os workers do `check` e que `POSE_CHECK_WORKERS` vence; F5 — teste de comando lê `machine.jobs` do disco, com `--jobs` concorrente, valor com espaços e valor rejeitado; F6 — os workers do `check` vêm da visão de arquivos da operação; F7 — a linha de configuração aparece mesmo sem checks com duração.
- 2026-12-02: implementada no modo de gates adiados; testes de `internal/pose` (settings) e `internal/cli` (workers, validate) passam. O pose-dist usa `machine.jobs all`. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — follow-up N106 da rodada 14 corrigido: a mudança governada de .pose/policy/settings.json que seleciona all está declarada.
- 2026-12-08 — follow-up N105 da rodada 14, rejulgado por mérito, corrigido: o rótulo da origem dos jobs distingue um arquivo de settings ilegível de um machine.jobs inválido.
- 2026-12-08 — medium CgroupMembershipContainment da rodada 15 corrigido: uma participação de cgroup com componente .. ou . fica não resolvida e nunca é juntada ao ponto de montagem (TestACgroupMembershipOutsideTheMountIsUnresolved, que reprova sem a correção).

## 7. Final Report

### Delivered scope
`machine.jobs` (`auto`, `all` ou um número) dimensiona o `pose validate` e limita os workers do `pose check`; o validate diz de onde veio o paralelismo.

### Files and modules changed
`pose-mcp` (settings, validate, check) e a referência da CLI no site.

### Validation executed
Testes de `internal/pose` e `internal/cli`. Revisão e fechamento aguardam o lote.

### Residual risks
`all` pode sobrecarregar uma máquina onde cada check já usa todos os núcleos; o limite de memória por check é heurístico.

### Follow-ups
- [open] R1. The v1 walk compares each directory's inherited limit with the minimum across the whole visible walk, including descendants. A root with local 36 GiB and inherited 18 GiB is treated as resolved if its visible leaf sets 12 GiB. With 17 GiB in a sibling outside the view, all can schedule eight jobs against 1 GiB of actual headroom (batch review round 14, N101). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1. A visible root and a hidden parent can each set 12 GiB. The visible root's usage cannot account for siblings charged to the hidden parent. Equality is treated as proof of visibility and can select eight jobs even when the parent has 1 GiB free (batch review round 14, N102). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The v2 root probe and sizing walk sample the same memory.max separately (batch review round 14, N103). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Commit 45c971535 attributes the review-group continuation and retry hunk solely to machine-use settings (batch review round 14, N104). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The same bounded source label blames machine.jobs when the whole settings file cannot be read or decoded (batch review round 14, N105). Feito em 2026-12-08: um arquivo de settings ilegível tem rótulo próprio (TestValidateAppliesMachineJobsFromTheProject, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The spec does not declare the governed .pose/policy/settings.json change that selects all (batch review round 14, N106). Feito em 2026-12-08: o artefato está declarado. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The v1 prepass reads each local limit again during sizing, and finite local and inherited limits repeat usage reads (batch review round 14, N107). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The budget table asserts auto only. Its 12 GiB root fixture distinguishes some unresolved results indirectly, but the 3 GiB fixture yields two jobs regardless. Assert the unresolved state and all behavior above the fallback ceiling (batch review round 14, N108). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Verbose validation resolves settings and can read machine resources before forcing a single job (batch review round 14, N109). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The new settings consumer inherits a pathname race from settings.go:158–175 (batch review round 14, N110). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The v2 probe and walk sample the same root memory.max separately (batch review round 12, N60). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Commit 45c971535 gave the review-group continuation and retry hunk only the machine-use trailer (batch review round 12, N61). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A whole-file read or decode failure is reported as an invalid machine.jobs value (batch review round 12, N62). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The artifact list omits the governed settings policy change that selects all (batch review round 12, N63). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Finite v1 local and inherited limits can cause duplicate usage and limit reads for one group (batch review round 12, N64). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The hidden-ancestor fixture only checks the resulting default worker count with a 3 GiB limit (batch review round 12, N65). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: a cgroup v1 namespace can expose a child with a 12 GiB local limit and a hidden parent with the same 12 GiB limit (batch review round 11, N52). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Share the root limit sample between classification and sizing (batch review round 11, N55). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Attribute the review-group hunk to its owning scope (batch review round 11, N56). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Distinguish settings file errors from invalid machine.jobs values (batch review round 11, N57). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Declare the settings policy modification in the artifact list (batch review round 11, N58). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The v2 root probe and walk read the same memory.max separately (batch review round 9, v2-root-limit-double-read). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The review-group continuation and retry hunk was introduced by 45c971535 with only the machine-use settings trailer (batch review round 9, review-group-doc-attribution). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A settings-file read or decode failure gets the same source label as a rejected machine.jobs value (batch review round 9, ambiguous-settings-fallback). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: a cgroup v2 namespace root can lack memory.max when its parent did not enable the memory controller for its children (batch review round 8, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The v2 root probe reads memory.max again when the resolved walk visits the root at line 630 (batch review round 8, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Commit 45c971535 attributes the review-group continuation and retry documentation to pose-machine-use-settings alone (batch review round 8, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] An unreadable or malformed settings file is reported as an invalid machine.jobs value, which sends the operator to the wrong cause (batch review round 8, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Size jobs from the smallest effective limit across the visible root, its inherited ancestors and the leaf, charging hidden siblings, and read each memory.max once per pass (batch round 19, N1101, N1102, N1103, N1105): waits because auto still bounds by the visible limits and the free-memory probe; the misjudgement needs nested cgroups with hidden siblings, and a wrong count makes validate slower or tighter, not wrong. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Test the cgroup budget table in all mode with limits that tell the states apart, and feed the all test from the sampler (batch round 19, N1106): waits because it is test coverage. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Skip settings and resource sampling when verbose validation forces one job, open the native settings file by descriptor before its type check, and keep trailing whitespace of a cgroup name (batch round 19, N1107, N1108, N1109): waits because they cost a read, need a local replacement race, or a cgroup name no runtime creates. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Move the review-group continuation paragraph of docs-site/docs/cli.md to the review-groups spec's attribution (batch round 19, N1104): waits because the text is correct; only its trailer is another spec's. (owner:@pose-maintainers crit:low review:2027-01-31)
