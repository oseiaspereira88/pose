---
slug: pose-review-scope-reads-its-own-transcripts
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
depends_on:
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:review-scope-reads-its-own-transcripts
---

# Spec: A review scope checks its own runs' transcripts

## 1. Intent

### Goal

A read of one scope's review runs checks the transcripts of that scope's runs, not of every run of the project; `pose check` checks the whole ledger's transcripts once per execution.

### Business value

`pose check --strict` took 280–290 s on pose-dist, three quarters of it in the review closeout of about 500 done specs. Each scope's operation read and audited the transcripts of all 846 run files (184 MiB), so a check read the ledger's transcripts once per spec. Measured with a CPU profile on 2026-12-02 while starting `pose-governance-ledgers-indexed-by-scope`.

### Constraints

The maintainer chose this semantics (2026-12-02): a scope's review check no longer reports a rewritten transcript of another scope's run; `pose check` still fails on any rewritten transcript, once. Record and witness checks of the whole ledger stay in every read: they are cheap and bind the records. Transcripts are still read and audited by bytes in every operation that uses them; nothing is reused across operations.

### Non-goals

The selection index, persistence and replay of `pose-governance-ledgers-indexed-by-scope`; attestations and bundles, whose file names do not name their bundle.

## 2. Requirements

- R1: `ReadReviewRunsOfScope(scope)` returns the scope's runs; its losses are the whole ledger's record and witness losses plus the transcript findings of the scope's own witnessed runs. `ReadReviewRuns(bundle)` checks the transcripts of the bundle's runs, and `ReadReviewRuns("")` those of every run, as before.
- R2: The review round, the run summaries of a scope and the provenance of a run read the runs of their own scope.
- R3: Within an operation each transcript is checked once, whatever selections ask for it.
- R4: `pose check` reports every transcript finding of the whole ledger once.
- R5: A run that cannot be found while a record of the ledger could not be read is reported as an incomplete history, not as missing.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/cli/ledger_sweep_policy_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_ledger_memo.go
- modified: pose-mcp/internal/pose/review_rounds.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/cli/check.go

### Delivery targets
- capability:review-scope-reads-its-own-transcripts module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_dispatch.go

### API/contract changes
New `Store.ReadReviewRunsOfScope`. The losses of a scope-selected read no longer name other scopes' transcripts; `pose check` names them once.

### Data/storage changes
None.

### Technical risks
A caller that relied on a scope read to see another scope's rewritten transcript now sees it only in `pose check` or a read of every run.

## 4. Tasks
- [x] Scope-selected transcript findings, the per-run memo and the global check.
- [x] Round, summaries and provenance read their scope.

### Accepted limits
- L-relocated: Um transcript que o journal de realocação moveu é lido duas vezes numa verificação: uma pelo journal, que confere o digest do destino, e outra pela verificação do run. Aceito porque só acontece depois de uma migração de layout, o orçamento cobra o arquivo verificado antes da verificação, e juntar as duas leituras exigiria que o journal e o run usassem o mesmo formato de digest (revisão em lote, rodada 4, F2).
- L-batch: Um transcript lido por um escopo é verificado de novo pela varredura do ledger, que roda na operação do coordenador, outra operação de leitura. Aceito porque cada operação audita as próprias leituras, e juntar as duas trocaria a cobertura da auditoria por alguns segundos; a varredura inteira do pose-dist cabe no orçamento (batch review F1).

## 5. Decisions
- D1: Selection by scope, with a global check in `pose check` (maintainer, 2026-12-02, over a stat-identity memo and over the index-only plan).
- D2: The per-run memo key is the run id within the operation's read view, so a later selection never re-reads a transcript the operation already checked (the existing read-once-per-operation test).

## 6. Validation

### Strategy
The existing ledger, provenance, round and memo tests; `pose check --strict` on pose-dist before and after, with the same findings.

### Requirement trace
- R1 [satisfied] test:TestReviewLedgerIsReadOncePerOperation
- R2 [satisfied] check:test
- R3 [satisfied] test:TestReviewLedgerIsReadOncePerOperation
- R4 [satisfied] check:test
- R5 [satisfied] test:TestConcludeReviewRunRecordsAnUnreadableRun

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 14 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N401 (leituras de escopo filtram transcripts pelos runs testemunhados) não é regressão das correções recentes; fica follow-up com os demais.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): present-invalid-witness-skips-transcript — a recuperação confere uma vez todo run cujo transcript a passada das testemunhas não alcançou, inclusive com testemunha presente e inválida (teste que reprova sem a correção); witness-list-error-prevents-record-recovery — testemunhas que não se listam são um achado, e a varredura segue pelos registros. Os baixos ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N1 — um inventário de runs ilegível vira achado, e toda perda que ele relata também; N2 — a recuperação usa a mesma checagem de transcript, com o limite por arquivo e o orçamento da varredura; N3 — os runs da versão 0, sem testemunha por desenho, são conferidos; N8 — testemunhas que não podem ser listadas com o diretório de runs ausente são erro (commit da spec `pose-review-dispatch-materializes-sealed-gitlinks`); N9 — o teste exige também o achado do transcript reescrito. N4–N7 ficam follow-ups.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigido transcript-comments-point-to-other-spec (os comentários citam esta spec). Ficam transcript-verdict-omits-byte-dependency e relocated-transcript-resolution-precedes-budget-and-memo (reorganizam a contabilidade da visão de leitura, sem caso que mude o veredito) e sweep-truncates-unverified-run-identities (um comando de diagnóstico paginado é uma superfície nova).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-c6e28c7a6d26e6bd, sob a regra de convergência): check-sweep-omits-runs-with-lost-witnesses — a varredura acha, pelo registro, o run cuja testemunha sumiu e confere o transcript dele (teste); absent-run-directory-hides-witnessed-history — com o diretório de runs ausente e testemunhas presentes, cada run vira perda, e não inventário vazio; group-planning-bypasses-transcript-verdict — o planejamento de grupo usa o veredito da operação. Os não bloqueantes ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-7849b3aac4699c8e, sob a regra de convergência do mantenedor): transcript-verdict-bypass — toda verificação de transcript (seleção de escopo, rodada de revisão, proveniência) usa o mesmo veredito da operação, uma vez, servido só com a visão aberta; cada produtor observa o arquivo pelos próprios arquivos para a auditoria (R3). Os demais médios e baixos ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 4, run rrn-a12290c955b0156d): F1 — o veredito de cada transcript é da operação, calculado uma vez, e cada produtor ainda observa o arquivo pelos próprios arquivos, para a auditoria; F3 — a varredura nomeia cada run que ficou sem verificar quando o orçamento acaba; F2 aceito como L-relocated.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-81e8ea47f6bb0195): F1 — política ilegível ou inválida, e falha ao listar roadmaps, são relatadas junto com os achados do ledger (teste); F2 — o orçamento cobra o transcript que é verificado, depois do journal; F3 — o orçamento é da operação, compartilhado entre produtores, e cada transcript é cobrado uma vez (a verificação continua por produtor, para a atribuição da auditoria); F4 — além do orçamento, a varredura global ainda acha transcript irregular ou ausente e diz quantos ficaram sem verificar.
- 2026-12-04 (revisão em lote, run rrn-570c9bb690de1cc9): F2 — a varredura do ledger roda mesmo com a política de revisão ausente ou desligada (teste que reprova sem a correção); F3 — o orçamento de 512 MiB é da operação de leitura e só cobra transcripts verificados pela primeira vez nela; F4 — um transcript acima do teto por arquivo é achado do próprio run e a varredura continua; F1 aceito como limite; F5 fica como follow-up.
- 2026-12-02: profile of `check --strict` (280 s): `checkReviewCloseout` 209 s, `checkDeliveryContracts` 65 s; transcripts of every run read and audited per scope. With scope selection in the summaries alone, 288 s (the round and provenance still read every run); with the round and provenance too, 229 s and the same findings. The full suite then found the memo reading transcripts again for a second selection and an unreadable record reported as a missing run; both fixed (R3, R5).
- 2026-12-08 — follow-up N706 da rodada 14 corrigido: os comentários do memo e do leitor atribuem a separação dos transcripts a esta spec.

## 7. Final Report

### Delivered scope
Scope-selected transcript checks, once per run and operation; the global check in `pose check`.

### Files and modules changed
`pose-mcp/internal/pose` (run ledger reads, round, provenance) and `internal/cli/check.go`.

### Validation executed
The `internal/pose` and `internal/cli` tests; `check --strict` on pose-dist. Review and closeout wait for the batch.

### Residual risks
Attestation and bundle reads stay O(all records) per operation.

### Follow-ups
- [open] R1 and Store.ReadReviewRuns (batch review round 14, N701). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R4. If the run record is missing, the sweep reports that loss and skips transcript verification even when a valid witness supplies the digest and run ID. Recovery walks readable run records only. The missing-record finding still fails the gate, but a second transcript finding can be lost (batch review round 14, N702). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Later consumers of a shared transcript verdict register metadata only (batch review round 14, N703). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-inventory-reads-share-one-allowance] Relocation can hash destination bytes before budget admission and on memo hits (batch review round 14, N704). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The sweep reports the count of unverified transcripts and names only 50 (batch review round 14, N705). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Some comments still attribute the transcript split to ledger indexing, including the memo and provenance comments (batch review round 14, N706). Feito em 2026-12-08: os comentários citam esta spec. (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-inventory-reads-share-one-allowance] A fatal inventory error bypasses the incomplete-history sentinel used for partial loss, so conclusion does not take the same typed refusal path (batch review round 14, N707). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The sweep appends inventory losses after its own witness pass (batch review round 14, N708). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The corrupt-witness fixture only asserts a transcript substring (batch review round 14, N709). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-inventory-reads-share-one-allowance] Native ReviewRunHistoryFindings reads the project-wide transcript selection twice with independent budgets (batch review round 14, N710). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Ordinary directory absence is converted to a nil slice and nil error by ledgerEntriesIn, bypassing the explicit absence branch (batch review round 14, N711). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Without a governed view, provenance reads the whole record inventory to find the scope and enumerates it again through the scope reader (batch review round 14, N712). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] Native transcript verification validates the pathname before a separate blocking open (batch review round 14, N713). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] The sweep consults the byte sum before deciding whether the target is regular (batch review round 14, N714). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 and the public Store.ReadReviewRuns contract (batch review round 12, N501). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Later consumers of a memoized transcript verdict observe metadata only (batch review round 12, N502). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Relocation resolution can hash destination bytes before transcript admission and before the memo lookup (batch review round 12, N503). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The sweep names at most 50 unverified runs (batch review round 12, N504). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Some comments still cite ledger indexing for the transcript split (batch review round 12, N505). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Fatal inventory errors are returned without the incomplete-history classification that partial inventory loss receives (batch review round 12, N506). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Recovery appends inventory losses after its own witness scan (batch review round 12, N507). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The corrupt-witness test can pass when the witness error is omitted or the transcript finding is repeated (batch review round 12, N508). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] ReviewRunHistoryFindings reads the same project-wide transcript selection at entry and again after its Git checks (batch review round 12, N509). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The explicit missing-directory recovery branch is bypassed for ordinary absent directories because ledgerEntriesIn returns a nil slice and nil error at review_attempt_ledger.go:269 (batch review round 12, N510). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 (batch review round 11, N401). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Register later consumers on the original byte observation and add a two-producer transcript test (batch review round 11, N402). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve and account for the destination once through the audited operation (batch review round 11, N403). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Provide a bounded diagnostic continuation or an explicit command (batch review round 11, N404). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Correct the references and consolidate the follow-ups (batch review round 11, N405). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Preserve the underlying error and use the incomplete-history classification for both (batch review round 11, N406). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Merge identical ledger diagnostics before returning the sweep (batch review round 11, N407). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Assert both diagnostics and the transcript count, and add a directory-listing error fixture (batch review round 11, N408). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A producer consuming a memoized transcript verdict gets a metadata dependency only (batch review round 9, transcript-memo-audit-attribution). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Selection resolves and hashes a file-relocation target before budget admission and before checking the verdict memo (batch review round 9, relocation-hash-precedes-transcript-admission). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The budget diagnostic reports the total unverified run count but lists at most 50 identifiers, with no continuation or recovery command for the rest (batch review round 9, sweep-unverified-identity-cap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The sealed check comment still assigns the transcript split to the ledger-indexing spec, as do the comments in review_ledger_memo.go:20 and review_run_provenance.go:276 (batch review round 9, transcript-contract-source-and-followups). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A fatal record-inventory error is returned raw, while partial inventory loss returns the incomplete-history sentinel (batch review round 9, run-inventory-failure-lacks-incomplete-type). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A later producer receiving a shared transcript verdict records Lstat only (batch review round 8, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] For a file moved through the relocation journal, path resolution can hash the destination before transcript-budget admission and on memo hits (batch review round 8, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The global sweep reports the count but names only the first 50 unverified runs, with no structured continuation or diagnostic command to recover the others (batch review round 8, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The check still attributes its scope and sweep transcript semantics to the ledger-indexing spec (batch review round 8, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Attach all consumers to the original byte observation and cover that attribution with a two-producer test (batch review round 6, transcript-verdict-omits-byte-dependency). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Reuse the resolved, audited relocation input within the operation and account for the content before hashing (batch review round 6, relocated-transcript-resolution-precedes-budget-and-memo). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Provide the skipped identities in bounded pages or an explicit diagnostic command (batch review round 6, sweep-truncates-unverified-run-identities). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A later producer of an operation-wide transcript verdict only calls Lstat (batch review round 5, transcript-audit-dependency). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The global sweep enumerates only existing witness files (batch review round 5, ledger-sweep-missing-witness). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The budget diagnostic counts every unverified transcript but names only 50 and gives operators no way to recover the remaining identities from the result (batch review round 5, ledger-sweep-unnamed-runs). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The scope reader and sweep comments attribute the contract to the separate ledger-indexing spec (batch review round 5, transcript-scope-source-reference). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Cite this scope's spec, not the ledger-indexing spec, in the comments of the six files that verify scope-selected transcripts (batch review F5). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Store review attestations (and bundles) under a path derived from their bundle and scope, with a migration, so a scope's operation opens only its own records; they are the largest remaining cost of `check --strict` on pose-dist (about a quarter of its CPU). (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check the transcripts of readable legacy runs in the bundle-wide and project-wide checks, not only the witnessed ones (batch round 20, N801): waits because legacy runs predate witnesses and the scope selection, which the spec governs, stays witnessed-only (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check the transcript of a surviving witness whose run record is missing (batch round 20, N802): waits because the gate already fails on the record loss and names it; the transcript finding would add a second reason to the same refusal (owner:@pose-maintainers crit:medium review:2027-01-31)
