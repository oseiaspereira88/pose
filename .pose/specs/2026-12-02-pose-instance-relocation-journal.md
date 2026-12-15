---
slug: pose-instance-relocation-journal
status: done
created_at: 2026-12-02
completed_at: 2026-12-15
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 23
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-relocation-journal
---

# Spec: Journal de realocação único da instância

## 1. Intent

### Goal

Um journal versionado registra cada artefato movido (caminho antigo, caminho novo, digest do conteúdo, operação, commit), e a verificação histórica resolve por ele qualquer caminho gravado num registro selado.

### Business value

Bundles e runs selados guardam caminhos que os digests cobrem; arquivamento de specs e migração de layout precisam movê-los sem reescrever os registros. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Um único journal para arquivamento e migração; append-only, um arquivo por entrada nomeado pelo digest dela, para ramos diferentes se combinarem sem conflito. No layout 1 ele fica em `.pose/relocations/`; o resolvedor de caminhos o leva para `project/relocations/` no layout 2.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Toda realocação feita pelo motor grava uma entrada com identidade, caminho antigo e novo, digest e operação.
- R2: A verificação de um bundle, run ou atestação resolve um caminho antigo pelo journal quando o arquivo não está mais nele, e recusa quando o digest diverge.
- R3: Duas cópias do journal de ramos diferentes se combinam sem conflito quando tratam identidades diferentes, e conflitam quando divergem sobre a mesma.
- R4: O índice cobre o journal como insumo.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/cli/spec_format_test.go
- modified: pose-mcp/internal/cli/release_lifecycle.go
- modified: pose-mcp/internal/cli/spec_format.go
- created: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/pose/relocation_journal_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/pose/layout_migration_test.go
- modified: pose-mcp/internal/pose/review_release_archive_test.go
- created: pose-mcp/internal/pose/relocation_journal_round20_test.go
- created: pose-mcp/internal/cli/spec_format_round20_test.go
- created: pose-mcp/internal/pose/relocation_journal_capacity_test.go
- created: pose-mcp/internal/cli/release_rollback_retract_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- created: pose-mcp/internal/pose/delivery_relocated_artifact_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/surface_check.go
- created: pose-mcp/internal/pose/relocation_journal_open_unix_test.go
- modified: pose-mcp/internal/pose/layout_migration_bounds_test.go
- created: pose-mcp/internal/cli/spec_format_replace_round31_test.go
- created: pose-mcp/internal/pose/relocation_publication_round31_test.go
- created: pose-mcp/internal/pose/relocation_authority_round31_test.go
- created: pose-mcp/internal/pose/relocation_recovery_round32_test.go
- created: pose-mcp/internal/cli/rename_noreplace_linux.go
- created: pose-mcp/internal/cli/rename_noreplace_other.go
- created: pose-mcp/internal/pose/relocation_undo_round32_test.go
- created: pose-mcp/internal/cli/rename_exclusive_linux.go
- created: pose-mcp/internal/cli/rename_exclusive_darwin.go
- created: pose-mcp/internal/cli/rename_exclusive_windows.go
- created: pose-mcp/internal/cli/rename_exclusive_other.go
- created: pose-mcp/internal/cli/release_restore_round33_test.go
- created: pose-mcp/internal/cli/rename_fallback_round33_test.go
- created: pose-mcp/internal/pose/relocation_stop_round33_test.go
- modified: pose-mcp/internal/cli/validate_results.go
- created: pose-mcp/internal/cli/validate_results_link_round33_unix_test.go
- created: pose-mcp/internal/pose/relocation_chain_round33_test.go
- created: pose-mcp/internal/pose/publish_held_dir.go
- created: pose-mcp/internal/cli/validate_results_link_round34_unix_test.go
- created: pose-mcp/internal/cli/rename_noreplace_darwin.go
- created: pose-mcp/internal/cli/rename_noreplace_windows.go
- created: pose-mcp/internal/cli/open_dir_nofollow_unix.go
- modified: pose-mcp/internal/cli/archive_move_linux.go
- created: pose-mcp/internal/cli/rename_confined_round34_unix_test.go
- created: pose-mcp/internal/pose/publish_held_dir_round35_test.go
- created: pose-mcp/internal/pose/delivery_integrity_round35_test.go
- created: pose-mcp/internal/pose/publish_held_dir_round37_unix_test.go
- created: pose-mcp/internal/pose/removal_witness_round40_test.go
- created: pose-mcp/internal/pose/publish_held_dir_round42_test.go
- created: pose-mcp/internal/pose/publish_held_dir_round44_test.go
- created: pose-mcp/internal/pose/delivery_integrity_round44_test.go
- created: pose-mcp/internal/pose/rename_held_dir_unix.go
- created: pose-mcp/internal/pose/rename_held_dir_other.go
- created: pose-mcp/internal/pose/publish_held_dir_swap_unix_test.go
- created: pose-mcp/internal/pose/publish_held_dir_swap_other_test.go
- created: pose-mcp/internal/pose/dir_access_windows.go
- created: pose-mcp/internal/pose/dir_access_other.go
- modified: pose-mcp/internal/cli/doctor.go
- created: pose-mcp/internal/cli/doctor_write_access_test.go
- modified: .pose/adr/2026-12-15-local-disk-operations-trust-the-same-user.md
- created: pose-mcp/internal/pose/dir_access_ace.go
- created: pose-mcp/internal/pose/dir_access_ace_test.go

### Delivery targets
- capability:instance-relocation-journal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/relocation_journal.go

### Accepted limits
- L1: A process of the same user that edits or replaces a staging file inside the engine's private staging directory, or the published file, between the check and the rename, can put its bytes at the name. The engine checks the published file after the rename, undoes a publication that is its own and not what it wrote, and reports one it cannot prove its own, leaving it in place (round 45, Swap24, Retry24, Undo24). Accepted because ADR `2026-12-15-local-disk-operations-trust-the-same-user` trusts the same user. A writer of the parent directory that is not inside the staging directory is excluded: the rename goes from the held staging directory.
- L2: On Windows, an account other than the user that can write in the instance directory can replace the staging directory or the published file, because the engine checks neither owner nor ACL there and renames the staged file by name. Accepted because ADR `2026-12-15-local-disk-operations-trust-the-same-user` (point 5, amended 2026-12-15) trusts that no other account writes where the engine publishes on Windows; `pose doctor` warns when the instance directory's ACL lets one (batch round 47, Win26).

## 5. Decisions
- D1: Uma entrada por arquivo, nomeada pelo digest de origem, destino e conteúdo: movimentos de artefatos diferentes comutam; o mesmo artefato movido para dois lugares é conflito, no registro e na resolução.
- D2: A resolução só segue o journal quando o caminho gravado não existe mais, e confere o digest do conteúdo no destino.
- D3: O primeiro leitor ligado é a conferência de transcripts de runs; os demais caminhos selados (subject de bundles, relatórios de evidência) entram pelo resolvedor de caminhos (`pose-instance-path-resolver`).
- D4: `.pose/relocations/` é classificado como governança no sujeito de revisão, como `transfers/`.
- D5 (revisão em lote de 2026-12-04, run rrn-f507f43e2eab7da5): há uma só escrita do journal, `publishRelocationEntry`, usada pela API e pelo migrador: sob a trava do journal, confere conflito com todas as entradas da mesma origem e cria a entrada de forma exclusiva, por link, sem substituir uma existente. Cada entrada nova (esquema 2) grava o commit em que o movimento foi feito. A leitura valida caminho canônico e confinado, digest, tipo, commit e que o nome do arquivo é o do movimento, e lê cada entrada e cada destino como arquivo regular com teto (64 KiB e 256 MiB). A resolução confere conflito só na identidade percorrida, exige o mesmo digest em todos os saltos de arquivo e, quando não consegue seguir um movimento, diz por quê em vez de dar o arquivo como ausente. Os leitores ligados são a conferência de transcripts e o conteúdo do assunto de bundles; os caminhos de relatórios citados por atestações são caminhos de `.pose/` e seguem a grafia do layout (`ResolveInstanceRef`), que é como uma migração os move.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes de resolução (direta, em cadeia, conteúdo adulterado, caminho nunca movido), de conflito (registro e entrada divergente vinda de outro ramo) e da entrada do índice.

### Requirement trace
- R1 [satisfied] test:TestRelocatedPathsResolveThroughTheJournal test:TestTheJournalIsConfinedBeforeItIsCreated
- R2 [satisfied] test:TestRelocatedPathsResolveThroughTheJournal test:TestBundleSubjectReadsFollowTheJournal test:TestTheDeliveryResultsPathFollowsTheJournal test:TestReviewReleaseArchiveRejectsUnattestedContent
- R3 [satisfied] test:TestRelocationJournalFindsDivergentMoves
- R4 [satisfied] test:TestRelocationsAreAnIndexInput

### Execution log
- 2026-12-04 (revisão em lote, rodada 3, run rrn-2dd6a7ef72d0212a): artifact-moves-unrecorded — `spec-format` e o arquivamento de fragmentos da release registram cada movimento no journal (sem HEAD não há histórico a quebrar, e o registro é pulado); migration-journal-preflight — o migrador confere commit e diretório do journal antes do primeiro movimento; journal-lock-takeover — o lock é um arquivo travado pelo sistema operacional em `cache/`, sem expiração por idade; journal-directory-confinement — publicação e leitura recusam um journal fora do projeto; relocation-digest-read-view — o digest lê pela visão de arquivos da operação e confere o objeto aberto; journal-layout-precedence — os leitores de bundle e transcript consultam o journal antes da grafia do layout (teste que reprova sem a correção); attestation-evidence-relocation — o caminho dos resultados de entrega segue o journal; journal-bounds, journal-missing-destination, journal-directory-target-type, journal-conflicting-directory-kind e journal-equivalent-branch-conflict corrigidos (o nome da entrada inclui o commit, e um merge de dois branches com o mesmo movimento não conflita).
- 2026-12-04 (revisão em lote, run rrn-f507f43e2eab7da5): os 9 bloqueios tratados em D5, com testes de conflito sem relação, cadeia com conteúdo mudado, entrada com nome forjado, commit gravado e leitura do assunto de bundle pelo journal; o arquivo temporário do escritor segue a convenção de staging do índice (follow-up `transient-index-input`).
- 2026-12-02: implementada no modo de gates adiados; a classificação de `.pose/relocations/` foi exigida pelo teste de diretórios do motor. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos release-witness-skipped (high: um fragmento de changelog pendente só se resolve pelo ledger de arquivamento da release, nunca pelo journal; o teste reprova sem a correção), results-refresh-breaks-policy-load (o caminho de resultados segue o journal sem exigir o digest do conteúdo movido), journal-directory-created-before-confinement, lookup-errors-treated-as-absence e o risco residual desatualizado (baixo, aceito); o resto espera, com o motivo abaixo.
- 2026-12-09 (rodada 20): corrigidos N1, N2, N3, N4, N6 e N8.

- N1: no `spec-format`, um movimento cujo registro falha é desfeito, e qualquer item com erro faz o comando sair 1, nos dois modos de saída (`TestAMoveThatCannotBeRecordedIsUndone`).
- N2: o rollback do `release prepare` retira as entradas que a própria execução publicou. `RecordRelocationUndoable` só oferece retirar o que a chamada criou (`TestARelocationThisCallWroteIsTheOneItRetracts`).
- N3: a resolução para no primeiro destino vivo, e um movimento de volta não vira ciclo (`TestAMoveBackResolvesToTheLivePath`).
- N4: a entrada é carimbada com a hora do commit em que o movimento é feito, então movimentos iguais a partir de um mesmo HEAD gravam os mesmos bytes (`TestEqualMovesFromOneHeadWriteTheSameBytes`).
- N6: diretórios companheiros são registrados como diretório. O teste cobre a API; a ligação no `spec-format` (`info.IsDir()`) não tem teste de integração.
- N8: só um diretório fora do Git ou um HEAD confirmado como não nascido contam como "nada a registrar"; um HEAD ilegível é erro e impede o movimento (`TestAnUnreadableHeadIsNotAnAbsentHistory`).

As mutações de N1, N2, N3, N4 e N8 reprovam.
- 2026-12-10 (rodada 23): N501 — na resolução de um caminho gravável, os saltos da cadeia de movimentos deixaram de ser presos a um só digest. O resultado da validação, reescrito entre duas relocações, agora resolve até o fim da cadeia, e a leitura presa ao conteúdo continua recusando dois conteúdos. `TestAWritablePathRewrittenBetweenMovesResolves` cobre o caso, e a mutação reprova.
- 2026-12-11 (rodada 26, rejulgamento por mérito): R8Capacity o escritor recusa uma entrada que levaria a listagem além do teto do leitor, e o leitor lista em blocos e para ao passar dele (TestTheJournalStaysWithinTheReadersCeiling, mutação morta); R8ConfinementFixture o teste do ancestral ligado usa um commit válido e exige a recusa do confinamento; R8Backlog os follow-ups de spec-format (já entregue) e de capacidade passam a done.
- 2026-12-11 (rodada 22, N401, reavaliado na rodada 27): o rollback do release prepare descartava o erro de cada retração, e uma entrada de movimento desfeito ficava no journal sem aviso. Agora o rollback diz quantas e quais entradas ficaram e pede que sejam removidas antes de preparar de novo. TestAReleaseRollbackReportsAFailedRetraction; a mutação reprova.
- 2026-12-11: a mensagem de rollback incompleto (N401, 00e106dc6) imprimia direto no stderr e subia a linha de base de TestDirectPrintSitesOnlyShrink; agora passa pelo Failure do renderer. Suíte completa do pose-mcp verde fora isso.
- 2026-12-11 (R4): o arquivamento de conhecimento (b0442dec0) gravou as realocações, mas a checagem de existência do contrato de entrega não lia o diário, e sete specs fechadas que declaram handoffs e decision-logs arquivados reprovaram o check --strict. Agora o grafo de entrega segue a cadeia do diário até um destino rastreado (aresta relocated-to); um movimento não gravado, ambíguo ou um diário ilegível continuam sendo artefato ausente. TestADeclaredArtifactTheEngineMovedExistsWhereTheJournalSays; as mutações reprovam.
- 2026-12-11: Round 28 JournalObjectBinding: journal and relocation reads open without following a final link or waiting on a FIFO, and refuse an object other than the one checked.
- 2026-12-11: Round 28 ReleaseLedgerBypass, ReleaseRollbackDataLoss, GraphLayoutAndRename, GraphDanglingEdge, GraphRepeatedScan, JournalGraphDiagnostics: one journal index per graph with directory moves and layout-2 endpoints, renamed claims resolve, destinations are nodes, an unreadable journal is reported, a ledger-refused fragment is not cleared by a move, and a rollback keeps what it cannot restore.
- 2026-12-11: Round 28 GraphJournalAuthority, GraphMoveIntegrity, MigrationCapacityPreflight: only committed records whose destination keeps its digest resolve, divergent records for one destination resolve nothing, and the migration preflight refuses a plan the journal cannot take.
- 2026-12-11: Import order left unformatted by the rollback-retract fix.
- 2026-12-12: Round 28 BacklogRemainder: the two wont-do rows describe behaviour round 20 shipped (N3 resolves to the live path, N4 stamps the commit time); both are done, with their tests.
- 2026-12-12: Round 30 J12Authority: a journal record counts only at its exact path in HEAD and with no staged or unstaged change against it. J12Conflict: divergence is judged among authoritative records, and a record the graph does not resolve through still counts for a source moved to two places, so a committed fork stays ambiguous. J12Target: a file move whose present destination is not a bounded regular file with the recorded digest (a link, an oversized file) is not resolved through. J12Chain: a chain resolves only while each file hop carried the first move's digest. J12Output: a followed results move must keep the file name and stay in the instance, so validation never writes over an unrelated file. J12Overwrite: spec-format moves through a handle on the project root and refuses an existing destination, so a linked parent cannot take the rename outside and an undo loses no bytes. Tests TestOnlyTheCommitAuthorizesAndOnlyARegularDestinationCounts (both authority layers removed fail it; each alone suffices), TestAChainCarriesOneFileAndAForkStaysAFork, TestAResultsMoveOutsideTheInstanceIsNotFollowed, TestASpecFormatMoveNeverReplaces; a mutation fails each.
- 2026-12-12: Round 30 J12Ledger: a renamed claim whose new path is a pending fragment is resolved by the release ledger, with its owner and digest checks, before any journal move. J12Capacity: the migration preflight counts every name the journal directories list, the records the plan adds (an identical one already held is not written) and one temporary slot, the writer's own arithmetic, once per directory. J12Rollback: each journal record's retraction belongs to the fragment it moved; the rollback retracts the records of the fragments it brought back, keeps only those of the fragments it could not, and names a kept record only where there is one. J12Operation: a schema 2 entry with no operation is refused at both boundaries (R1). Tests TestARenamedPendingFragmentGoesThroughTheLedger, TestTheMigrationReservesItsJournalRecords (updated to the writer's count), TestARollbackRetractsTheRecordsOfWhatItRestored, TestASchema2EntryNamesItsOperation; a mutation fails each.
- 2026-12-12: Round 31 J13Output: the delivery policy follows a journaled results move only within the instance, with the file name and the name of its results directory kept, so a move to .pose/fixtures/delivery-validation.json is not followed and validation never overwrites it. TestAResultsMoveOutsideTheInstanceIsNotFollowed extended (mutation: FAIL).
- 2026-12-12: Round 31 J13Replace: renameNoReplace replaces the separate Lstat and Rename: a file is linked at the destination, failing on an occupied name, then removed at the source; a directory takes its destination by an exclusive Mkdir and the rename replaces only that empty directory; the rollback uses the same step, so a recreated source is never replaced. Test TestASpecFormatRenameNeverReplaces (mutation: FAIL).
- 2026-12-12: Round 31 J13Publication: under the journal lock the relocations directory is opened from the project root without following a link (OpenInstanceDir), checked to be the directory the path lists, and the temporary file, the link and the removal go through that handle; the undo removes only the file the publication linked (its stat witness) and leaves a replacement of the same name. Test TestAJournalEntryIsPublishedAndUndoneThroughItsDirectory (mutations: FAIL).
- 2026-12-12: Round 31 J13Snapshot and J13Inherited: a chain's tracked destination resolves only when the worktree holds there a bounded regular file with the digest the chain's first file move carried, so a directory hop to other bytes or an index name over a deleted file is no destination. J13Fork: a committed record changed or removed in the worktree is read from HEAD and still counts for a source moved to two places. J13Fallback: a source whose own file record is not resolved through is not resolved by a containing directory move. Tests TestAnUntrustedFileRecordIsNotReplacedByItsDirectoryMove, TestAChainEndsAtTheBytesItsFileMoveCarried, TestDeletingOneSideOfACommittedForkKeepsItAmbiguous (mutations: FAIL).
- 2026-12-13: Round 31 J13Reason (follow-up triaged fix): a committed move whose destination holds other content, or cannot be read as a bounded regular file, keeps that cause; the existence finding names where the journal moved the artifact and why, and its remedy is to restore the destination's content or record the change, not to commit a missing file. Tests TestAChangedDestinationIsNamedAsTheCause, TestAJournalReadNamesAChangedDestination (mutations: FAIL).
- 2026-12-13: Round 32 blocker N1405 (regression of b53008035): the recovery of a committed record changed in the worktree reads only direct records of the relocation journal, never a nested file, and reads the blob's size before its bytes, so a large file is refused without being buffered and an unrelated nested file cannot poison the journal. TestANestedJournalFileIsNotRecovered (mutation: FAIL).
- 2026-12-13: Round 32 blocker N1403: on Linux a spec-format move, and its rollback, is renameat2 with RENAME_NOREPLACE through the descriptors of both parents inside the project: nothing is linked and then removed by name, so an editor saving a new source meanwhile keeps it and no cleanup deletes a destination by name. A file system without the flag, and other platforms, keep the claimed move of 587e11b91 (TestAFileMoveIsOneStepWhereThePlatformHasIt; vet for darwin passes).
- 2026-12-13: Round 32 blocker N1404: the witness of a published entry is read from the handle of the file this call wrote, not looked up by name after the link; the undo moves whatever the name holds aside in one step and removes it only when it is that object, same file, modification time and size, so a reused inode does not pass; a replacement goes back to its name, or stays aside and is reported when the name was taken again, never deleted (TestAnUndoKeepsAReplacedEntry, mutation: FAIL).
- 2026-12-13: Round 32 blocker N1402: a relocated delivery results path is followed only to a destination authorized whole, independently of the journal: the recorded path, the layout's own location for it, or the same path in the knowledge archive in either layout's spelling. A move to .pose/fixtures/results/delivery-validation.json, which shares the file's and its directory's names, is no longer followed, so validation never publishes over it (TestAResultsMoveOutsideTheInstanceIsNotFollowed extended; mutation: FAIL).
- 2026-12-13: Round 32 blocker N1401: among the committed relocation records, the end of each chain is held to the same commit: a file move must end at a regular blob of HEAD with the digest it carried, a directory move at a tree of HEAD; a destination only staged or only in the worktree, and a chain of directory moves, no longer resolve through unverified (committedDestinationProblem, TestAMoveEndsAtWhatHeadHolds, mutation: FAIL).
- 2026-12-13: Round 32 N1402 follow-up: the full suite at 9c4e74c35 failed only TestPosePathLiteralsOnlyShrink, on the .pose/ literals resultsDestinationAuthorized added; the layout-1 instance directory is now derived from layoutDeclarationRel. The guard and the results tests pass.
- 2026-12-13: Round 33 N1503/N1504: renameExclusivePath moves in one step that refuses an occupied destination on Linux (renameat2 RENAME_NOREPLACE), macOS (renamex_np RENAME_EXCL) and Windows (MoveFileEx without replace). A file system without such a step no longer links and removes: the move is refused, so a save between the steps is never deleted. The fragment rollback moves back through it instead of checking vacancy then replacing. Tests TestARestoredFragmentNeverReplacesASavedOne (mutation fails) and TestAFileIsNotMovedWithoutAOneStepMove.
- 2026-12-13: Round 33 N1501: the file a chain stops at is read in HEAD (committedBlobDigest), with or without a carried digest; a file only staged at the end of a committed directory move, or a staged intermediate, resolves nothing. Test TestAChainStopsOnlyAtACommittedFile (mutation fails); the round 31 chain test commits its fixture.
- 2026-12-13: Round 33 N1511: the canonical results directory is made and opened component by component without following a link, and the path published through must still name that directory (SameFile); an authorized spelling whose parent links to fixtures is refused and the file behind the link kept. Test TestResultsAreNotPublishedThroughALinkedParent fails without the fix.
- 2026-12-13: Round 33 N1502 (medium, regression of 9c4e74c35, fixed on merit): before a chain's end is held to HEAD, the directory moves that carried its destination on are applied, so src/a to docs/a followed by docs to arch is checked at arch/a, with the content the file move carried, instead of refused at the absent docs/a. TestAFileMoveEndsWhereALaterDirectoryMoveCarriedIt (same and other content); mutation fails.
- 2026-12-13: Batch round 34: N161 (validation results are staged and renamed through the results directory handle that was checked, never reopened by name; the governance guard passes the held handle on), N162 (the one-step move opens both parents without following a link on Linux and Darwin, renameatx_np with RENAME_EXCL on Darwin; Windows refuses a linked parent before the move and moves back a file the project no longer reaches; other platforms do not move a file), N163 (a file move's chain ends at its first live stop in HEAD, hopping by the nearest moved parent, so a directory moved before the file arrived never claims it). Darwin and Windows were only cross-compiled, not run.
- 2026-12-13: Batch round 35: Stage17 (the held-directory publisher renames its staging name only while it still names the synced file, by identity, size and time; a replacement is left alone), Sync17 (no directory sync on Windows, as syncRootDir), Space17 (a destination's inherited hops are walked one at a time up to the first live stop, bounded by relocationMaxHops and a 4096-byte path), Win17 (Windows refuses the spec move it cannot confine, leaving the file for the operator). Sync17 and Win17 were cross-compiled only.
- 2026-12-13: Batch round 35 follow-ups Temp17 (the relocation journal and the held-directory publisher stage under decimal suffixes, which IsPublisherStaging recognizes, so an interrupted write is not counted as an index input; no dedicated test) and Docs17 (renameNoReplace's comment says it only uses the platform's exclusive move).
- 2026-12-13: Batch round 36 Win18 (and knowledge Windows6, which reaches the same function): both parent directories are opened through the project's root, which refuses a link or junction that leaves it; the source is opened relative to its parent's handle without following a link at its name; and the rename names the destination relative to its parent's handle with ReplaceIfExists off. This restores migrations and archive moves on Windows without the path-based gap Win17 found. Cross-compiled only: no Windows run.
- 2026-12-13: Batch round 36 Stage18: once renamed, the name is opened through the held directory and must be the staged file, regular, of the written size and bytes; a staging file swapped or edited in place between its check and the rename is caught, and the write is staged and published again over it, up to three times, else the publication fails.
- 2026-12-14: Batch round 37 relocation Stage19: the result already at the name is linked aside through the held directory before any attempt; if every attempt publishes bytes that are not what was written, the prior result is renamed back (only while the aside is still that object), and with no prior result a bad published object that is still the staged one is removed; on success the aside is removed. Fifo19: the published name is opened without blocking, so a FIFO never stalls the check. Both tested; mutants killed.
- 2026-12-14: Batch round 37 follow-up relocation Clean19, fixed on merit: the staging name is removed on failure only while it is still the file this write created, so a replacement put there before an error is left. Tested with a replacement of another inode; mutant killed.
- 2026-12-14: Batch round 37 follow-ups relocation Reservation19 and Docs19, fixed on merit: the directory fallback removes its reservation after a failed rename only while it is still the directory reserved, so a file put in its place stays (tested, mutant killed); the renameNoReplace comment now says a directory falls back to a reserved destination.
- 2026-12-14: Batch round 38 relocation Backup20: a prior regular result that cannot be linked aside fails the publication before anything replaces it. Retry20: every object this call published is remembered across a failing attempt, so a bad publication with no prior result is removed even when the next attempt errors. Restore20 (regression of e8a2012a0): the rollback puts the prior result back only over an object this call published; another writer's result is left. Each tested; mutants killed.
- 2026-12-14: Round 40 seal: the removal witness of archive_move_linux.go was refused because the merge of review batch 20261214T050727-2b610968, a branch cut before the deletion, differs from that branch; a later commit now touches a removed path only when it differs from a parent that already holds the deletion.
- 2026-12-14 — batch round 42, relocation Swap21: publishOnceInHeldDir returns what its rename put at the name, and the publication counts it as its own, so a staging file replaced between its last check and the rename is put back over by the prior result when the retry fails, never mistaken for another writer's. Test publish_held_dir_round42_test.go.
- 2026-12-14: round 43: Ownership22 fixed; what the rename put at the name is ours only when it is the staged file, an unproven one is never retried over nor undone and the prior result stays aside
- 2026-12-14: round 44: Swap23, Retry23, Undo23 and Literal23 fixed; staging in a private directory, no retry over another writer, rollback by claim and link, literal pathspecs in HEAD lookups
- 2026-12-14: round 45: the round-44 entry overstated Swap23, since the rename still went through the staging directory's name; Swap24 publishes by renameat from the held staging directory (a plain rename where the system has none), Retry24 makes one attempt and undoes a failed check, Undo24 leaves a name holding none of the write's objects untouched and says why, Prefix24 looks HEAD up relative to the project root; mutants s24, u24, r24 and p24 killed
- 2026-12-15: round 45: the same-user races of the publication recorded under Accepted limits (L1), per the ADR local-disk-operations-trust-the-same-user
- 2026-12-14: os testes da rodada 35 de publicação passam a mexer só no diretório privado de staging, não na cópia do resultado anterior, cuja ordem de nome os fazia falhar às vezes; pacote internal/pose inteiro passou.
- 2026-12-14: rodada 45, Swap24/Retry24/Undo24/Prefix24.
- 2026-12-15: Accepted limits L1 pela ADR local-disk-operations-trust-the-same-user.
- 2026-12-15: rodada 46 Stage25 (diretório aberto conferido por dono e acesso 0700) e Windows25 (teste Unix separado; fora do Unix, recusa ou erro de incerteza); mutante s25 morto; compilação de teste windows ok, execução no Windows não observada
- 2026-12-15: L1 selada no formato 'Accepted because' (o bundle da rodada 46 avisava que não estava selada)
- 2026-12-15: rodada 47 Win26, decisão do mantenedor 'Limite + aviso': L2 nas Accepted limits, ADR local-disk-operations-trust-the-same-user ganha o ponto 5, pose doctor lê a DACL de .pose/ no Windows e avisa outra conta com escrita; leitura de DACL só compilada e vetada, execução no Windows não observada
- 2026-12-15: rodada 47 Mode26 (teste aceita o modo do Windows), Cleanup26 (o diretório de outro não é removido; mutante c26 morto) e Docs26 (comentário)
- 2026-12-15: o publish da rodada 47 falhou em TestPosePathLiteralsOnlyShrink (literal .pose/ no doctor); corrigido
- 2026-12-15: rodada 48 Mask27: FILE_ADD_SUBDIRECTORY no dirWriteMask; classificador de ACE num arquivo sem tag, testado no Linux; mutante m27 morto
- 2026-12-15: rodada 48 Comment27

## 7. Final Report

### Delivered scope
O journal de realocação, sua resolução com conferência de digest e conflito, a conferência de transcripts movidos e a entrada `relocations` do índice.

### Files and modules changed
`pose-mcp/internal/pose` (journal, transcripts, índice, classificação).

### Validation executed
Os testes do journal e a suíte. Revisão e fechamento aguardam o lote.

### Residual risks
Seguem o journal: a leitura do assunto de um bundle de revisão, a conferência de transcripts e o caminho de resultados da política de entrega (este sem prender o conteúdo ao digest do movimento, porque cada validação o reescreve). Fragmentos de changelog pendentes nunca seguem o journal: só o ledger de arquivamento da release os resolve. Os demais leitores entram pelo resolvedor de caminhos do layout.

### Follow-ups
- [done] spec-format records the move before it renames, or undoes the rename when the record fails, and exits non-zero on an item error (batch round 14, spec-move-left-unrecorded). Shipped: spec_format.go records with RecordRelocationUndoable, undoes the move when the record fails and reports the item error (batch round 26, R8Backlog). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] release prepare publishes its journal entries with the notes and manifest, so a rollback removes them too (batch round 14, release-rollback-leaves-records): the rollback retracts the entries it published, last first (batch round 20, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] A folder-to-flat-to-folder round trip resolves a sealed reference to the intermediate path (batch round 14, legitimate-reverse-move-reported-as-cycle): shipped in round 20 N3, the resolution stops at the first live destination and a move back is no cycle (`TestAMoveBackResolvesToTheLivePath`; round 28, BacklogRemainder). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Equivalent moves made on two branches from the same head merge without an add/add conflict (batch round 14, equivalent-moves-at-shared-head-conflict): shipped in round 20 N4, an entry is stamped with the time of the commit the move starts from, so equal moves from one head write the same bytes (`TestEqualMovesFromOneHeadWriteTheSameBytes`; round 28, BacklogRemainder). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The journal enforces its capacity before publishing and bounds the directory enumeration (batch round 14, a low the reviewer accepted). The writer refuses an entry that would take the listing past the reader's ceiling, and the reader lists in chunks and stops past it (batch round 26, R8Capacity, TestTheJournalStaysWithinTheReadersCeiling). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Report an incomplete rollback when retracting journal entries fails (batch round 22, N401): the rollback names each entry it could not retract and asks to remove them before preparing again. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] Recover a multi-file spec migration as one item when a companion move fails after the spec moved (batch round 22, N402): spec-format exits non-zero on the item and reports the remaining files, and each move it made is recorded, so nothing is lost or unrecorded; a transaction across files adds rollback paths for a one-off migration. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] Tell a later legitimate move after a round trip from a conflicting one when content changed (batch round 22, N406): a changed artifact is a new artifact for the journal, which binds a move to its content. (owner:@pose-maintainers crit:low review:2027-01-31)
