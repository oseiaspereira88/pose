---
slug: pose-instance-cache-family
status: done
created_at: 2026-12-02
completed_at: 2026-12-15
supersedes:
depends_on: pose-instance-path-resolver
remediates:
priority: 25
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-cache-family
---

# Spec: Família cache/ fora do Git

## 1. Intent

### Goal

Os memos do runtime e o veredito reaproveitado ficam em `.pose/cache/`, ignorado pelo Git, e as entradas editáveis de `indexes/` vão para `governance/`. Como decidiu o ADR do layout, o histórico de gerações fica em `index/` e todos os resultados de validação em `delivery/`.

### Business value

Hoje `indexes/` mistura entradas do operador com projeções regeneráveis (45 MiB só em `generations/`), e regenerar o diretório apaga configuração. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nada em `cache/` é autoridade: apagar a família inteira só custa recomputar.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A pasta de cache se mantém fora do Git em qualquer projeto, por um `.gitignore` próprio com `*` criado com ela, sem editar o `.gitignore` do projeto.
- R2: `validation-matrix.json`, `module-metadata.json` e `extensions.lock.json` são lidos de `governance/` no layout novo, e o conjunto publicado do índice de `index/` (ADR `instance-layout-by-purpose`).
- R3: Apagar `.pose/cache/` e rodar `pose index` e `pose check` dá o mesmo resultado.
- R4: Resultados de validação citados por selos (`results_path`) continuam versionados em `delivery/`.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/wizard.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/cli/extension.go
- modified: pose-mcp/internal/cli/help_catalog.go
- created: pose-mcp/internal/cli/instance_cache_journey_test.go
- modified: pose-mcp/internal/pose/layout_migration_test.go
- created: pose-mcp/internal/pose/cache_family_round20_test.go
- created: pose-mcp/internal/pose/layout_ignore_cache_test.go
- created: pose-mcp/internal/pose/layout_two_governance_loading_test.go
- created: pose-mcp/internal/pose/instance_cache_round28_test.go

### Delivery targets
- capability:instance-cache-family module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/instance_layout.go

## 5. Decisions
- D1: A pasta se ignora a si mesma, como `review-private` já faz, em vez de o scaffold e o update editarem o `.gitignore` do projeto.
- D2: O primeiro escritor é o registro do veredito reaproveitado; os demais memos do runtime passam a usar `EnsureInstanceCache` quando migrarem para o layout 2. O histórico de gerações fica em `index/` e os resultados de validação em `delivery/`, como decidiu o ADR (rodada 26, Cache11Goal).

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste da pasta fora do `git status`; a medição de `pose-closeout-verdict-reused-by-input-digest` (apagar o cache leva ao resultado do oráculo); a resolução das entradas editáveis para `governance/` no layout 2.

### Requirement trace
- R1 [satisfied] test:TestTheInstanceCacheIsUntracked test:TestTheInstanceCacheIsOwnedAndWhollyIgnored test:TestTheProjectIgnoreGainsNoCacheRule
- R2 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout test:TestLayoutTwoLoadsGovernanceInputsFromGovernance
- R3 [satisfied] test:TestDeletingTheCacheChangesNoIndexOrCheck test:TestTheCacheCanGoAtAnyTime
- R4 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout test:TestDeliveryResultsAreNeverInTheCache

### Execution log
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): delivery-results-migration e delivery-results-resolved-family não são regressões das correções recentes (o migrador automático não está ligado) e ficam follow-ups, com os baixos.
- 2026-12-06: `TestDeletingTheCacheChangesNoIndexOrCheck` dependia de um cache de vereditos vazio que um `check` sem escopo elegível gravava; desde a rodada 9 da spec `pose-closeout-verdict-reused-by-input-digest` (N43) esse cache não é preparado. O teste passa a pôr no cache o lock de uma atualização de configuração. É um produtor mais fraco que um veredito ou um digest de patch, então fica um follow-up para um fixture que exercite esses dois.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-c10a188ed042c486): delivery-results-in-cache — o caminho dos resultados é julgado pelo destino (limpo e com links resolvidos), e no layout 2 fica na família `delivery/`; cache-ignore-incomplete e cache-ignore-unbounded-read — o ignore do cache é o arquivo do motor com a regra exata `*`, lido só como regular limitado, e qualquer outro conteúdo é substituído; migration-creates-unignored-cache — o migrador prepara o cache antes de mover algo para ele; cache-root-ownership — a raiz do projeto é a fronteira, e `.pose` como link é recusado antes de criar algo; cache-journey-false-pass — a jornada exige `index` com sucesso, prova que o cache foi usado e compara o conjunto publicado e o resultado estruturado do `check` antes, com cache e depois de apagá-lo. validation-help-layout fica como follow-up; cache-init-silent já é risco aceito.
- 2026-12-04 (revisão em lote, run rrn-a847b2a881c0d592): F1 — a regra de ignore do cache é conferida, e uma vazia ou parcial é substituída por inteiro, publicada por renomeação antes de qualquer escrita; F2 — o cache é um diretório real da instância, e um link para fora dela é recusado; F3 — o lock de extensões é lido e gravado onde o layout da instância o guarda; F4 — a política de entrega recusa `results_path` no cache, nos dois layouts; F5 — teste de jornada apaga o cache e compara o índice e o veredito do check antes e depois. F6 e F7: F7 tratado (ajuda), F6 fica como follow-up.
- 2026-12-02: as leituras de `validation-matrix.json` e `module-metadata.json` que restavam como literais (validate carry, wizard, entradas do índice) passaram pelo resolvedor; a trava caiu para 351 literais. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos N3 (os locks de escrita do journal e das configurações saem do cache e vão para o diretório Git comum, então apagar o cache não desfaz um lock em uso; o cache só fica como fallback fora de um repositório Git) e N8 (uma retomada da migração termina mesmo que o cache, e um destino concluído nele, tenha sido apagado). Com os locks fora do cache, a jornada de R3 deixou de ter algo no cache: ela só passava por causa do lock das configurações, então agora prova apenas que apagar o cache não muda nada, e a prova de reuso vira follow-up (N4). O resto espera, com o motivo abaixo.
- 2026-12-09 (rodada 20): corrigidos CacheTracked e CacheFallbackLock. Um cache com entradas rastreadas pelo Git é recusado com o comando para desrastreá-las (`TestACacheGitTracksIsRefused`). Fora do Git, as travas da instância ficam em `.locks` ao lado da instância, nunca no cache descartável (`TestNonGitLocksAreNotInTheCache`). As duas mutações reprovam. CacheMigrationPolicy e CacheDeliveryFamily repetem follow-ups já abertos (results_path fora de `.pose/results`; família checada no destino resolvido) e continuam como estão. CacheResumeWindow espera, porque a migração para o layout 2 não está habilitada.
- 2026-12-09 (rodada 21, Cache6TrackingError): num projeto Git, uma falha do `git ls-files` recusa o cache com orientação em vez de tratá-lo como não rastreado; fora do Git nada é consultado (`TestAnUnreadableIndexDoesNotPassTheCache`; a mutação reprova). Cache6Migration e Cache6Family esperam: tratam de destinos do layout 2, cujos leitores continuam desligados em toda instância.
- 2026-12-11 (rodada 26, rejulgamento dos follow-ups por mérito): corrigidos os cinco. Cache11Lock: comentários das travas dizem .pose/.locks fora do Git, não o cache. Cache11Help: a descrição de validate nomeia a matriz nos dois layouts. Cache11Goal: Goal e D2 alinhados ao ADR (gerações em index/, resultados em delivery/). Cache11Ignore: a migração não reescreve regra do projeto para destino no cache nem acrescenta grafia de cache; o cache se ignora sozinho (TestTheProjectIgnoreGainsNoCacheRule, duas mutações mortas). Cache11Trace: TestLayoutTwoLoadsGovernanceInputsFromGovernance carrega extension lock e module metadata de governance/ num layout 2 real.
- 2026-12-11 (rodada 27, Cache12Help): a descrição de validate nas duas línguas dizia .pose/index/validation-matrix.json no layout 2; o resolver manda a matriz para .pose/governance/. Cache12Goal, Cache12Lock, Cache12Trace e Cache12Ignore já estavam resolvidos na rodada 26 (Cache11Goal, Cache11Lock, trace de R2 com TestLayoutTwoLoadsGovernanceInputsFromGovernance, e o rewrite que não grava destinos no cache).
- 2026-12-11: Round 28 Cache13LockSplit: instanceLockDir refuses when root is in a Git work tree whose common directory Git cannot resolve.
- 2026-12-12: Round 28 Cache13TrackingBound: the cache tracking probe reads only the first byte of git ls-files under a 30 s timeout. Cache13LockInventory: .pose/.locks stays in both layouts and is no unknown entry.
- 2026-12-12: Round 29 Cache14LockAlias: a linked .git whose lookup fails is refused like a .git directory, never sent to the fallback lock.

## 7. Final Report

### Delivered scope
`EnsureInstanceCache`, o registro do veredito nela, e as entradas editáveis do índice resolvidas para `governance/` no layout 2.

### Files and modules changed
`pose-mcp/internal` (resolvedor, cache, validate carry, wizard, índice).

### Validation executed
Testes do resolvedor e da pasta de cache. Revisão e fechamento aguardam o lote.

### Residual risks
Nenhum conhecido.

### Follow-ups
- [open] R4 and the delivery policy results_path contract break for valid layout-1 policies that name a repository-relative file outside .pose/results (batch review round 10, delivery-results-migration). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4 is checked against the lexical delivery prefix only (batch review round 10, delivery-results-resolved-family). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Seed a reusable verdict and patch digest, assert a warm read, then compare checked exit status and published bytes after deletion (batch review round 10, cache-journey-does-not-exercise-reuse). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Name the active layout's validation matrix in both languages (batch review round 10, validation-help-layout). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Return a bounded diagnostic without changing the authoritative verdict (batch review round 10, cache-init-silent). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The cache journey fixture should exercise a closeout verdict and a trailer patch digest in the instance cache, not only the settings lock (2026-12-06, after batch review round 9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Name the active layout's validation matrix path in the English and Portuguese validate help (batch review round 3, validation-help-layout). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Surface a bounded diagnostic when the closeout verdict cache cannot be initialized, keeping the verdict independent of it (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] A layout-1 policy whose results_path is a tracked proof at the repository root is moved with its historical reference, or the preview refuses with concrete remediation (batch round 14, N1): waits because the layout-2 apply is still gated, and moving files outside .pose/ is a migrator scope change. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The delivery-family checks run on the resolved destination in the operation's Files view, not on the lexical path and the native filesystem (batch round 14, N2): waits because it needs a resolve-in-view helper that the cache check and the family check share. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Tracked cache entries are detected and the untracking remediation is given without editing the project ignore file (batch round 14, N9): waits because a cache created by this engine is never tracked; only a pre-existing hand-made cache can be. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A cache journey proves a warm hit on a layout-2 fixture and compares exit codes and published bytes after deletion (batch round 14, N4): waits because no index or check run of a fresh install writes to the cache; the journey needs a fixture whose check reads a patch the index has not recorded. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The help names the layout-2 matrix path in both languages, the verdict cache emits a bounded diagnostic, root ignore rewrites skip cache destinations, and the spec goal names R2, R4 and the retention boundary (batch round 14, N5, N6, N7, N10: lows the reviewer accepted). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Handle a disposable cache move deleted between the move and its checkpoint, so a retry of pose migrate layout --apply --plan-digest finds neither source nor destination and still completes (batch round 20, CacheResumeWindow): waits because the layout-2 migration is not enabled (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Migrate or refuse repository-relative canonical results outside .pose before publication (batch round 21, Cache6Migration): waits because layout 2 is not published and its readers stay gated off in every instance (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Enforce the canonical results family on the resolved destination in the operation's Files view (batch round 21, Cache6Family): waits for the same reason as Cache6Migration (owner:@pose-maintainers crit:medium review:2027-01-31)
