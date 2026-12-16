---
slug: pose-closeout-verdict-reused-by-input-digest
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
supersedes:
depends_on: 
remediates:
priority: 14
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:closeout-verdict-reuse
---

# Spec: O veredito de fechamento é reaproveitado enquanto seus insumos não mudam

## 1. Intent

### Goal

O `pose check` reaproveita o veredito de fechamento de uma spec ou roadmap entre execuções enquanto o digest de todos os insumos que esse veredito leu não muda, e reverifica só o que mudou.

### Business value

O `check --strict` do pose-dist leva ~220 s e ~150 s disso é reverificar o fechamento de ~500 specs `done` cujos insumos quase nunca mudam (medido em 2026-12-02 com `pose check --timings`). O mantenedor aprovou o reaproveitamento por digest em 2026-12-02.

### Constraints

Registro local, não versionado (ignorado pelo Git), por projeto e por versão do motor; uma ADR registra a mudança da regra de frescor "cada operação relê tudo". O digest cobre os bytes de cada insumo lido pela verificação (a spec, os bundles, as atestações, os runs, as conclusões, a geração do índice e as políticas), não `mtime` nem tamanho. Qualquer erro de leitura do registro volta à verificação completa. Nenhuma autorização é concedida pelo registro: ele só evita recomputar um veredito que os mesmos bytes já produziram.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma verificação de fechamento terminal registra o fecho de leitura da operação (arquivos e bytes, stats, listagens, resolução de links, leituras e streams de Git, de todas as visões da operação), ligado ao binário do motor, à política de revisão e à geração do índice.
- R2: O `pose check` reaproveita o veredito quando cada leitura do fecho devolve agora o mesmo digest, repetindo cada leitura distinta uma vez por passada (a do reaproveitamento e a de confirmação no fim do gate, adotada na revisão em lote da rodada 3), e reverifica quando qualquer leitura, o motor, a política ou a geração do índice mudou.
- R3: Um registro ausente, ilegível, de outro motor ou adulterado leva à verificação completa, nunca a um veredito.
- R4: `pose check --no-reuse` força a verificação completa; o resultado é idêntico ao reaproveitado quando nada mudou, provado por teste.
- R5: A medição no pose-dist mostra o tempo do `check --strict` com e sem reaproveitamento.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/read_closure_clock_test.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_trust_time.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- created: .pose/reports/2026-12-05-check-reuse-timing.md
- modified: pose-mcp/internal/pose/open_regular_other.go
- modified: pose-mcp/internal/pose/open_regular_unix.go
- created: pose-mcp/internal/pose/read_closure_confined_test.go
- created: pose-mcp/internal/cli/closeout_verdict_parity_test.go
- created: .pose/adr/2026-12-02-closeout-verdicts-reused-by-their-read-closure.md
- created: pose-mcp/internal/pose/read_closure.go
- created: pose-mcp/internal/pose/read_closure_test.go
- created: pose-mcp/internal/cli/closeout_verdict_cache.go
- created: pose-mcp/internal/cli/closeout_verdict_cache_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- modified: .gitignore
- modified: pose-mcp/internal/pose/review_bundle.go
- created: pose-mcp/internal/cli/closeout_verdict_clock_test.go
- created: pose-mcp/internal/pose/read_closure_readlink_test.go

### Delivery targets
- capability:closeout-verdict-reuse module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/check.go

## 5. Decisions
- D1: A chave é o fecho de leitura que a visão de governança já registra, não uma lista de insumos escolhida à mão (ADR `closeout-verdicts-reused-by-their-read-closure`).
- D2: O registro é um arquivo único em `.pose/cache/closeout-verdicts.json`, com cada leitura guardada uma vez e referenciada por índice pelos escopos.
- D3: O registro é gravado depois da auditoria final do coordenador: gravá-lo dentro da operação mudava a listagem de `.pose/` que a auditoria repete.
- D4: Uma leitura que a reconferência não sabe repetir nunca valida, qualquer que seja o digest gravado.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes do fecho e do registro; no pose-dist, três execuções de `check --strict` seguidas e uma com `--no-reuse` como oráculo, comparando os achados.

### Requirement trace
- R1 [satisfied] test:TestCloseoutVerdictCacheRoundTripsAndBindsItsContext test:TestTheStatDigestKeepsTheSpecialBits
- R2 [satisfied] test:TestReadClosureHoldsUntilAReadChanges test:TestAClaimEndingAtTheClockBoundsTheVerdict test:TestAVerdictFromALaterClockIsVerifiedAgain
- R3 [satisfied] test:TestReadClosureOutsideAnOperationIsRefused
- R4 [satisfied] check:test test:TestTheVerdictCacheSaysWhyItReusedOrKeptNothing
- R5 [satisfied] check:test

### Execution log
- 2026-12-09 (lows da rodada 19, julgados pelo mérito): N1002–N1019 ficam follow-ups, agrupados por natureza; nenhum faz uma verificação aprovar o que a verificação completa recusaria.
- 2026-12-09 (rodada 19, N1001, regressão de 4d0731660): o veredito é registrado no relógio do fim da verificação, que limita todo relógio fixado nela. O fechamento de leitura carrega `judged_at`, o relógio mais tardio em que a operação julgou (relógio de revisão fixado e horizontes de claim); uma verificação que terminou antes dele, ou antes do próprio início, não registra (`verdictRecordable`). Testes `TestReadClosureCarriesTheLatestJudgedClock` e `TestAVerdictIsNotRecordedBeforeAClockItPinned`, dois mutantes provados.
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 26 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N51–N57 consolidam F2–F7 e N47, adiados com motivo; nenhum é regressão das correções recentes. Ficam follow-ups com os baixos.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): N43 — sem escopo elegível o cache não é preparado, então o `check` lê o mesmo que o `--no-reuse` (commit da spec `pose-check-strict-remaining-cost-measured`, que leva `check.go`). N41, N42, N44, N45 e N46 reabrem F2–F7 adiados; N47 (ACLs do macOS sobre a chave) é novo, de plataforma, e fica follow-up com os baixos N48–N50.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N20–N26 reabrem F2–F7 e N3 da rodada 7, adiados com motivo registrado (confirmação além da auditoria do coordenador, imagem fora do Linux, paridade pelo comando real, teste do Windows, bits especiais de modo, retrocesso de relógio, elegibilidade antes do contexto); ficam follow-ups. Nenhum bloqueio novo.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — o digest do catálogo considera só os registros `.json`, como a revisão nova, e não abre os outros; N2 — o prazo do veredito é conferido de novo depois da reprodução das leituras. Ficam N3 (decidir a elegibilidade antes de calcular o contexto: otimização), N4 (teste com registro autenticado de referência inválida) e N5 (codificar o sucesso do readlink à parte dos erros: sem caso que mude o veredito).
- 2026-12-06 (F7, substitui a amarração ao dia UTC): levantamento por análise de hierarquia de classes (`golang.org/x/tools` CHA, que superestima as chamadas) das leituras de relógio alcançáveis a partir de `GetCloseoutState`: 41 leituras em 9.199 funções, quase todas prazos de lock e de timeout. Duas pesam no veredito: o `expires_at`/`issued_at` da claim de uma prova de run, em `verifyRunProof` (adjudicações), e o da claim de autoridade de uma atestação, em `reviewAuthorityTime` (garantia do `ReviewCheck`); `docStaleness` não é alcançável, `CurrentObligationSnapshot` só carimba a hora e a cadeia até `closeoutObligations` é espúria. Cada uma dessas avaliações anota na operação o próximo instante em que mudaria; a closure leva esse `valid_until`, o registro do escopo o guarda (schema 3, coberto pelo MAC) e o veredito não é reusado a partir dele. Um veredito que não julgou nada contra o relógio é reusado enquanto as leituras se mantiverem, sem expirar por dia (testes da anotação na operação e da regra de expiração).
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos F3 (no Linux o contexto lê `/proc/self/exe`, a imagem em execução), F7 (o reuso vale só no dia UTC em que o veredito foi calculado: limita a janela de validade dependente do relógio sem rastrear cada prazo), F11 (comandos do relatório gravam fora do clone), F12 (documentação: dia, binário, Windows, caminho e as duas reproduções) e F13 (o registro maior que o limite de leitura não é publicado). Ficam: F2 (cada veredito reusado já é reproduzido de novo no fim da auditoria do coordenador; levar a confirmação além disso exige reordenar a finalização do perfil), F4 e F5 (testes de paridade pelo caminho real do comando e do fallback do Windows: valem, mas são maiores que o resto e não mudam comportamento), F6, F8, F9 e F10 (endurecimento de leitura e de chave sem caso que mude o veredito hoje).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-09ed80e3ab5e4486, sob a regra de convergência): F1 (alto) — o digest do catálogo de bundles lê os bytes de cada registro, sob os limites da verificação completa, e um registro não regular ou acima do limite desliga o reuso (teste que reprova o código anterior). F2–F7 não citam requisito e ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-6f49a3ff615d25b0, sob a regra de convergência do mantenedor): shared-context-outside-audit — o contexto do cache é lido pela visão auditada do coordenador, e o catálogo de bundles entra por nome, tipo, tamanho, data e modo de cada registro, de modo que uma mudança depois da comparação chega à auditoria final; unverified-key-on-windows — no Windows o cache fica desligado, porque dono e ACL da chave não podem ser verificados; duplicate-replay-per-run — a R2 diz agora que cada leitura é repetida uma vez por passada, a do reaproveitamento e a de confirmação. Os demais médios e baixos ficam como follow-ups.
- 2026-12-05 (R5, unverified-performance-baseline): medição no commit publicado 403eac4d com o binário dele, em `.pose/reports/2026-12-05-check-reuse-timing.md`: em regime, 495 de 503 vereditos reaproveitados e o fechamento cai de 203,4 s (`--no-reuse`) para 180,5 s, com os mesmos achados; a execução que grava o registro custa 312,6 s, e a criação de `.pose/cache/` invalida uma vez as closures gravadas antes dela.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-8a839258f645625e): unbound-shared-catalogue — o contexto do cache inclui o digest de cada registro do catálogo de bundles; reuse-outside-audit — cada veredito reutilizado é confirmado por um segundo replay no fim do coordenador, e um insumo que mudou é verificado por inteiro; replay-follows-links — o replay de arquivo, stat, diretório e readlink passa por `os.Root` nas raízes autorizadas; key-trust-boundary — a chave só é usada se for arquivo regular, do usuário, fechado a outros, fora do projeto e não link; replay-git-authority — chaves de configuração exatas e opções que rodam programas recusadas; unbounded-cache-and-replay-io — leituras limitadas do objeto aberto, sem esperar FIFO, tipo do diretório conferido antes de abrir; lossy-stat-observations — o digest de stat tem tipo, permissões, tamanho, mtime e identidade (dev:ino) para todo tipo, e o errno; missing-parity-test — teste pelo gate de produção compara frio, quente, `--no-reuse` e insumo alterado; windows-test-config — o teste isola AppData; silent-cache-misses — `--timings` diz quantos vereditos foram reutilizados ou por que nenhum; docs-omit-cache-eligibility — a referência descreve as condições e o fallback. unverified-performance-baseline: medição nova no commit publicado, registrada em seguida.
- 2026-12-02: primeira medição sem ganho: o reuso estava desligado porque o check recebe `Files` nativos explícitos. Depois, todos os fechos eram recusados por tipos de observação não cobertos (`eval-symlinks`, `eval-parent-symlinks`, `readlink`); e gravar o registro dentro da operação mudou a listagem de `.pose/` durante a auditoria. Corrigidos. Medição no pose-dist, mesmo HEAD: `checkReviewCloseout` de 155,8 s para 2,6 s; `check --strict` de 228 s para 76 s; achados idênticos ao oráculo nas três execuções; 503 escopos e 32.513 leituras distintas no registro (32 MB). O teste do fecho achou que um item irrepetível com digest "unreplayable" validava; corrigido (D4). A suíte completa pediu a classificação de `.pose/cache/` como evidência derivada; feita. Entre commits: depois do commit do índice, nenhum veredito foi reaproveitado (`checkReviewCloseout` 161 s). Um commit muda 125 de 32.513 leituras, mas todos os 503 escopos leem `rev-parse --verify HEAD`; sem essa leitura, 378 de 503 continuariam valendo num commit sem reindexação. Como todos os escopos também leem os arquivos inteiros do índice (`delivery-integrity.json` e outros), que mudam a cada `pose index`, o reuso vale hoje para `check` repetido no mesmo estado. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — follow-ups N5 e N22 da rodada 14, rejulgados por mérito, corrigidos: o digest do stat compara os bits especiais, e uma prova que expira no relógio da operação limita o veredito.
- 2026-12-08 — follow-ups N6, N13, N19 e N24 da rodada 14, rejulgados por mérito, corrigidos: o veredito guarda o relógio em que foi julgado e um relógio anterior o verifica de novo; --timings diz por que nada foi reaproveitado ou mantido.
- 2026-12-08 — a referência da CLI descreve o limite do relógio de julgamento e os motivos em --timings.
- 2026-12-08 — follow-up N17 da rodada 14 corrigido: o digest do catálogo ignora um diretório terminado em .json, como a descoberta.
- 2026-12-08 — follow-up N16 da rodada 14 corrigido: o alvo de um readlink tem codificação própria, e um link para um nome missing não se confunde com um link ausente.
- 2026-12-08 — medium ClockInterval da rodada 15 corrigido: o veredito guarda o relógio do início da verificação, não um lido depois; um relógio que recua durante a verificação não grava veredito, e o reaproveitamento confere de novo após o replay que o relógio não ficou antes do julgamento (TestAVerdictKeepsTheClockItsVerificationBeganAt, que reprova sem a correção).

## 7. Final Report

### Delivered scope
Reaproveitamento do veredito de fechamento pelo fecho de leitura, com `--no-reuse` e a ADR.

### Files and modules changed
`pose-mcp/internal/pose/read_closure.go`, `internal/cli` (check, registro, ajuda), a referência da CLI e o `.gitignore`.

### Validation executed
Testes do fecho e do registro; medição contra o oráculo no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
Todo escopo lê `rev-parse --verify HEAD` e os arquivos inteiros do índice, então um commit seguido de `pose index` invalida todos os vereditos; o ganho é no check repetido no mesmo estado.

### Follow-ups
- [open] R2. The second pass precedes the ledger sweep, coordinator audit and later check phases. A scope-only input can change before the gate verdict without another replay (batch review round 14, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R3. Linux hashes the running image. Other cache-enabled hosts open the executable pathname, which can point to a replacement image (batch review round 14, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4. The parity fixture sets noReuse directly and calls one phase. It leaves dispatch, flag parsing, complete findings and exit status untested (batch review round 14, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Windows Go test contract. Key creation always declines on Windows, but privacy, round-trip and warm parity tests require a key or a hit (batch review round 14, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R1/R2. The stat digest drops setuid, setgid and sticky bits. The governed audit compares the full mode (batch review round 14, N5). Feito em 2026-12-08: o digest do stat inclui setuid, setgid e sticky (TestTheStatDigestKeepsTheSpecialBits, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2/R4. Only an upper clock bound is checked. After clock rollback a cached terminal verdict can survive a signed attested_at becoming future-dated (batch review round 14, N6). Feito em 2026-12-08: cada veredito grava o relógio em que foi julgado (schema 4) e não é reaproveitado por um run cujo relógio lê antes (TestAVerdictFromALaterClockIsVerifiedAgain, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3. Owner and mode checks accept macOS keys without establishing effective ACL privacy at admission or creation (batch review round 14, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/R4. Cache preflight reads the generation descriptor through the verdict coordinator. A nonregular descriptor marks it unknown before fallback, and full verification cannot clear that cache-only observation (batch review round 14, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Git replay permits entire subcommands with a denylist (batch review round 14, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] Directory replay uses a blocking open after a separate stat (batch review round 14, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] Key-directory validation and key access use separate pathname operations without a verified directory chain (batch review round 14, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The ADR describes next-action records, one pass and a directory-shaped path (batch review round 14, N12). Feito em 2026-12-08: a ADR descreve registros só de vereditos terminais, a segunda passada e o arquivo JSON do cache. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Cache publication failures are silent under timings (batch review round 14, N13). Feito em 2026-12-08: --timings diz por que nenhum registro foi mantido. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Eligible scopes capture and compact closures even when an unsupported host or empty context precludes publication (batch review round 14, N14). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The invalid-index fixture uses obsolete schema and lacks a MAC (batch review round 14, N15). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] A missing Readlink and a successful target named missing share the same encoding (batch review round 14, N16). Feito em 2026-12-08: o alvo de um link é codificado com o prefixo link:, separado da ausência (TestALinkToMissingIsNotAMissingLink, que reprova sem a correção); veredictos gravados antes apenas deixam de ser reaproveitados. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The catalogue digest rejects a directory ending in .json (batch review round 14, N17). Feito em 2026-12-08: um diretório é ignorado como na descoberta (TestCatalogueDigestReadsRecordBytes, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-inventory-reads-share-one-allowance] Directory results are retained in the replay memo without charging their bytes to the aggregate budget (batch review round 14, N18). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] An empty context returns without a miss reason even with timings enabled (batch review round 14, N19). Feito em 2026-12-08: um contexto vazio dá o motivo em --timings. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The benchmark builds an engine but calls bare pose (batch review round 14, N20). Feito em 2026-12-08: o roteiro do relatório compila o motor do commit e o chama pelo caminho. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fixture replayers open root descriptors without deterministic cleanup (batch review round 14, N21). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2. A consulted run proof expiring exactly at the operation clock is accepted by verification but contributes no horizon. The verdict can outlive the proof (batch review round 14, N22). Feito em 2026-12-08: uma prova que expira exatamente no relógio da operação limita o veredito àquele instante (TestAClaimEndingAtTheClockBoundsTheVerdict, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The trace fixture generates its expected digests with replay, permitting a production capture/replay mismatch to escape (batch review round 14, N23). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] A loaded cache emits only a count when every candidate misses on replay or time, leaving the timings reason absent (batch review round 14, N24). Feito em 2026-12-08: --timings conta os vereditos deixados de lado por leitura alterada e pelo relógio (TestTheVerdictCacheSaysWhyItReusedOrKeptNothing). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] Cache reads follow intermediate symlinks and can read outside the project (batch review round 14, N25). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] Cache publication validates the directory by path, then reopens it by path for staging and rename (batch review round 14, N26). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 (batch review round 12, N72). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R3 (batch review round 12, N73). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4 (batch review round 12, N74). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Windows Go test contract (batch review round 12, N75). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R2 (batch review round 12, N76). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 (batch review round 12, N77). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 12, N78). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The Git replay allowlist admits whole subcommands and excludes selected option spellings (batch review round 12, N79). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Directory replay uses a blocking open after a separate pathname stat (batch review round 12, N80). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Key directory resolution and key admission or creation are separate pathname operations (batch review round 12, N81). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The ADR describes a single replay per execution and a directory-shaped path (batch review round 12, N82). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Cache publication failures, including rename failures, are silent under timings (batch review round 12, N83). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Eligible scopes still capture and compact closures when the platform or context makes publication unavailable (batch review round 12, N84). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The invalid-index fixture is rejected on obsolete schema before bounds validation (batch review round 12, N85). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A missing readlink and a successful target named missing share one replay encoding (batch review round 12, N86). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A directory with a .json suffix disables the cache context even though the fresh catalogue skips it (batch review round 12, N87). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Directory replay retains names in its memo without charging them to the aggregate budget (batch review round 12, N88). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] An empty context yields no miss reason despite the timings promise (batch review round 12, N89). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The benchmark builds a binary but invokes bare pose (batch review round 12, N90). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fixture replayers that open directory descriptors lack deterministic cleanup (batch review round 12, N91). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The horizon drops a consulted run proof expiry equal to the operation clock (batch review round 12, N92). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The R2 trace test generates expected digests with replay itself (batch review round 12, N93). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/R4 (batch review round 12, N94). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2: confirmation precedes the ledger sweep and later check phases (batch review round 11, N51). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R3: on cache-enabled non-Linux systems, the executable pathname can identify a replacement binary while the previous image is still running (batch review round 11, N52). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4: the parity test injects noReuse and invokes a single phase (batch review round 11, N53). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Windows test contract: production refuses keys on Windows, while the privacy, round-trip and warm parity tests require successful key admission or reuse (batch review round 11, N54). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R2: the replay digest omits setuid, setgid and sticky mode bits that the governed audit compares (batch review round 11, N55). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4: replay checks only an upper time boundary (batch review round 11, N56). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: mode and owner alone cannot establish that a key is private on macOS with extended ACLs (batch review round 11, N57). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Constrain replay to audited forms (batch review round 11, N58). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use a nonblocking directory-only open with descriptor validation (batch review round 11, N59). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Anchor admission and creation to a verified directory (batch review round 11, N60). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Describe the two passes, terminal-only cache records and the JSON file location (batch review round 11, N61). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Emit a bounded publication outcome without including paths or key data (batch review round 11, N62). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Skip cache-only work once reuse and publication are known to be unavailable (batch review round 11, N63). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use an authenticated current-schema fixture to reach the bounds check (batch review round 11, N64). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Tag successful replay results separately from errors and test the distinction (batch review round 11, N65). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Match the fresh filter (batch review round 11, N66). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Charge or hash the retained names and types (batch review round 11, N67). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Report a bounded reason in timings (batch review round 11, N68). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Set an explicit path outside the clone and use it for every run and the version check (batch review round 11, N69). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Close each replayer deterministically with scoped cleanup (batch review round 11, N70). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Capture the first time after the inclusive expiry boundary and add a boundary test (batch review round 11, N71). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 final confirmation is inside the closeout phase (batch review round 9, N41). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R2 stat parity is broken (batch review round 9, N42). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R3 still permit engine misbinding on cache-enabled non-Linux platforms (batch review round 9, N44). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 omit the lower clock boundary (batch review round 9, N45). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The Windows Go test contract fails by construction (batch review round 9, N46). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 relies on a genuinely private MAC key (batch review round 9, N47). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Assign a bounded reason when context construction fails, and test the timing output (batch review round 9, N48). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use the same explicit binary path for all four runs and for the version check (batch review round 9, N49). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Close each fixture replayer with a scoped defer or test cleanup (batch review round 9, N50). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 requires confirmation at the end of the gate (batch review round 8, N20). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 and R3 require binding to the engine that verified the verdict (batch review round 8, N21). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4 requires test evidence through pose check --no-reuse (batch review round 8, N22). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The Windows test contract still fails as identified in R1-F5 (batch review round 8, N23). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The R1/R2 stat mismatch in R1-F6 remains: replay encodes Mode.Type and Mode.Perm separately, so a change in special mode bits can compare equal despite a changed audited observation (batch review round 8, N24). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R4 clock parity remains incomplete for R1-F7 (batch review round 8, N25). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3/R4 fallback can still change the gate independently of the non-JSON fix (batch review round 8, N26). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Decide reuse and capture eligibility before computing the context or retaining closures, with a bounded timings reason (batch review round 7, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Write a current-schema authenticated test record with an invalid item reference (batch review round 7, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Encode readlink success separately from errors and add a missing-versus-success regression (batch review round 7, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Permit only engine-produced read forms and enforce the root boundary at execution (batch review round 6, F8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Open a directory with appropriate platform flags and validate the opened descriptor (batch review round 6, F9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Bind key creation and reading to a verified private directory chain (batch review round 6, F10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Confirm reused scope inputs at the required final verdict boundary (batch review round 6, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Run the real check command path with and without the flag and compare the full findings and exit status (batch review round 6, F4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Test the Windows fallback and restrict hit-specific expectations to platforms that support reuse (batch review round 6, F5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use the same complete mode representation as the governed audit (batch review round 6, F6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The replay admits Git subcommand names and rejects selected options (batch review round 5, git-replay-authority). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The native context reads the policy and index descriptor with os.ReadFile without a type or size bound (batch review round 5, unbounded-cache-context). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A normal blocking open follows a separate directory Stat (batch review round 5, directory-replay-open-race). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The context hashes the pathname returned by os.Executable (batch review round 5, running-engine-identity). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The digest keeps Mode.Type and Mode.Perm but drops special mode bits that the normal governed audit compares using the full Mode (batch review round 5, lossy-stat-replay). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The parity test sets nativeChecker.noReuse directly and only calls checkReviewCloseout (batch review round 5, flag-parity-test-bypasses-cli). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The reproduction commands use relative profile destinations in the clone, while the report says it kept outputs outside the project (batch review round 5, benchmark-recipe-puts-output-in-clone). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fazer cada escopo ler só a sua fatia do índice e separar a ligação à revisão do HEAD da decisão, para o veredito sobreviver a commits que não tocam seus insumos (medido: 378 de 503 escopos sem a leitura do HEAD); casa com `pose-review-package-selection-decision-audit`. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Confirm the verdict after the ledger sweep and coordinator audit, so a scope input changed in that interval reaches it (batch round 19, N1002): waits because the next check verifies again from the changed input; the window is one run. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Bind the cache key to the executable that judged on non-Linux hosts, and verify effective ACL access to the key on macOS (batch round 19, N1003, N1006): waits because the cache is a reuse optimization keyed by a MAC; a replaced binary or a wider ACL widens who can forge a hit on the same machine, not across machines. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Make the parity, privacy and round-trip fixtures exercise the public flag, the complete findings and the exit status, decline keys on Windows in the fixtures, and reach index validation with the current schema (batch round 19, N1004, N1005, N1012): waits because these are test-coverage gaps over behavior other tests cover. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Keep the cache-only generation preflight out of the verdict coordinator, so a nonregular input cannot add a closeout finding during fallback (batch round 19, N1007): waits because the finding it adds is a refusal, not a false pass. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Replace the Git subcommand denylist of the replay by an allowlist, open replayed directories without blocking, verify the key directory's ancestor chain, and open the sealed reader and publisher by descriptor (batch round 19, N1008, N1009, N1010, N1017, N1018): waits because each needs a local attacker with write access to the instance or cache; they are hardening of a cache whose miss is always safe. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Skip closure capture when publication is unavailable, charge the replay memo's names and types to the byte budget, and say why an authenticated cache gave zero hits (batch round 19, N1011, N1013, N1019): waits because they are cost and diagnostics, not correctness. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pin the version check in the timing recipe, close replay descriptors in the fixtures, and derive the mutation fixture's expected digests from capture, not replay (batch round 19, N1014, N1015, N1016): waits because they are report and fixture hygiene. (owner:@pose-maintainers crit:low review:2027-01-31)
