---
slug: pose-index-streamed-budget-follows-history
status: done
created_at: 2026-12-03
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 4
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:index-streamed-budget
---

# Spec: O índice não relê o histórico a cada geração

## 1. Intent

### Goal

O `pose index` do pose-dist volta a fechar: a leitura transmitida dos patches de todos os commits com trailer cabe no orçamento da visão de leitura governada.

### Business value

Em 2026-12-03 o `pose index` parou com "Git streamed output exceeded the read-view streamed byte budget" (8 GiB), depois de dezenas de commits de registro de rodadas de revisão atribuídos a uma spec. Sem índice, nada fecha nem publica.

### Constraints

Os bytes transmitidos são só digeridos, nunca retidos: subir o limite custa tempo, não memória.

### Non-goals

Mudar a definição do digest de patch (excluir registros administrativos dele): mudaria os ids dos change sets e invalidaria as revisões já seladas.

## 2. Requirements

- R1: O orçamento total de bytes transmitidos por operação continua em 8 GiB (a subida para 32 GiB, feita com um diagnóstico errado, foi revertida: o total de patches com trailer é ~1 GB).
- R2: Uma leitura transmitida que passa do próprio teto é uma falha dessa leitura, gravada e reproduzida na auditoria, e não torna a visão de leitura incompleta; quem chamou cai no próprio caminho de reserva.
- R3: Uma spec cuja lista ordenada de commits com trailer é a mesma do seu change set no grafo publicado mantém o digest de patch gravado, lido pela visão de leitura governada; só as specs com commits novos são lidas. `pose index --no-reuse` lê tudo, e `pose index --verify` nunca reaproveita.
- R4: Um lote de patches que falha é lido de novo em duas metades, até um commit; só o commit que ainda falha fica para a leitura individual.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/governance_read_view_stream.go
- modified: pose-mcp/internal/pose/governance_read_view_stream_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_batched_reads.go
- created: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/trailer_patch_digest_cache.go
- modified: pose-mcp/internal/cli/trailer_patch_digest_cache_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- created: .pose/specs/2026-12-03-pose-index-streamed-budget-follows-history.md
- created: pose-mcp/internal/cli/index_reuse_bypass_round28_test.go
- modified: pose-mcp/internal/cli/index_batched_allowance_test.go
- created: pose-mcp/internal/cli/index_unsafe_rendering_round30_test.go
- created: pose-mcp/internal/cli/patch_compression_round31_test.go
- created: pose-mcp/internal/cli/patch_origin_round33_test.go
- created: pose-mcp/internal/cli/artifact_check_show3_round34_test.go

### Delivery targets
- capability:index-streamed-budget module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/governance_read_view_stream.go

### Accepted limits
- L2: O reaproveitamento confia no grafo de entrega publicado e commitado: quem reescreve um `diff_digest` e o `generation.json` de forma consistente engana o `pose index`, como engana qualquer outro índice do repositório. Aceito porque o grafo publicado tem a mesma autoridade que o resto do repositório, que esse mesmo escritor já pode mudar; `pose index --no-reuse` e `pose check --no-reuse` recalculam todo digest e são o modo de verificação (revisão em lote, rodada 3, ISB-3). A exceção é o change set `show/2`, que nunca é reidentificado (ADR patch-rendering-full-index): sob `--no-reuse` ele é renderizado de novo em `show/2` e comparado; quando o patch diverge ou a releitura falha, o digest publicado permanece e o índice registra a divergência como aviso de não verificado. Nesse caso o modo de verificação aponta a divergência e não a corrige (revisão em lote, rodada 28, ISB12LegacyCut).
- L1: A desativação do reaproveitamento (`--no-reuse`, `--verify`) vale para o processo enquanto uma operação que a pediu estiver ativa; uma operação comum que começa depois dela, no mesmo processo, relê todos os patches; uma operação comum que já tinha selecionado um digest antes de a desativação começar o mantém (a seleção acontece uma vez, no início da coleta). Aceito porque isso só custa tempo e nunca reaproveita um digest indevidamente, e a primeira operação a terminar não reativa o reaproveitamento para outra que o desativou.
- L3: O estado das fontes externas de renderização (atributos, config de diff) é observado nas pontas da operação, não como entrada governada contínua: a guarda final detecta uma mudança que persiste, não uma que é desfeita durante a operação. Aceito porque provar estabilidade contínua exigiria um snapshot dessas fontes por leitura, e `--no-reuse` recalcula tudo sob o estado do momento (rodada 26, ISB10Inputs).
- L4: O reaproveitamento num clone completo presume que os objetos históricos dos commits com trailer existem; a guarda cobre clones rasos e parciais, não um repositório completo do qual objetos foram removidos à mão. Aceito porque um objeto ausente faz a leitura falhar, não reaproveitar um digest errado (rodada 26, ISB10Objects).
- L5: Um conjunto legado (show/2) mantém a identidade gravada: a renderização legada abrevia os nomes de objeto conforme o repositório, então manter o digest presume, pela D1, que o material é o mesmo, e não prova que os bytes renderizados hoje são os mesmos. Aceito porque re-identificar 487 specs fechadas custaria mais do que o risco, e `--no-reuse` recalcula sob a renderização do momento (rodada 27, ISB11Legacy).

## 5. Decisions
- D1: O reaproveitamento lê o grafo publicado (verificado por geração) e não um cache local: a entrada fica no fecho da operação; commits são imutáveis, então a mesma lista ordenada tem o mesmo digest.
- D2: O teto de 64 MB por lote fica: ele limita a memória, porque o lote é guardado inteiro antes de ser dividido por commit; o lote que passa dele é lido em metades (decisão do mantenedor, 2026-12-03).

- D3 (revisão em lote de 2026-12-04, run rrn-b638838b9209b549): os digests reaproveitados vêm dos bytes da geração publicada, conferidos contra o descritor (`ReadPublishedIndexFileIn`), nunca do alias editável; toda leitura de patch roda com as opções de renderização fixadas no padrão do Git (`patchRenderingConfig`, `--no-textconv`), de modo que o digest depende só dos commits — reindexar o pose-dist sem reaproveitamento deu os mesmos 670 digests do índice publicado (o único diferente ganhou um commit depois); só um lote que passou do próprio limite de bytes, ou cuja saída não se divide, é lido de novo em metades, e uma falha terminal (orçamento compartilhado, prazo) para o lote; os patches são lidos e passados aos hashes um lote por vez, em ordem, e liberados antes do próximo; `--no-reuse` aparece na ajuda.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
O `pose index` do pose-dist fecha com o limite novo; a suíte do pacote passa.

### Requirement trace
- R1 [satisfied] doc:pose-mcp/internal/pose/governance_read_view_stream.go
- R2 [satisfied] test:TestAStreamedReadPastItsLimitIsItsOwnFailure
- R3 [satisfied] test:TestRecordedTrailerPatchDigestsReuseOnlyTheSameList
- R4 [satisfied] test:TestBatchedPatchesSplitInHalves

### Execution log
- 2026-12-12: rodada 29, History132. Uma leitura em lote parada no limite guarda os patches inteiros antes do corte e continua do commit cortado; só a cauda cortada conta como desperdício. No modelo do achado (64 patches de 15 MiB), os lotes passam de 12 para 32 patches, o que a franquia de 512 MiB admite para patches retidos.
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos N2, N5, N6; 3 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): N4 — a franquia de desperdício dos lotes, introduzida na rodada 7, sobe de 128 para 512 MiB (um dezesseis avos do orçamento de 8 GiB), para que a divisão ao meio recupere os lotes pequenos ao lado de poucos patches grandes. N1, N2, N3 e N5 foram corrigidos na spec `pose-patch-rendering-full-index` (identidade no `artifact-check`, releitura show/2 que não termina, `GIT_ATTR_SOURCE`, leitura única do desvio). Os demais ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N2 — num clone parcial, ou com atributos fora do commit, os digests publicados não substituem a leitura nova do patch (commit da spec `pose-delivery-contracts-wait-localized`). N1 é a abreviação `core.abbrev=auto` na renderização fixada: corrigir muda a identidade de todo change set publicado, e a migração vai ao mantenedor. N3 (folga do orçamento depois de lotes recusados) fica follow-up.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-7dc14cd8cf72687e): ISB-1 — a renderização do patch fixa também `log.showRoot`, `core.abbrev`, `diff.orderFile`, `diff.ignoreSubmodules` e `diff.submodule` nos valores padrão do Git; os bytes de 301 commits do pose-dist e de 61 commits de gitlink do Harne8 não mudam sob a configuração padrão, e uma configuração hostil não muda o patch (teste); ISB-2 — o change set publicado diz com qual renderização seu digest foi calculado (`diff_rendering: show/2`), e um digest sem ela, ou com outra, é calculado de novo; o primeiro `pose index` depois da atualização recalcula uma vez; ISB-3 aceito como L2.
- 2026-12-04 (revisão em lote, run rrn-b638838b9209b549): F1–F7 tratados em D3 e na L1; o teste dos lotes cobre leitura acima do limite, saída que não se divide e falha terminal.
- 2026-12-03 (reaproveitamento): no pose-dist, `pose index` lia 341 vezes e transmitia 2.224 MB (o ~1 GB de patches, duas vezes, pela auditoria da visão de leitura); com o reaproveitamento lê 2 vezes e transmite 11 MB, e o tempo cai de ~180 s para 64 s. O índice gerado com e sem reaproveitamento é idêntico byte a byte (`delivery-integrity.json` e `spec-graph.json`).
- 2026-12-03: `pose index` falhou com "streamed byte budget"; subir o total para 32 GiB não bastou. Medido: no momento da falha só ~1 GB tinha sido transmitido (o total de patches com trailer é ~1 GB); quem estourava era um lote de 128 commits com teto de 64 MB, depois que os registros das rodadas de revisão (5 a 10 MB por commit) entraram no mesmo lote. A leitura do lote falhava como "orçamento", o que marcava a visão inteira como incompleta, embora o código já relesse commit a commit. R2 separa as duas coisas.
- 2026-12-08 (revisão em lote, rodada 15, run rrn-927ed5caf7326af4): N1 corrigido (o guard lê `diff.<driver>.<chave>`); N6 corrigido (uma recusa do guard não reidentifica mais um conjunto show/2, e `GIT_OPTIONAL_LOCKS` deixou de desligar o reuso); N4 e N5 reclassificados como follow-up da spec `pose-index-batched-reads-keep-the-individual-allowance`; N2 reclassificado: a comparação que falha mantém o digest e é reportada, e a saída estruturada desse aviso é o follow-up N9 de `pose-patch-rendering-full-index`; N3 reclassificado: o guard decide falhando fechado no instante da coleta (um arquivo de atributos não vazio desliga o reuso), e ler essas fontes pela visão governada é escopo de `pose-instance-io-is-bound-to-the-checked-object`.
- 2026-12-10 (rodada 24). R8Comparison: o index passa a registrar o drift de show/2 como achado de aviso do resultado (`reportPatchRenderingDrift`). O código é `patch-rendering-unverified` quando a comparação falhou e `patch-rendering-drift` quando difere, e o hint continua. O teste cobre os dois códigos. R8Budget e R8Split: a admissão em lote (WasteAdmissionR5 da spec irmã) faz valer desperdício + prefetch retido ≤ 512 MiB. O prefetch não usado tira no máximo essa fração dos 8 GiB compartilhados, e os commits que a parada da divisão deixa são lidos um a um pelo chamador (`trailerPatchDigests` lê cada commit ausente do mapa), de modo que nenhum descendente fica sem tentativa individual. R8Inputs: as entradas externas não são capturadas pela view, e o reuso é recusado quando não podem ser estabelecidas. A impressão do guard é comparada do começo ao fim (N1 de pose-patch-rendering-full-index). R8Legacy: manter a identidade show/2 sem rerenderizar sob reuso seguro é a decisão do ADR patch-rendering-full-index, porque commits são imutáveis. A dependência da abreviação é o limite conhecido. Sob guard recusado, o show/2 é rerenderizado e o drift reportado.
- 2026-12-10 (follow-up R8Help da rodada 24): a ajuda de `pose check --no-reuse`, nas duas línguas, passa a dizer também que todo patch atribuído é lido de novo, sem manter os digests da geração publicada, que é o que `patchDigestReuseDisabled` faz no check.
- 2026-12-11 (rodada 26, rejulgamento por mérito): ISB10Flags a ajuda de pose index diz que --verify já relê todo patch e não grava, então --no-reuse não acrescenta nada a ele.
- 2026-12-11 (rodada 27, ISB11Trace/Objects/Legacy): o teste do R3 chamava um wrapper que nenhum caminho de produção usa; agora exercita recordedTrailerPatches, recordedPatchDecisions com o bypass e a ligação das flags (--no-reuse e --verify seguram o bypass, observado por indexAfterFlags). O wrapper morto sai. L5 declara a suposição de mesmo material da renderização legada; L4 já declarava a de objetos disponíveis. A mutação que tira --verify do bypass reprova. Os demais itens da rodada 27 são requisitos de pose-index-legacy-patch-reads-are-bounded.
- 2026-12-11: Round 28 ISB12VerifyPromise: the --no-reuse help no longer promises a fresh patch comparison under --verify, in both languages.
- 2026-12-12: Round 28 ISB12TraceGap: a populated repository with an unreadable patch: pose index reuses without reading, --no-reuse reads it; the mutation that drops the bypass fails the test. ISB12LegacyCut: L2 says a show/2 set is compared, not recalculated, and an unreadable one stands as an unverified warning.
- 2026-12-12: Round 29 History132: halving threw the prefix away; now only the cut tail is waste and the read resumes at the cut commit (12 -> 32 of 64 in the finding's model).
- 2026-12-12: History132 keeps the whole patches before the cut, so the batch recovers under the ceiling; the test now compares them with the sequential reads.
- 2026-12-12: Round 30 Origin14: the patch-reuse guard is read wherever a trailer set is published, and a fresh digest read while a local configuration shapes git show (diff.default.binary) is published without a rendering, so the run after the configuration is gone reads it again and publishes what --no-reuse publishes. The guard costs ten Git launches per operation, not per spec. Audit14 is fixed by the round 30 Refund11 change (a cut read keeps nothing). Help14: the --no-reuse help says a show/2 set keeps its digest. Test TestAFreshDigestReadUnderAnUnsafeRenderingIsNotReused; a mutation of the unsafe branch fails it.
- 2026-12-12: Round 31 Compression15: patchRenderingConfig pins core.loosecompression=1, Git's default deflate level for binary patches, which overrides core.compression and core.loosecompression; measured: levels 0 and 9 changed the patch digest and the pin restores the default bytes, so digests rendered under the default stay valid. Test TestABinaryPatchIgnoresTheConfiguredCompression (mutation: FAIL).
- 2026-12-13: Round 32 blocker Upgrade16 (high): where reuse is refused or bypassed (--no-reuse), a recorded show/3 digest is rendered again from the trailer commits, with the compression pin and, as a publication from before the pin was, at the repository's own compression; a match keeps the recorded digest and identity, so an upgrade does not re-identify an unchanged change set under core.compression=0, and no match is read fresh as before. legacyTrailerPatchDigest shares trailerPatchDigestWith. TestAShow3DigestFromBeforeThePinKeepsItsIdentity (mutations: FAIL).
- 2026-12-13: Round 33 Origin17 and Repeat17 (high): a recorded show/3 digest that reuse refuses or --no-reuse bypasses is no longer rendered inside the reuse decision; it is read once, with the other specs, through the shared collector and after the path checks, and settleShow3Origins compares that pinned digest, trying the unpinned rendering only on a mismatch (Repeat17). A digest neither rendering derives, as one published before the pin at a core.compression that has since changed, keeps its recorded digest and identity with the drift reported, as a show/2 set does (Origin17). Tests patch_origin_round33_test.go, patch_compression_round31_test.go and index_recorded_digests_test.go updated; mutations fail.
- 2026-12-13: Batch round 34: Proof18 (a pending show/3 digest is kept only when the pinned or the pre-pin rendering derives it; otherwise the collection stops with the reason and nothing is published, so the published identity is left as it was; only show/2 stands unverified, per L2), Repeat18 (the pre-pin retry runs once for all mismatched sets, streaming each shared commit once), Label18 (the mismatch says which renderings were tried and their result, including an unreadable pre-pin rendering, instead of the show/2 abbreviation warning), Silent18 (artifact-check fails with that mismatch instead of a queued warning no one drains). This reverses round 33 Origin17's retention for show/3: a changed core.compression now fails verification with a remedy.
- 2026-12-13: Batch round 35: Order19 (the shared unpinned pass streams a set whose trailer a commit repeats on its own, once per repetition, so its digest is ABAB as its own rendering gives) and Identity19 (a pending show/3 set the shared pass leaves to the per-spec path is rendered on its own before settlement, so the index still verifies its origin; artifact-check fails when that rendering cannot be read).

## 7. Final Report

### Delivered scope
O índice reaproveita os digests de patch do grafo publicado para as specs sem commits novos, lê em metades o lote que passa do teto, e uma leitura que passa do próprio teto deixa de invalidar a visão de leitura; o orçamento total segue em 8 GiB.

### Validation
`pose index` e `check --strict` do pose-dist na publicação.

### Follow-ups
- [covered: pose-index-legacy-patch-reads-are-bounded] Round 27 re-raised ISB11Split, ISB11Comparison, ISB11Budget, ISB11Memory, ISB11Drift and ISB11Flags unchanged from round 10; they are that spec's requirements, and ISB11Inputs is its R9. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] ISB11Trace (round 27): the R3 trace exercises the production readers (recordedTrailerPatches, recordedPatchDecisions with the bypass) and the flags' wiring (--no-reuse and --verify hold the bypass); the test-only wrapper is removed. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] ISB11Objects and ISB11Legacy (round 27): L4 states the object-availability invariant, and L5 the same-material assumption of the legacy rendering. ISB11Overlap: L1 already describes the selection at the start of the collection. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] R4 still fails below the operation budget (batch review round 14, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] R2-N2 remains partly fixed. The legacy reader returns at the first stream failure and skips the rest of the ordered history. The collector emits an unverified diagnostic and retains the digest, removing it from fresh work. Index renders the failure through Hint, which --quiet suppresses and JSON omits. The command can publish successfully without completing or giving a machine-visible failure of the comparison that R3 and index --no-reuse promise. Preserve the legacy identity separately from the verification outcome (batch review round 14, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] In this sealed linked worktree, rev-parse resolves info/attributes outside the operation root (batch review round 14, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Hash and release successful splits in order, or document the actual retained-memory bound (batch review round 10, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Describe bypass at the point of selection and keep the holder lifetime guarantee (batch review round 10, N7). Resolvido 2026-12-11: L1 descreve a seleção no início da coleta (rodada 26, ISB10Overlap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Add the patch behavior to both help translations when the comparison behavior is corrected (batch review round 10, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Keep drift diagnostics on the operation that performed the comparisons (batch review round 10, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Reconcile the ADR and CLI help with generation verification, or wire the documented comparison into verification (batch review round 10, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Keep the existing follow-up and test recovery near the operation budget with scaled limits (batch review round 10, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] A rejected batch's prefix is already charged to the same 8 GiB allowance as the split retries and individual fallback at governance_read_view_stream.go:130 and :283–289 (batch review round 8, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Reuse the trailer patch digests in pose index (the check already does) and stop streaming the patches of administrative records (review bundles, run records, validation results) again on every index, so the streamed volume stops following the history (2026-12-03). (owner:@pose-maintainers crit:high review:2026-12-31)
