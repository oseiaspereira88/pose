---
slug: pose-close-orders-the-batch-records
status: done
created_at: 2026-12-07
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:close-orders-batch-records
---

# Spec: O fechamento ordena os registros do lote

## 1. Intent

### Goal

`pose close` commita, quando pedido, os registros que a revisão acabou de gravar sob o trailer do lote e o fechamento sob o da spec, na ordem certa, para nenhum commit sob o trailer da spec mudar o change set dela antes da transição.

### Business value

Um fechamento recusado por registros não commitados, seguido de um commit desses registros sob o trailer da spec, deixou a evidência de entrega presa a outro digest de proveniência (rodada 12 do pose-dist).

### Constraints

O que a spec declara e o que a transição grava continuam conferidos como hoje.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose close --apply` com registros do ledger de revisão não commitados (runs, tentativas, provas, conclusões, continuações, atestações, bundles, suplementos) recusa como hoje, mas diz que são registros de revisão e nomeia o comando que os commita sob o trailer do lote; uma aprovação só vale para o fechamento depois de commitada.
- R2: Com `--commit-records <slug>`, o fechamento commita antes esses registros sob `POSE-Spec: <slug>`, e só eles; qualquer outra mudança no worktree continua recusando.
- R3: Com `--commit`, depois de uma transição concluída, o fechamento commita o que gerou (spec, índices, resultados, bundle, atestação) sob o trailer da spec; sem transição, não commita nada e nomeia os caminhos que deixou.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-close-orders-the-batch-records.md
- created: pose-mcp/internal/cli/close_commit.go
- created: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/pose/closeout_own_attestation_test.go
- created: pose-mcp/internal/cli/closeout_commit_selection_test.go
- created: pose-mcp/internal/cli/close_commit_round15_test.go
- created: pose-mcp/internal/cli/closeout_file_digest_test.go
- created: pose-mcp/internal/cli/close_resume_commit_test.go
- created: pose-mcp/internal/cli/closeout_context_blocked_test.go
- modified: examples/demo/record.sh
- modified: docs-site/docs/quickstart.md
- modified: tests/quickstart/first-governed-loop.sh
- modified: tests/journeys/install-and-upgrade.sh
- modified: tests/hygiene/temp-cleanup.pins
- created: pose-mcp/internal/cli/close_commit_round20_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/review_batch_finish_round22_test.go
- created: pose-mcp/internal/cli/close_commit_round24_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- created: pose-mcp/internal/cli/closeout_outputs_results_test.go
- created: pose-mcp/internal/cli/close_commit_marker_test.go
- created: pose-mcp/internal/cli/close_commit_guard_test.go
- created: pose-mcp/internal/cli/review_batch_close_rerun_test.go
- created: pose-mcp/internal/cli/close_commit_record_names_test.go
- created: pose-mcp/internal/cli/close_commit_staged_test.go
- modified: pose-mcp/internal/cli/review_batch_records_of_runs_test.go
- created: pose-mcp/internal/cli/close_commit_round28_test.go
- created: pose-mcp/internal/pose/closeout_checkpoint_read_round30_unix_test.go
- created: pose-mcp/internal/cli/close_transition_state_round31_test.go

### Delivery targets
- capability:close-orders-batch-records module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/closeout_plan.go

## 4. Tasks

- [x] Recusa que nomeia os registros (R1)
- [x] `--commit-records` (R2)
- [x] `--commit` (R3)

## 5. Decisions
- D1: O motor passa a commitar só quando pedido; uma aprovação não commitada não fecha nada (ADR `engine-runs-the-review-batch`, decisão 3).
- D2 (rodada 28): uma atestação fora do histórico só passa pelo portão do fechamento quando o checkpoint a nomeia com seus bytes e o motor a reproduz como a atestação mecânica de um bundle selado do escopo; qualquer outra aprovação é commitada antes. Um `--commit` que encontra a transição feita por uma invocação interrompida, sem saídas registradas, não adota nada sob o trailer da spec: para, nomeia o que ficou e pede recuperação explícita (commit manual das saídas ou restauração e nova execução a partir da base commitada).

## 6. Validation

### Strategy
Repositório temporário: a recusa nomeia os registros e o comando; `--commit-records` commita só eles e recusa com outra mudança; `--commit` commita o fechamento sob o trailer da spec só depois da transição, e a evidência de entrega continua atual.

### Requirement trace
- R1 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout
- R2 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout test:TestARecordInHistoryIsNotCommittedAsANewOne
- R3 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout test:TestCloseCommitsNothingWithoutATransition test:TestAFailedCloseoutCommitFailsTheCall

## 7. Final Report

### Delivered scope
A recusa que nomeia os registros de revisão, `--commit-records` e `--commit`.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos F03, F06; 7 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes). F01 (alto) é anterior a esta spec (isenção de 2026-10-20) e o atestado é assinado e verificado: follow-up.
- 2026-12-07: implementado; os registros da revisão que bloqueiam são os da lista do próprio plano (as saídas do fechamento, como índices, ficam para ele regenerar).
- 2026-12-08 — follow-ups F04 e F07 da rodada 14, rejulgados por mérito, corrigidos: um commit final que falha faz o close sair com código 1, e o JSON diz o que o --commit fez.
- 2026-12-08 — follow-ups F09 e F10 da rodada 14, rejulgados por mérito, corrigidos: só arquivos novos sob os ledgers são registros, e a recusa com registros e outras mudanças nomeia os dois.
- 2026-12-08 — um commit de close que falha desfaz o stage que ele fez, e o índice fica como estava.
- 2026-12-08 — highs N1 e N3 da rodada 15 corrigidos: uma atestação fora do histórico só passa pelo gate de árvore limpa quando o próprio close a escreveu (registrada no checkpoint); o commit do close leva só caminhos da instância, e um arquivo sujo antes do close (inclusive a matriz de validação) só entra se o close o reescreveu ou se for um índice gerado. Testes TestOnlyTheClosesOwnAttestationPassesItsGate e TestACloseCommitsOnlyWhatItOwns, que reprovam sem a correção.
- 2026-12-08 — mediums N6, N10, N12 e N15 da rodada 15 corrigidos: a ref é lida uma vez pelo parser (guarda e trailers usam o slug normalizado), um --commit-records vazio é recusado, o commit trata cada caminho como literal, e uma falha só desfaz o stage que ela fez. Testes em close_commit_round15_test.go, que reprovam sem cada correção.
- 2026-12-08 — medium N11 da rodada 15 corrigido: o retrato dos caminhos sujos antes do close não segue links, limita a leitura e distingue um arquivo ilegível de um ausente (TestTheDirtyDigestDoesNotFollowOrHide, que reprova sem a correção).
- 2026-12-08 — medium N13 da rodada 15 corrigido: a spec fechada é resolvida antes de qualquer commit de registros (TestNoRecordIsCommittedForAnUnknownSpec, que reprova sem a correção).
- 2026-12-09 (rodada 20): corrigidos N301 e N303. O checkpoint do close liga cada atestação que escreveu ao digest dos bytes (`attestation_digests`); o gate só admite a atestação enquanto ela tem esses bytes, e um caminho nomeado sem digest não passa (`TestACheckpointAdmitsOnlyTheBytesTheCloseWrote`). A seleção e o commit do `--commit` rodam dentro do write guard do close (`closeCommitHook`), e só dos diretórios de saída do close (`closeoutOutputs`); outro caminho da instância fica de fora (`TestACloseCommitsUnderItsWriteGuard`, `TestACloseCommitsOnlyItsOutputDirectories`). Mutações reprovam os três testes.
- 2026-12-09 (rodada 20, achado ao fechar as aprovadas do lote): o segundo close num mesmo worktree parava em "governance read view is unknown". O primeiro close fazia a transição da spec sem regenerar o índice, e o checkpoint de um close parado bloqueava o gate de contexto do seguinte. Agora o close regenera o índice depois da transição; se não consegue, nomeia isso com o comando (`TestAClosedSpecRegeneratesTheIndex`). Um checkpoint de close, deste escopo ou de outro, é estado operacional e não prende o gate (`TestAnotherScopesCheckpointDoesNotBlockTheGate`). As mutações reprovam.
- 2026-12-09 (rodada 20, correção da correção): o `close` deixou de regenerar o índice. A regeneração quebrava fixtures sem índice funcional e o selo de milestone logo depois do close (a regeneração antes do commit não vê o change set do milestone). Ela passou para o lote: depois de cada close commitado, `reindexAfterClose` roda `pose index` e commita sob o trailer da spec fechada. Só os checkpoints de outros escopos (`spec-*.json` diretamente na pasta) deixam de contar como mudança. O checkpoint do próprio escopo e qualquer outro arquivo da pasta continuam guardados (B07). Isso foi achado pelo `pose validate` antes do push: nada foi publicado com o defeito.
- 2026-12-10 (rodada 23): N406 — o reindex do lote depois de um close passou a commitar só as saídas do índice. Um caminho que o close deixou sem commit faz o reindex parar sem commitar, nomeando o caminho, em vez de entrar no change set da spec. `TestTheReindexAfterACloseCommitsOnlyTheIndex` cobre o caso, e a mutação reprova. N401, N402, N404 e N405 (retomada do close fora de lote, guarda do escritor, prévia por digest) e N403 (trailer recomendado fora de lote) foram julgados como follow-ups: N401 e N404 tratam a retomada do `close --commit` isolado, que no lote passa pelo marcador do close (BR307). N402 trata a concorrência com outro escritor de governança durante o commit dos registros, que o lock do lote não exclui e que continua em aberto como follow-up. N405 trata a prévia por digest do close isolado. N403 mantém a recomendação do trailer da própria spec fora de lote, a escolha da rodada 15 para projetos de uma spec só. Nenhum dos cinco quebra a ordem que R1 a R3 exigem.
- 2026-12-10 (rodada 24), N501–N506. N502 e N505: o commit dos registros passou para dentro do write guard do close, e com `--digest` o plano é conferido antes desse commit. Um plano velho recusa sem mudar o histórico. Depois do commit dos registros, o digest autorizado é o do estado anterior, que o próprio commit muda como o plano pedia. N501 e N504: o estado sujo de antes da primeira invocação de um `--commit` fica num marcador no gitdir (`pose-close-commit/<ref>.json`) e vale para o resume, então as saídas de passos anteriores continuam do close. Uma transição cujo commit falhou é commitada pela próxima chamada com `--commit` (já satisfeita e commitada conta como fechada, inclusive no batch). O marcador sai quando nada resta a fazer. N506: um índice sujo antes do close e não reescrito por ele só entra se for parte da geração que o descritor nomeia, conferida pelos digests (`PublishedIndexInventory`), e não por pertencer ao diretório. N503: a orientação avulsa não sugere mais o trailer da própria spec, que mudaria o change set da evidência de entrega, e manda usar `--commit-records` sob outro slug. Testes: N505 e N504 com mutantes que reprovam, e a seleção atualizada para N506.
- 2026-12-11 (rodada 26, N704): a lista de saídas de um close cobria só os diretórios padrão; um results_path de policy fora deles deixava o resultado da validação sem commit. O caminho exato resolvido entra nas saídas (diretórios terminam em / e cobrem o que há abaixo; o resto casa só o caminho exato). TestThePolicyResultsPathIsACloseOutput, mutação morta. N706 foi corrigido em 632284453 (pose-review-batch-runs-and-closes, CloseRecoveryInventory5): a recuperação de um close parado só commita saídas de close a partir de um inventário completo.
- 2026-12-11 (rodada 26): N702 — numa nova tentativa bloqueada, o commitCloseout devolve 'nothing committed' e o marcador da transição devida era apagado; agora ele fica até um commit ser publicado, e uma falha ao salvá-lo vai para Unconfirmed (TestAnOwedCloseCommitKeepsItsMarkerAcrossRetries, mutação morta). N705 — uma transição confirmada pelo callback, seguida de falha no replanejamento, não registrava o efeito spec-closed, e o commit devido se perdia; agora o efeito é registrado antes do fail. Sem teste dedicado para o N705: provocar a falha do replanejamento depois da transição exige injetar a falha no store. N703 reclassificado como follow-up: um índice sujo antes do close e não reescrito já fica fora pelo digest (N506), e só o que o close reescreveu entra.
- 2026-12-11 (rodada 26, N701): o atalho para escopo já done rodava os hooks before/after do --commit fora do WithCloseoutWriteGuard, e a recuperação podia publicar um commit e atualizar o marcador ao lado de um writer governado. O atalho fica só para chamadas sem hook (somente leitura). TestACommitRecoveryOfADoneScopeTakesTheWriteGuard, mutação morta.
- 2026-12-11 (rodada 27, N801/N803/N807/N810, parte de N802): o marcador do close --commit guarda o HEAD da primeira invocação e as saídas que cada invocação deixou para o close commitar, com o conteúdo de então; uma invocação retomada commita uma dessas saídas só enquanto ela mantém esses bytes, e um caminho que mudou entre as invocações entra na linha de base (fica, não é commitado). Um marcador de outro HEAD não vale. Uma listagem do estado anterior que falha, ou um marcador que não pode ser salvo, faz o close não commitar e dizer por quê. O reindex depois do close parte de um limite limpo. TestAStoppedCloseIsRunAgainNotSweptIn: uma edição alheia num diretório de saída do close, feita entre as invocações, não entra no commit e continua no worktree; a mutação que aceita qualquer caminho alterado reprova.
- 2026-12-11 (rodada 27, N809): o CLI passava sempre um hook não nulo, e a verificação terminal de pose close --apply sem --commit e sem --commit-records tomava a lease de escrita, recusando ao lado de um writer ativo. O hook só é passado quando há publicação pedida. TestATerminalCloseWithoutPublicationStaysReadOnly; passar o hook sempre reprova.
- 2026-12-11 (rodada 27, N806): o git add -A sobre os caminhos inventariados sobrescrevia um conteúdo staged diferente do da árvore de trabalho, e a limpeza em caso de falha só preservava os nomes. O commit de caminhos agora recusa, antes de tocar o índice, um caminho staged com conteúdo diferente do da árvore. TestACommitRefusesToOverwriteStagedContent; tirar a recusa reprova.
- 2026-12-11 (rodada 27, N805): qualquer caminho novo sob um ledger de revisão era aceito como registro, inclusive um arquivo que nenhuma revisão produz (o teste positivo usava witness.txt). A admissão passa a exigir o nome que o produtor de cada ledger escreve (rrn-, rrp-, rva-, rvb-, ras-, tentativas numeradas, triagem por spec), derivado dos 10 mil registros versionados. TestOnlyProducerNamedPathsAreReviewRecords; aceitar qualquer nome reprova. Os fixtures usam um nome de prova real.
- 2026-12-11 (rodada 27, N804): CloseoutBlockingChanges isenta um bundle ou atestado novo como saída do próprio close, então --commit-records não o publicava, e ele podia ficar de fora ou ir sob o trailer errado. O commit de registros passa a inventariar também os registros da árvore de trabalho (só nomes de produtor, N805), além dos que impedem o close. TestTheRecordsCommitTakesTheExemptRecords; tirar o inventário da árvore reprova.
- 2026-12-11 (rodada 27, N802, restante): a obrigação de commit só era gravada depois que a operação voltava, então um close --commit parado depois da transição e antes de o marcador registrá-la perdia o commit, e o marcador era removido em 'nothing to commit' sem verificar a publicação. A obrigação passa a ser lida também do repositório (spec done na árvore e diferente de HEAD); ao retomar um marcador assim, as saídas são medidas contra o estado anterior que ele guardou. O marcador só é retirado com a publicação verificada; uma transição ainda não publicada que este close não produziu mantém o marcador e é relatada, e uma falha ao remover o marcador também. TestAStoppedTransitionStillOwesItsCommit e TestAnUnpublishedTransitionKeepsTheMarkerAndIsReported; as quatro mutações reprovam.
- 2026-12-11: Round 28 Close9InputAuthority: a checkpoint-named attestation whose bytes match is exempt only when the engine's own mechanical attestation of a sealed bundle of the scope reproduces it; any other approval is committed first.
- 2026-12-11: Round 28 N701 (runs-and-closes) and Close9CrashOwnership: a --commit that finds a transition a stopped invocation made without recording outputs commits nothing, names what is left and retires the marker. D2 records it with Close9InputAuthority.
- 2026-12-11: Round 28 Close9MarkerFailure: the commit baseline hook returns an error that stops the close before any step; the marker is published atomically, and an unreadable marker is an error, not an absence.
- 2026-12-11: Round 28 Close9StagedObservation: the initial staged inventory error stops commitPaths before any add or reset, and a failed cleanup is reported.
- 2026-12-11: Round 28 Close9FileObservation: a baseline that cannot read a dirty file fails closed, and an output whose content is unreadable or past the bound is left, not committed.
- 2026-12-11: Round 28 Close9PartialPublication: commitCloseout confirms publication from the repository; a subset without the spec's transition, or no qualifying path at all, is not committed.
- 2026-12-11: Round 28 Close9RecordAdmission: identifier lengths are the producers', and a record must be a regular, non-empty file whose JSON is one object holding the identifier its name gives.
- 2026-12-11: Round 28 Close9ResumeHead: a marker bound to the head before this command's records commit follows that commit, so the outputs an earlier invocation recorded stay the close's.
- 2026-12-11: Round 28 Close9OtherDirty: validation results and flat generated indexes the engine's blocking list omits keep --commit-records unless this close recorded them or they belong to the verified index generation.
- 2026-12-11: Round 28 Close9OtherDirty: the test edits a flat generated index the blocking list omits; it fails without the inventory.
- 2026-12-11: Round 28 Close9BundleGate: the seal step records its bundle with its bytes in the checkpoint; any other fresh bundle, another scope's included, keeps the close and is named as a review record to commit first.
- 2026-12-11: Round 28 Close9ReindexLease: every committed path must belong to the generation the descriptor names, verified against its digests; a replaced generation before or after the commit is reported, and a path of another publication is never swept in.
- 2026-12-12: The Close9OtherDirty refusal broke the quickstart's close --resume --commit-records: the stopped close had written delivery-validation.json before any commit marker. The evidence and index steps now record their outputs' digests in the checkpoint, and the records commit admits them.
- 2026-12-12: Round 28 Close9GitDiagnostics: git add, commit and reset keep an 8 KiB tail of their output. Close9QuickstartCount: after --commit-records the close names only the spec, index and results to commit, and the quickstart shows two records.
- 2026-12-12: Round 29 MarkerCleanup.
- 2026-12-12: Round 29 Outcome: the result's outcome, step and error say the commit failed after the transition; the text still says the spec closed.
- 2026-12-12: Round 30 C11Gate: an attestation or bundle Git ignores is outside history as much as an untracked one; the close's clean-tree gate inventories it with ls-files --ignored, so an approval counts only once committed (R1). C11Read: the records a checkpoint names must be records of review-attestations/ or review-bundles/ (outputs inside the project), or the checkpoint is corrupt, and they are read only as bounded regular files inside the root, so a FIFO cannot stall planning. C11Capture: a run's transcript and event stream are records when empty and up to the dispatch's 256 MiB transcript bound. C11Report: a records commit that landed before the marker update failed is reported as an effect with the resume command. C11Results: with --skip-evidence the close claims no results file. C11Help: the close help describes --digest, --skip-evidence, --commit-records and --commit with their order. Tests TestAnIgnoredAttestationKeepsTheClose, TestACheckpointNamesOnlyRecordsItCanRead, TestARunsCaptureIsARecordAtAnySizeTheDispatchWrites, TestARecordsCommitThatLandedIsReportedWhenALaterStepFails, TestASkippedValidationClaimsNoResults; a mutation fails each.
- 2026-12-12: Round 31 Recovery12: after the records commit lands and a later step fails, the next action names what stopped and advises pose close <ref> --resume --commit, never --apply with --resume, which the close refuses. TestARecordsCommitThatLandedIsReportedWhenALaterStepFails now runs the advice (mutation: FAIL).
- 2026-12-12: Round 31 Ignore12: gitIgnoredPaths (git check-ignore over stdin) finds the review records Git ignores; the close's advice names them and the rule to remove, and --commit-records refuses them before staging anything. TestAnIgnoredAttestationKeepsTheClose extended (mutations: FAIL).
- 2026-12-12: Round 31 Ignore12 follow-through: check-ignore reads the index, so on an unreadable index it failed first and hid the Close9StagedObservation error; the staged observation now runs first and the ignore check follows it, both before the index is touched. TestAnUnobservableIndexStopsTheCommitUntouched passes again.
- 2026-12-12: Round 31 Verify12 (follow-up triaged fix): closeTransitionState reports whether the answer is known; a spec read failure or a git diff error other than exit 1 no longer reads as a confirmed publication, and the --commit path records the close as unconfirmed. Test TestAnUnreadableTransitionConfirmsNoPublication (mutations: FAIL).
- 2026-12-13: Round 32 blocker Advice13 (regression of 2d33729ac): when review records are ignored by Git, the close advice explains the exclusion first and then, once Git no longer ignores them, gives the same guidance as before: the other changes to commit or discard and the exact pose close --apply --commit-records command under the batch's trailer. TestAnIgnoredAttestationKeepsTheClose updated (mutation: FAIL).

### Follow-ups
- [open] R1: The clean-worktree gate exempts fresh bundle and attestation files before consulting the worktree-backed verifier (batch review round 14, F01). It waits because the exemption and the worktree-backed verifier are one design question (which fresh outputs the close owns), not a local fix. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2: The records commit uses the filtered blocker list, which omits new, normally named bundle and attestation files (batch review round 14, F02). It waits because the close's own commit takes the fresh bundles and attestations; it follows F01's design. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R3: A failed final Git commit leaves the result completed with exit code 0 (batch review round 14, F04). Feito em 2026-12-08: um close que teve efeito e não pôde ser commitado sai com código 1 (TestAFailedCloseoutCommitFailsTheCall, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The public close --digest contract checks the preview before applying it (batch review round 14, F05). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R3: A stopped --commit call drops its leftover-path report in JSON mode (batch review round 14, F07). Feito em 2026-12-08: o resultado JSON leva data.commit com o que o --commit fez, inclusive o que deixou sem commit (mesmo teste). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2: Any changed path beneath a ledger directory is accepted as a review record, including unrelated files and deletions or edits of records already in history (batch review round 14, F09). Feito em 2026-12-08: só um arquivo novo sob um ledger é registro; editar ou apagar um registro do histórico prende o close como qualquer mudança (TestARecordInHistoryIsNotCommittedAsANewOne, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R1: With both review records and unrelated changes, the refusal suppresses the review-record diagnosis and batch commit command (batch review round 14, F10). Feito em 2026-12-08: com registros e outras mudanças, a recusa nomeia os dois e o comando, depois do que fazer primeiro. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Inventory fresh bundle records in the batch commit (batch round 20, N302): waits because the next batch step commits them under the batch trailer (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep a recoverable transition inventory when the final close commit fails (batch round 20, N304): waits because the closing marker recovery of round 20 commits the close outputs on the next run (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Reject a stale --digest before any write (batch round 20, N305): waits because the record commit before validation holds only review records, which are committed later anyway (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate the producer contract of new entries in close output directories (batch round 20, N306): waits because the write guard confines the close to its output directories (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Name the review record group and retry command in the explicit refusal (batch round 20, N307): waits because it is guidance text (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Preserve staged bytes, not only staged names, around the close commit (batch round 20, N308): waits because the batch worktree has no operator staging (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Stop selection on snapshot errors (batch round 20, N309): waits because a failed observation fails the close commit, which the marker recovery redoes (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Use literal pathspecs in the HEAD inventory (batch round 20, N310): waits because engine record paths carry no pathspec magic characters (owner:@pose-maintainers crit:medium review:2027-01-31)
