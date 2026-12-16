---
slug: pose-delivery-contracts-wait-localized
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
supersedes:
depends_on: 
remediates:
priority: 44
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:trailer-patch-digest-reuse
---

# Spec: A espera de checkDeliveryContracts localizada e reduzida

## 1. Intent

### Goal

Os ~47 s de espera de `checkDeliveryContracts` (65 s de relógio para ~18 s de CPU) são localizados e reduzidos.

### Business value

É a segunda fase mais lenta do `check --strict`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Saída idêntica.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição localiza a espera (processos, E/S ou laço serial).
- R2: A fase cai, medida com `pose check --timings`.

## 3. Technical Plan

### Artifacts
- modified: .pose/indexes/validation-matrix.json
- modified: pose-mcp/internal/cli/delegate_mcp_test.go
- created: pose-mcp/internal/cli/fifo_other_test.go
- created: pose-mcp/internal/cli/fifo_unix_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/trailer_patch_digest_cache.go
- created: pose-mcp/internal/cli/trailer_patch_digest_cache_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go
- created: .pose/reports/2026-12-04-delivery-contracts-timing.md

### Delivery targets
- capability:trailer-patch-digest-reuse module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 5. Decisions
- D1: O digest de patch de um change set é função da lista ordenada de commits (objetos imutáveis) e do Git que renderiza o patch. O cache local `cache/trailer-patch-digests.json` guarda o digest por lista, com o contexto ligado à versão do Git e aos argumentos do `git show`. Não é autoridade: arquivo ausente, ilegível ou de outro contexto é ignorado, e `pose check --no-reuse` lê todos os patches de novo. É o mesmo contrato do veredito reaproveitado (ADR `closeout-verdicts-reused-by-their-read-closure`).
- D2: Só operações com arquivos nativos usam o cache; uma prévia ou leitura governada calcula tudo.
- D3 (revisão em lote de 2026-12-04, run rrn-a71a032ffcff2f12): o cache não é autoridade e só alimenta o `pose check` com arquivos nativos; o índice publicado e os selos leem pela visão governada e nunca o consultam. Dentro desse limite: o contexto inclui os argumentos da renderização fixada (`patchShowArgs`), que ignora as configurações pessoais de diff (F1); cada entrada leva uma soma de verificação do contexto, da lista e do digest, e uma entrada que não confere é descartada (F2); só um arquivo regular de um diretório de cache real, com até 8 MiB, é lido, e só as listas atuais são mantidas, uma por spec (F4, F5); a desativação do reaproveitamento é contada por operação (F3, ver L1).

### Accepted limits
- L1: A desativação do reaproveitamento por `--no-reuse` vale para o processo enquanto uma operação que a pediu estiver ativa; uma operação comum sobreposta, no mesmo processo, relê os patches. Aceito porque isso só custa tempo e nunca usa um digest do cache indevidamente, e a primeira operação a terminar não reativa o cache para outra que o desativou.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste com repositório temporário e um `git` de fachada que conta as leituras de patch; medição com `pose check --timings` no pose-dist antes e depois, comparando os achados.

### Requirement trace
- R1 [satisfied] test:TestTrailerPatchDigestsAreReusedForTheSameCommitList
- R2 [satisfied] report:.pose/reports/2026-12-04-delivery-contracts-timing.md

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos N2, N3; 1 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): regressões do commit 329d0f648 corrigidas — N1: `GIT_ATTR_NOSYSTEM` é lido como o Git lê, inclusive inteiros com unidade (`00`, `+0`, `0x0`, `0k` são falsos); N2: `GIT_CONFIG` definido, mesmo vazio, desliga o reuso; N3: `GIT_DIFF_OPTS` no ambiente muda as linhas de contexto e também desliga o reuso (testes). N4 reabre o external-attribute-audit adiado; o resto fica follow-up.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): regressões do guarda de reuso corrigidas — `GIT_ATTR_NOSYSTEM` é lido como booleano do Git; `GIT_CONFIG` no ambiente desliga o reuso; a profundidade é lida pela operação, como no resto da coleta (testes). external-attribute-audit (um `info/attributes` fora da raiz num worktree vinculado fica fora da auditoria, mas a existência dele já desliga o reuso) fica follow-up com os demais.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): N1 — o guarda conta `.gitattributes` ignorados e os arquivos de atributos do usuário e do sistema; N2 — qualquer valor de `promisor` que não seja falso conta (teste com `yes`); N3 — `info/attributes` é lido pela visão da operação, e os arquivos de fora do projeto diretamente; N4 — o ramo publicado também respeita o clone raso. N5 (baixo) fica follow-up. O mesmo commit leva a pré-leitura que pula specs falhas (N1 e N2 da spec `pose-index-batches-trailer-commit-reads`).
- 2026-12-06: o guarda de reuso passa a três leituras Git (uma consulta de configuração para promisor e `core.attributesFile`, o `ls-files` dos `.gitattributes` e o caminho de `info/attributes`) e só roda quando há digest publicado a reaproveitar; o teste que conta subprocessos por operação voltou a passar, e um teste novo cobre o guarda.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N1 (parte de atributos) — o reuso local de digests de patch não vale onde atributos fora do commit podem mudar a renderização (`.gitattributes` na árvore, `info/attributes`, `core.attributesFile`); N2 — nem num repositório raso. A parte de abreviação de N1 (`core.abbrev=auto` muda os bytes conforme o repositório cresce) muda a identidade de todo change set publicado e vai ao mantenedor como decisão de migração. N3 (blob ausente num clone completo, isto é, repositório corrompido) fica follow-up. O mesmo commit leva o guarda dos acertos publicados (N2 da spec `pose-index-streamed-budget-follows-history`).
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — num clone parcial o cache local de digests de patch não é usado, porque só a leitura nova do patch acha um blob histórico ausente; N2 — um cache maior que o limite de leitura não é publicado. Ficam N3 (a semântica de sobreposição na consulta, a descrever em L1), N4 (teste de ponta a ponta sem índice reaproveitável), N5 (fixar binários na receita histórica; a medição fixada está em `.pose/reports/2026-12-06-index-batched-reads-parity.md`) e N6 (diagnóstico de acerto e falta do cache em `--timings`). O mesmo commit leva o limite de desperdício das leituras em lote em `artifact_integrity.go` (N1 da spec `pose-index-batches-trailer-commit-reads`).
- 2026-12-08 (rodada 14 do lote): as rodadas 10 a 14 acharam, uma por vez, variáveis `GIT_*` que mudam a renderização do `git show` (GIT_ATTR_SOURCE, GIT_CONFIG, GIT_DIFF_OPTS, GIT_LITERAL_PATHSPECS, GIT_ATTR_NOSYSTEM malformado). A classe foi fechada: qualquer `GIT_*` fora de uma lista de variáveis que não mudam a renderização (prompts, credenciais, transporte, editores, identidades, limites de descoberta e seletores da configuração global e de sistema) desliga o reuso (N2, N3; N2, N5 e N6 da spec `pose-index-streamed-budget-follows-history`). Fica como follow-up o arquivo de atributos fora da raiz num worktree ligado, verificado por `stat` (N1).
- 2026-12-05 (revisão em lote, rodada 5, run rrn-52ac20149d63f635, sob a regra de convergência do mantenedor): N1 — o relatório de 2026-12-05 foi criado por um commit da spec `pose-closeout-verdict-reused-by-input-digest`; esta spec só o cita no log e não o declara mais. Os demais médios e baixos ficam como follow-ups.
- 2026-12-05 (F5): medição refeita no commit publicado 403eac4d com o binário dele e os dois modos no mesmo clone, em `.pose/reports/2026-12-05-check-reuse-timing.md`: a fase de contratos de entrega leva 12–13 s com o cache local e 83,5 s com `--no-reuse`, com os mesmos achados.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-28588798dcc6996d): F1 — a renderização fixa agora também `diff.orderFile`, `core.abbrev`, `log.showRoot` e os submódulos (spec `pose-index-streamed-budget-follows-history`, ISB-1), e esses argumentos entram no contexto do cache; F2 — só o `pose check` nativo usa o cache local, por adesão explícita; F3 — o cache é lido pelo objeto aberto, sem seguir link nem esperar FIFO; F4 — o caso FIFO e a sonda de processo vivem em helpers por plataforma, e a matriz passa a compilar `internal/cli` para Windows; F5 — a medição será refeita no commit publicado, com os dois builds identificados, antes da rodada 4.
- 2026-12-04 (revisão em lote, run rrn-a71a032ffcff2f12): F1–F5 tratados em D3 e na L1, com teste de entrada adulterada, arquivo grande demais, FIFO e diretório de cache que é link; F6 fica como follow-up; a evidência reproduzível de tempo e paridade da R2 (F7) é a medição com o motor anterior e o atual no mesmo clone.
- 2026-12-02: medição com tempos parciais no pose-dist: dos 67 s de `checkDeliveryContracts`, 58 s são a coleta de entradas do grafo, e 47 s dela são `trailerPatchDigests`, que relê os patches de todos os commits com trailer a cada execução; a resolução dos change sets custa 8,8 s e a extensão do grafo 7,8 s. Com o cache, a fase cai de 67,4 s para 19,8 s na segunda execução, com os mesmos 77 avisos e nenhum erro. O `pose artifact-check` também coleta essas entradas (duas vezes por execução) e ganha o mesmo.
- 2026-12-02 (segunda etapa): a resolução de um change set de trailers listava o intervalo com `rev-list` e descartava o resultado (um processo de Git por spec); agora só um intervalo explícito lista. A fase foi de 19,8 s para 17,8 s, com os mesmos achados. Restam ~8 s de resolução (duas resoluções de revisão e o digest material por spec) e ~8 s de extensão do grafo de superfícies; ficam para uma próxima medição.
- 2026-12-08 (revisão em lote, rodada 15, run rrn-39e20a441c8026c2): N1 corrigido (o guard lê `diff.<driver>.<chave>`, incluindo `diff.default.binary`); N2 reclassificado: o guard falha fechado no instante da coleta, e ler as fontes de atributos externas pela visão governada é escopo de `pose-instance-io-is-bound-to-the-checked-object`.

## 7. Final Report

### Delivered scope
`checkDeliveryContracts` caiu de 67 s para cerca de 18 s no pose-dist, com os mesmos achados. Duas causas foram localizadas e removidas: a releitura dos patches de todos os commits com trailer a cada execução (47 s), agora reaproveitada por lista ordenada de commits num cache local, e um `rev-list` descartado por spec.

### Validation
Teste do cache com um `git` de fachada; orçamento de subprocessos do coletor reduzido em um por spec; `pose check --strict --timings` antes e depois, com os mesmos 77 avisos.

### Residual
Restam ~8 s de resolução dos change sets e ~8 s da extensão do grafo de superfícies.

### Follow-ups
- [open] R6-N4 persists. In the sealed linked worktree, Git resolves info/attributes into the common Git directory outside the operation root. The guard uses host Stat there and for external user/system sources. Changing an empty or absent file changes fresh Git output while replay still sees the same path and listing. A governed published hit can bypass the governing Files read contract. Audit those inputs or bypass the hit (batch review round 14, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A published digest can skip patch reads in a governed linked worktree after an unaudited host stat of common-directory info/attributes (batch review round 12, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Describe lookup-time overlap semantics (batch review round 12, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Establish object availability or document the healthy-repository assumption explicitly (batch review round 12, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Apply the instance cache containment policy to reads (batch review round 12, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Carry the opt-in with the operation (batch review round 12, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Prune retired entries when the desired key set changes (batch review round 12, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Update both locales with the second effect (batch review round 12, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Expose bounded reason counts under --timings (batch review round 12, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Exercise the check entrypoint without a reusable published index and use a portable fixture or an explicit platform skip (batch review round 12, N12). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check fixture errors and isolate the guard cases (batch review round 12, N13). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fail unexpected setup errors and explicitly skip unsupported environments (batch review round 12, N14). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Explicitly skip this assertion on unsupported platforms or provide a real probe (batch review round 12, N15). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pin both builds and source revisions in the trace and label the combined measurement (batch review round 12, N16). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The in-project test for stat routing uses a lexical root comparison (batch review round 11, external-attribute-audit). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Add hermetic guard coverage for the effective Git state and the governed Files path (batch review round 11, guard-fixture-coverage). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Describe lookup-time sampling in L1 and the collector comments, or enforce the broader guarantee (batch review round 11, overlap-limit-disputed). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Expose bounded failure-reason counters only under --timings (batch review round 11, cache-failure-timings). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fail the test on fixture write or removal errors, or isolate the guard cases in separate fixtures (batch review round 9, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A full clone with a missing or unreadable historical blob can still take a local hit (batch review round 8, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Describe lookup-time overlap semantics in L1 or make the broader guarantee explicit in the implementation (batch review round 7, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Add an entrypoint test on a fixture without a reusable published index and compare normal and --no-reuse findings and patch counts (batch review round 7, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Name both binaries and full source revisions in the historical reproduction, or update the trace to point to the pinned combined-reuse comparison (batch review round 7, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Add bounded local patch-cache hit and miss diagnostics under --timings (batch review round 7, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The cache key omits mutable patch-rendering inputs (batch review round 5, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The native check opt-in is process-wide (batch review round 5, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The reader checks the immediate cache directory and the opened file but leaves ancestor directories unchecked (batch review round 5, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The reported local-cache speedup compares normal check with --no-reuse, which also disables published-index patch reuse before the local cache is consulted (batch review round 5, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The execution test requires an extensionless POSIX shell Git shim (batch review round 5, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] D3 says the file retains only current lists, but the cache is rewritten only after a successful miss (batch review round 5, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check now uses --no-reuse to force fresh trailer patch reads as well as fresh closeout verification (batch review round 5, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Make the trailer patch digest cache test's git shim portable to native Windows, or declare the test's platform limit (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
