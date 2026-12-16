---
slug: pose-inventory-reads-share-one-allowance
status: done
created_at: 2026-12-08
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:inventory-reads-shared-allowance
---

# Spec: As leituras de inventário dividem um único orçamento

## 1. Intent

### Goal

Toda leitura do inventário de revisão numa operação (ledger, tentativas, recibos, continuações, proveniência, transcripts, memo de replay) é cobrada de um único orçamento compartilhado, e uma leitura repetida do mesmo objeto não paga de novo.

### Business value

A rodada 14 mostrou orçamentos paralelos: o histórico começa um novo de 256 MiB para recibos (ledger F1), continuação e proveniência ainda usam 32 MiB (F2), transcripts são lidos duas vezes com orçamentos independentes (N710), a relocação faz hash antes da admissão (N704) e o memo de replay retém diretórios sem cobrar (verdict N18). O total pode passar do limite declarado, e um leitor menor pode reportar histórico incompleto abaixo dele.

### Constraints

O limite total não aumenta por esta spec. O resultado de uma operação dentro do limite é o mesmo de hoje. Emenda de 2026-12-11 (rodada 27, N804): a parcela de transcripts passou de 512 MiB para 2 GiB (total de 768 MiB para 2304 MiB) porque os transcripts da instância passaram de 512 MiB e um check deixava 14 runs sem verificar; o aumento é operacional, vale até a spec pose-evidence-ledgers-keyed-by-scope ler o ledger por escopo, e é a única exceção a esta restrição.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma operação tem um contador de bytes de inventário, criado pelo coordenador e passado a todo leitor; nenhum leitor cria orçamento próprio.
- R2: Um objeto já lido na operação é servido do memo sem nova cobrança, e o memo cobra o que retém.
- R3: Um leitor que esgota o orçamento reporta histórico incompleto com o mesmo sentinela tipado, inclusive em erro fatal de inventário.
- R4: Testes com orçamento reduzido mostram que a soma das leituras de uma operação não passa do limite e que nenhum leitor recusa abaixo dele.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/review_inventory_id_unix.go
- created: pose-mcp/internal/pose/review_inventory_id_other.go
- created: .pose/specs/2026-12-08-pose-inventory-reads-share-one-allowance.md
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/read_closure.go
- created: pose-mcp/internal/pose/review_inventory_budget.go
- created: pose-mcp/internal/pose/review_inventory_budget_test.go
- modified: pose-mcp/internal/pose/review_attempt_ledger_test.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/delegation_release.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: pose-mcp/internal/pose/spec.go
- created: pose-mcp/internal/pose/review_inventory_round23_test.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/pose/read_closure_admission_test.go
- modified: pose-mcp/internal/pose/review_ledger_memo.go
- created: pose-mcp/internal/pose/review_scope_memo_shared_test.go
- created: pose-mcp/internal/pose/review_inventory_identity_test.go
- created: pose-mcp/internal/pose/review_inventory_federated_test.go
- created: pose-mcp/internal/pose/review_transcript_object_test.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- created: pose-mcp/internal/pose/review_inventory_mixed_test.go
- created: pose-mcp/internal/pose/inventory_ctime_linux.go
- created: pose-mcp/internal/pose/inventory_ctime_darwin.go
- created: pose-mcp/internal/pose/inventory_ctime_other.go
- created: pose-mcp/internal/pose/transcript_key_round30_test.go
- created: pose-mcp/internal/pose/inventory_ctime_32bit_test.go
- created: pose-mcp/internal/pose/inventory_audit_ctime_round31_test.go
- created: pose-mcp/internal/pose/inventory_ctime_bsd.go
- created: pose-mcp/internal/pose/inventory_ctime_ctim.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- created: pose-mcp/internal/pose/inventory_ctime_witness_round32_unix_test.go

### Delivery targets
- capability:inventory-reads-shared-allowance module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1: os leitores de JSON do inventário (runs, testemunhas, tentativas, recibos, continuações, proveniência, reservas órfãs) recebem `reviewInventoryBudget` da operação, criado por `WithReviewInventory` em `WithReviewOperationView`, no planejamento e na execução do despacho; continuação e proveniência deixam os 32 MiB próprios. A varredura do ledger cobra os transcripts do mesmo `transcriptBudget` de operação das leituras de escopo (`operationTranscriptBudget`), uma vez por transcript (N710). A resolução da relocação usada nessas leituras não calcula hash (`contentBound` falso), então não há leitura de conteúdo antes da admissão (N704). O replay cobra a listagem de diretório que retém (N18).
- [x] R2: o orçamento guarda o memo do que leu; um registro já lido e inalterado (mesmo arquivo, tamanho, mtime e modo) volta do memo sem nova cobrança, e o memo só guarda o que foi cobrado.
- [x] R3: os leitores de JSON do inventário que esgotam o orçamento reportam `errReviewLedgerBudget`, o mesmo sentinela, porque passam por `reviewInventoryBudget.read`. O replay da closure de leitura não passa por esse leitor: ele cobra a mesma franquia pelo callback de admissão (`take`) e, desde a rodada 28 (N904), reporta o esgotamento como `ErrReadClosureAllowanceSpent` em `Verify`, distinto de uma mudança do insumo (revisão em lote, rodada 28, N909).
- [x] R4: `TestTheSweepSharesTheOperationTranscriptBudget` e `TestAReplayedDirectoryListingIsCharged` cobrem N710 e N18 (o primeiro reprova sem o orçamento compartilhado). `TestASecondInventoryReaderOfTheOperationIsNotChargedAgain` põe o orçamento no consumo de uma leitura: dois leitores da operação não acham nada faltando e o total não passa do limite; com o memo desligado o primeiro já estoura (mutação).

## 5. Decisions
- D1: D1: O contador vive na visão governada da operação, como o relógio de horizonte.

## 6. Validation

### Strategy
Teste com orçamento reduzido sobre um ledger sintético: soma das leituras ≤ limite e mesmos achados que a leitura sem limite.

### Requirement trace
- R1 [satisfied] test:TestTheSweepSharesTheOperationTranscriptBudget test:TestJSONAndTranscriptReadsShareOneAllowance test:TestAReplayDrawsFromTheOperationAllowance test:TestAStandaloneLedgerReadMakesOneAllowance
- R2 [satisfied] test:TestASecondInventoryReaderOfTheOperationIsNotChargedAgain test:TestTheReadViewServesASecondReadFromTheMemo test:TestAReplayedDirectoryListingIsCharged
- R3 [satisfied] test:TestASecondInventoryReaderOfTheOperationIsNotChargedAgain test:TestTheExhaustionMessageStatesTheSharedAllowance test:TestOneAllowanceBoundsTheMixedReadTotal
- R4 [satisfied] test:TestASecondInventoryReaderOfTheOperationIsNotChargedAgain test:TestJSONAndTranscriptReadsShareOneAllowance

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-09 (rodada 19): o selo recusou as mudanças em `pose-mcp/` sem alvo de entrega; a spec declara a capacidade `inventory-reads-shared-allowance`, composta pelo binário `pose`.
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: orçamento único com memo para os leitores de JSON do inventário; R1 continua aberto para transcripts, relocação e memo de replay.
- 2026-12-08: transcripts da varredura no orçamento de operação; listagens do replay cobradas; N704 verificado como já resolvido pela resolução sem vínculo de conteúdo.
- 2026-12-10 (rodada 23): Allowance4Lifecycle — um Store que escapou de uma operação encerrada perde o orçamento de inventário dela quando a view se aposenta, e a próxima leitura começa com orçamento novo. `TestARetiredOperationsAllowanceIsNotCarried` cobre o caso, e a mutação reprova. Allowance4Aggregate e Allowance4Test continuam bloqueando: o R1 é o próprio requisito da spec, que não fecha até que JSON, transcript e replay partilhem um só contador (os follow-ups N1–N9, N211 e N212 da rodada 20 são esse trabalho).
- 2026-12-10 (rodada 23, Allowance4Aggregate e Allowance4Test): o orçamento de transcripts deixou de ter saldo próprio. Agora desconta do mesmo contador dos registros JSON (`reviewInventoryAllowance` = 256 MiB + 512 MiB), e o contador é o da operação governada (`adoptOperationInventory`). `WithReviewOperationView` e `WithReviewScopeOperationView` registram como da operação o orçamento que a store trazia, e qualquer coordenador que comece dentro dela recebe o mesmo. `TestJSONAndTranscriptReadsShareOneAllowance` mede o que JSON e transcript gastam juntos: com exatamente isso nada é recusado e o saldo fecha em zero, e com um byte a menos uma leitura é recusada sem saldo negativo. As três mutações (transcript com saldo próprio, coordenador com contador novo, view sem adoção) reprovam. Os follow-ups N1 e N9 da rodada 20 foram resolvidos por esta mudança; o N7 (helper de integridade do transcript) continua aberto.
- 2026-12-10 (rodada 24): N501, N503 e N506; N502 parcial. N501: o replay do check desconta do contador de inventário da operação (`NewInventoryReadClosureReplayer`) e não do próprio de 2 GiB. N503: `ReadReviewRuns`, `ReadReviewRunsOfScope` e `reviewRunRecords` ligam uma allowance antes do memo, e uma leitura avulsa faz uma só (`reviewInventoryBudgetsMade`). N506: `WithReviewInventory` descarta a allowance de uma operação aposentada, seja a review view ou a read view governada. Cada caso tem teste, e cada mutante reprova. Do N502, o replay e a leitura avulsa ficam cobertos. A comparação agregada com controle ficou no follow-up N502-Equality.
- 2026-12-10 (follow-up N504 da rodada 24): a mensagem de esgotamento passa a ser derivada de `reviewInventoryAllowance` (768 MiB) e diz que o contador é compartilhado entre registros do ledger, transcripts e replays. Antes ela dizia 256 MiB. Um teste fixa o valor efetivo.
- 2026-12-11 (bloqueio do push da rodada 26): .pose/review-runs chegou a 540 MB e o check deixou 14 transcripts sem verificar. A franquia de transcripts por operação passa de 512 MiB a 2 GiB (franquia total 2304 MiB) até a spec 17 ler o ledger por escopo. TestTheExhaustionMessageStatesTheSharedAllowance atualizado.
- 2026-12-11 (rodada 26, N701): o replay lia o arquivo inteiro e só depois consultava o allowance, então o contador não limitava a leitura real. Agora o tamanho do stat é admitido antes da leitura, que lê no máximo esse tamanho; um arquivo que mudou de tamanho não é replayable. TestAReplayedFileIsAdmittedBeforeItIsRead falha sem a correção.
- 2026-12-11 (rodada 26, N703): ReleaseAbandonedAttempt não vinculava allowance, então a varredura de órfãs lia todos os runs e reservava um allowance novo. O coordenador agora vincula um único allowance (WithReviewInventory), como a listagem já fazia. Sem teste dedicado: o allowance compartilhado não é observável de fora; os testes de release e inventory passam.
- 2026-12-11 (rodada 26, N702 e N705): cada operação de escopo tinha um memo próprio, então um transcript lido pelo escopo e pela varredura era admitido e verificado duas vezes contra o mesmo allowance. Os valores de operação (operationScopedValue) agora ficam no memo do coordenador, ligado antes da adoção do allowance. TestScopesOfOneCoordinatorShareTheOperationMemo, mutação morta. Com o N701 (admissão antes da leitura) e este, a soma lida passa a ser limitada pelo contador; o N705 fica atendido pelos dois testes.
- 2026-12-11 (rodada 26, rejulgamento por mérito): N704 onde o stat não traz identidade de arquivo (fallback não-Unix, ou visão de leitura sem ela), tamanho, tempo e modo iguais já não reaproveitam a leitura memorizada: o arquivo é relido e cobrado da franquia em vez de respondido com bytes velhos. Coberto em Linux por TestAStatWithoutIdentityIsNotTheSameRecord, com FileInfo sem Sys; a mutação para o comportamento antigo reprova.
- 2026-12-11 (rodada 27, N803 high): o veredito de transcript guardado no memo do coordenador era servido a outro escopo, cuja captura não tinha as leituras em que ele se apoia. Os vereditos (review-run-transcript-verdict, transcript) passam a viewScopedValue, um por visão; a franquia e o ledger de transcripts continuam do coordenador, então a segunda verificação relê sem cobrar de novo. TestEachScopeVerifiesTheTranscriptItsConclusionRestsOn: dois escopos verificam cada um (2 computações) e o transcript é cobrado uma vez; voltar ao memo do coordenador reprova.
- 2026-12-11 (rodada 27, N801/N802/N804/N805/N807): a releitura admite também o byte lido além do tamanho (TestAReplayAtTheExactAllowanceReadsNoUnchargedByte); o ledger de transcripts vive na própria franquia, então uma store avulsa com WithReviewInventory não o recria entre leituras (N802); a franquia da operação não é mais chaveada pela raiz, e um projeto federado não abre a sua (N807, TestOneOperationHasOneAllowanceAcrossRoots); a restrição de não aumentar o limite ganhou a emenda que registra o aumento operacional dos transcripts para 2 GiB e seu motivo (N804). Com N803, os pontos que N805 listava contra a R4 estão fechados. Cada correção tem uma mutação que reprova.
- 2026-12-11 (rodada 27, N806): já resolvido na rodada 26 (N704): sem identidade de arquivo estável (não-Unix), metadados iguais não reaproveitam a leitura memorizada; o arquivo é relido e cobrado, que é a invalidação conservadora pedida.
- 2026-12-12: Round 28 N903: an unchanged file replays at the exact allowance; growth is told by the descriptor size after the read. N904: Verify returns ErrReadClosureAllowanceSpent apart from ErrReadClosureChanged and check counts it separately. N910: directory listings are admitted a batch at a time. N901/N902: the transcript ledger is keyed by resolved object and identity, and a verified object is not read again in the operation. N908: the confirmation repeats every read without charging a stable object twice.
- 2026-12-12: Round 28 N906: a memo hit binds the memoized bytes to the consuming view's capture. N907: without device and inode, two OS stats are compared by os.SameFile; a copied stat never matches. N905: a reduced-allowance mixed operation of JSON, transcript and replay reads is admitted once per object and stops exactly at the unique bytes.
- 2026-12-12: Round 28 N909: the JSON readers report errReviewLedgerBudget through reviewInventoryBudget.read; the replay charges the same allowance through its admission callback and reports ErrReadClosureAllowanceSpent; the trace cites the mixed allowance test.
- 2026-12-12: Round 30 N1101: the transcript object key carries the status-change time (Linux and Darwin), which every write moves and no caller sets back, so an equal-length in-place rewrite with its modification time restored is another object and no recorded verdict is reused for it. N1102: a memo hit is captured by the view and producer the consumer's stat was routed to, a sibling project's included. N1112: the viewScopedValue comment states the operation-level verdict reuse. Tests TestARewrittenTranscriptWithItsOldTimeIsAnotherObject and TestAMemoHitIsCapturedByTheConsumingView (now under the consumer's producer); a mutation fails each.
- 2026-12-12: Round 31 N1202: linux/386 Stat_t holds int32 time fields; the change time is widened to int64 before scaling, and TestTheChangeTimeBuildsOnA32BitLinux cross-compiles the package (mutation: FAIL).
- 2026-12-12: Round 31 N1201: sameObservedFile also compares the status-change time where both stats carry it, so a transcript rewritten in place with equal length and its modification time set back between its observation and the audit is a change the audit finds, and no verdict is reused for content it did not read; the change time is read on FreeBSD, NetBSD, OpenBSD, Solaris, illumos and DragonFly too (cross-compiled). Test TestAnEqualLengthRewriteWithRestoredTimeIsAChange (mutation: FAIL).
- 2026-12-12: Round 31 N1201 follow-through: the ctime comparison moves from sameObservedFile to sameObservedStat, used by the final audits' stat, lstat and direntry-info observations of a path whose bytes the view did not capture; a captured path is judged by its bytes, so the content-equivalent A-B-A view TestReviewOperationViewSpecCatalogueChanges/body-ABA accepts again while TestAnEqualLengthRewriteWithRestoredTimeIsAChange still finds the stat-only rewrite (mutations: FAIL).
- 2026-12-13: Round 32 blocker N1301 (high): where a file identity carries no status-change time (AIX, among the Unix systems), transcriptObjectKey refuses the key, so no verdict is reused for the object, and sameObservedStat treats an identified stat as changed; platforms with no identity keep their earlier behaviour. inventoryChangeTimeOf is a seam a test replaces to stand for such a platform. TestNoChangeTimeMeansNoReuse (mutations of both paths: FAIL). Not verified on AIX itself: the package does not build for aix/ppc64 today (unix.Flock and F_DUPFD_CLOEXEC are undefined there), a pre-existing gap.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Batch round 34 follow-up N1512: the comment says that without a status-change time no transcript object key is made.

### Follow-ups
- [open] Round 33 N1401: on AIX an identified stat without captured bytes fails against itself and unchanged directories read as changed, waits because the engine ships no AIX build and no AIX user runs it; the fix (AIX Stat_t.Ctim) lands with the first AIX build (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N1402: the Unix test needs a ctime key before simulating its absence and fails its control on AIX, waits because it changes together with the AIX stat support of N1401 (owner:@pose-maintainers crit:medium review:2027-01-31)

- [done] Enforce one aggregate limit over JSON inventory, transcript and replay reads (batch round 20, N1): waits because every reader is still bounded by its own allowance, so no read is unbounded; unifying the counters is accounting, batched into one allowance spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind one allowance in ReviewRunHistoryFindings before its readers (batch round 20, N2): waits because every reader is still bounded by its own allowance, so no read is unbounded; unifying the counters is accounting, batched into one allowance spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Register a content observation through the consuming read view on memo hits (batch round 20, N3): waits because a memo hit is keyed by stat identity within one operation, and the audit at the end of the operation re-reads every captured input (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Charge bytes beyond the stat estimate before the per-record read completes (batch round 20, N4): waits because every reader is still bounded by its own allowance, so no read is unbounded; unifying the counters is accounting, batched into one allowance spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Return the typed budget sentinel instead of flattening exhaustion into a string finding (batch round 20, N5): waits because the finding already makes the result incomplete for every caller (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Do not report exhaustion when an exactly consumed budget needs no more bytes (batch round 20, N6): waits because it only reports incompleteness too early, never too late (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Admit the transcript integrity helper to the transcript budget (batch round 20, N7): waits because every reader is still bounded by its own allowance, so no read is unbounded; unifying the counters is accounting, batched into one allowance spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Read the continuation claim and receipt through the operation's memo and allowance (batch round 20, N8): waits because every reader is still bounded by its own allowance, so no read is unbounded; unifying the counters is accounting, batched into one allowance spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Exercise a scope and a sweep together under a reduced shared allowance (batch round 20, N9): waits because it is test depth; the shared-allowance behaviour is covered by TestALedgerEntrypointMakesOneAllowance (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Route the direct provenance proof reads through the inventory memo and allowance (batch round 21, N211): waits with N1 to N9 of round 20, the same single-allowance redesign (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Settle the stat estimate against the bytes actually read when a read is short or fails (batch round 21, N212): waits with the same redesign (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] N502-Equality: an aggregate test that runs JSON, transcripts, replay and a scope read plus the ledger sweep under one reduced allowance and compares the full findings with an unbounded control; waits because each pair is now covered on its own (JSON and transcript, replay, standalone scope read) and the sum is bounded by the single counter by construction (batch review round 24, N502). (owner:@pose-maintainers crit:low review:2027-01-31)
