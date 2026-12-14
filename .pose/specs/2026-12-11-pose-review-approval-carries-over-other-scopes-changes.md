---
slug: pose-review-approval-carries-over-other-scopes-changes
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-prepares-in-a-worktree
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:review-approval-carry
---

# Spec: A aprovação de uma spec em andamento sobrevive às mudanças de outras specs

## 1. Intent

### Goal

Uma spec em andamento que foi aprovada continua aprovada quando outra spec muda, depois da aprovação, um arquivo que as duas compartilham. Volta à revisão só quando muda algo que é da própria spec: os commits dela, as seções semânticas, o plano ou os change sets.

### Business value

Na rodada 25, três specs aprovadas (activity-sink-delivery, brief-18 e cache-family) apareceram como `superseded` na rodada seguinte. Nenhuma mudou: commits de outras specs alteraram POSE.md, settings.go e layout_migration.go, que elas também tocam. Cada uma ia custar outra revisão completa sem nada novo a revisar. O usuário decidiu, em 2026-12-11, que a aprovação acompanha os trechos da própria spec.

### Constraints

Vale só para spec em andamento. Spec concluída já tem a regra de aprovação retida. A aprovação carregada precisa ter sobrevivido aos mesmos gates da retida: histórico de atestações completo, filhos de pé e manifesto federado igual. O bundle preparado agora não pode ter blockers. Toda spec em que um commit depois da aprovação toque um caminho atribuído a ela, sem trailer de outra spec ou com o trailer dela, volta à revisão.

### Non-goals

Revisar, na spec aprovada, o efeito cruzado da mudança de outra spec no mesmo arquivo. Esse efeito é revisado na spec que fez a mudança.

## 2. Requirements

- R1: `pose review verify` de uma spec em andamento aprovada dá `ready-to-close`, com aviso de que a aprovação foi carregada, quando, desde o bundle aprovado, só commits com trailer de outras specs mudaram os caminhos dela, e a atribuição, a projeção do escopo, o plano, os change sets e a base continuam iguais. A prova do run que aprovou continua valendo nesse caso.
- R2: Um commit da própria spec, ou sem trailer de outra spec, num caminho atribuído a ela depois da aprovação, a devolve à revisão.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-approval-carries-over-other-scopes-changes.md
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/cli/review_approval_carry_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- created: pose-mcp/internal/pose/review_carry_reason_round28_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/cli/review_approval_carry_anchor_round30_test.go
- created: pose-mcp/internal/pose/carry_walk_paths_round30_test.go
- created: pose-mcp/internal/pose/carry_rename_round31_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round31_test.go
- created: pose-mcp/internal/pose/review_run_governs_round31_test.go
- created: pose-mcp/internal/pose/approval_anchor_content_round31_test.go
- created: pose-mcp/internal/cli/review_approval_carry_batch_round31_test.go
- created: pose-mcp/internal/pose/approval_carry_reason_round32_test.go
- created: pose-mcp/internal/cli/review_approval_carry_live_round32_test.go
- created: pose-mcp/internal/pose/hidden_index_round32_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round33_unix_test.go
- created: pose-mcp/internal/pose/approval_carry_anchor_round33_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round34_unix_test.go
- created: pose-mcp/internal/pose/approval_carry_checkout_round34_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round36_unix_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round39_unix_test.go
- created: pose-mcp/internal/pose/review_live_checkout_round40_unix_test.go

### Delivery targets
- capability:review-approval-carry module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Carregar a aprovação em `VerifyReviewBundle` (R1)
- [x] Aceitar a prova do run quando a aprovação carrega (R1)
- [x] Recusar quando a própria spec mudou desde a aprovação (R2)

## 5. Decisions
- D1: A comparação usa a atribuição por blob da spec, e não o patch inteiro. O patch e a árvore incluem o que outras specs mudaram nos arquivos compartilhados.
- D2: Os commits desde o head aprovado que tocam caminhos da spec precisam todos ter trailer de outra spec. A atribuição sozinha não vê um commit da spec que ainda não foi indexado.
- D3 (rodada 28, Carry2Exact): o carry-over só se aplica quando nenhum bundle selado corresponde ao conteúdo atual. Um bundle aprovado cujo conteúdo é exatamente o atual (por exemplo, depois de uma mudança desfeita) é a aprovação desse conteúdo, não um carry-over, e a verificação o aceita como sempre: a R2 trata de commits que mudaram o que foi aprovado, e um conteúdo idêntico não mudou. Aplicar a regra de histórico também nesse caso invalidaria aprovações de conteúdo idêntico em todo o motor, fora do escopo desta spec.
- D4 (rodada 28): o carry-over exige spec `in-progress`, histórico completo (não raso), trailers que nomeiam uma spec válida e existente, a caminhada sobre todos os caminhos do subject dos dois bundles (os dois lados de um renome), as mesmas entradas consumidas, gates e contratos, e parte do checkout selado. O caminho de prova mantém as checagens de autoridade da verificação sem verificar runs de novo: o histórico de bundles lido inteiro, o bundle do run não substituído nem seguido de bundle atestado, e o manifesto federado aprovado. As leituras de entradas num commit leem a presença na listagem da árvore e passam pela captura governada, limitada em bytes e tempo.

## 6. Validation

### Strategy
Fixture de lote: beta é aprovada com o close retido. Um commit de alpha num arquivo de beta mantém a aprovação (R1). Um commit de beta no mesmo arquivo a derruba (R2). As duas mutações, uma que desliga a recusa da própria spec e outra que desliga a aceitação da prova do run, reprovam o teste.

### Requirement trace
- R1 [satisfied] test:TestAnApprovalCarriesOverAnotherSpecsChange
- R2 [satisfied] test:TestAnApprovalCarriesOverAnotherSpecsChange

## 7. Final Report

### Delivered scope
2026-12-11: a aprovação de uma spec em andamento passa a ser carregada quando só mudanças de outras specs moveram os arquivos dela. A prova do run que aprovou é aceita nesse caso.

### Execution log
- 2026-12-11: spec aberta por decisão do usuário (opção "só os trechos da spec"), depois de medir que as aprovações da rodada 25 caíram por mudanças de outras specs em arquivos compartilhados, e não pela edição do rastreio.
- 2026-12-11 (rodada 27, RC-01/RC-02 high, RC-03): o carry-over exige que o head aprovado seja ancestral de HEAD, recusa qualquer commit desde ele que nomeie a própria spec (qualquer caminho, inclusive renomeado ou fora da atribuição) e lê os caminhos atribuídos com --full-history, tudo pela captura governada com limite de 64 MiB e 2 min. Na prova de um run aprovado, o fallback do carry-over não dispensa mais toda falha de ReviewRunStillGoverns: registro, identidade e HEAD da origem, bundle, policy e materialização continuam exigidos; só a comparação com o assunto de hoje é dispensada, e a materialização é verificada no commit selado (verifyBundleAtCommit), não no worktree que outros escopos mudaram. TestACarriedApprovalStillNeedsItsHistoryAndPolicy: commit da spec fora da atribuição e policy alterada derrubam a aprovação; as duas mutações reprovam.
- 2026-12-11: Round 28 Carry2Renames, Carry2Shallow, Carry2Lineage, Carry2Inputs, Carry2Material, Carry2Anchor, Carry2ReadBudget, Carry2Status, Carry2Trailer fixed; Carry2Exact answered by D3.
- 2026-12-12: Round 28 Carry2Diagnosis: verification keeps a bounded reason when an approval is not carried (unreadable history, child blockers, no approved bundle, own changes, a fallen approval). Carry2Manual: the current-assurance paragraph of the English and Portuguese manuals and their distributed copies names the carried-approval exception.
- 2026-12-12: gofmt after aba3cb77b.
- 2026-12-12: Round 30 C41/C42: the carry walk is carryWalkPaths, every subject path of both bundles with both sides of a rename, never an empty pathspec. C43: a carried run proof verifies the sealed commit's objects and the live checkout against current HEAD's records, so an executable bit Git does not report under core.fileMode=false does not hide behind the carry. C45: the walk anchor, advisory provenance the bundle digest leaves out, must precede the commit that first landed the approved bundle's record; the retained review already refuses an edited record, so this is a second layer whose mutation survives alone. C46: inputs at the sealed commit are read through the store's operation capture. C47: carryableDecision admits an approval with reservations the sealed gates allow, as the attestation gate does. C49: the proof path stops the carry at a newer seal of today's content, attested or not, as verification does (no dedicated test: issuing a run proof after an unattested reseal needs a fixture of its own; C46 likewise, the test store reads native files). Tests TestTheCarryWalkCoversBothSidesOfARename, TestACarriedDecisionIsTheGatesApproval, TestACarriedProofStillReadsTheLiveCheckout, TestAMovedAnchorDoesNotCarryAnApproval.
- 2026-12-12: Round 30 follow-through: approvalAnchorPrecedesRecord names the review-bundles directory with InstanceRel instead of a .pose literal, which TestPosePathLiteralsOnlyShrink refused in the full suite.
- 2026-12-12: Round 31 Rename: verifyBundleAtCommit checks the old side of a rename by OldPath (Path for older bundles), so a carried proof with a retained rename no longer hands Git an empty pathspec. Test TestARetainedRenameIsVerifiedByItsOldPath (mutation: FAIL).
- 2026-12-12: Round 31 Live: liveCheckoutDiffersFromHead compares each live regular file's bytes with its blob in HEAD (CRLF tolerated), so an assume-unchanged edit cannot carry, and requires each submodule to have HEAD's gitlink checked out with no change of its own. Reads: its ls-tree, rev-parse and status reads go through the store's bounded operation capture with a timeout. Tests: TestACarriedProofStillReadsTheLiveCheckout extended, TestALiveCheckoutCheckReadsSubmodules (mutations: FAIL). The Reads bound itself has no dedicated test.
- 2026-12-12: Round 31 Seal: runBundleStillGoverns refuses a carried proof when any seal in the scope's history holds today's content, an exact match or one differing only by its implementation identity (sealedBundleMatches, governingSealedBundle), wherever it sits in the lineage; later bundles are compared the same way. Test TestASealOfTodaysContentStopsACarriedProof (mutation: FAIL).
- 2026-12-12: Round 31 Anchor: approvalAnchorHoldsReviewedContent authenticates the walk anchor by content: the tree at the anchor holds every subject entry of the approved bundle as reviewed (file digest, submodule pin, removed paths and rename sources absent), so an anchor moved onto a commit carrying an untrailed edit, even the record's first landing, carries nothing. Test TestAnAnchorMustHoldTheReviewedContent (mutations of the byte and absence checks: FAIL). A mutation removing the call survives the CLI fixture, where the C45 record-precedence layer refuses the same moved anchor first.
- 2026-12-12: Round 31 Batch: approvalCarriesHere takes the checkout the approving run verifiably reviewed (its batch-head SealedCommit, from the run in the proof path and from the attestation's run in verification); once it descends from the bundle's anchor, is in HEAD's history and holds the reviewed content, both walks start there, so an untrailed edit reverted before the batch was prepared no longer blocks later drift. Test TestACarryWalksFromTheReviewedBatchHead (mutation: FAIL).
- 2026-12-13: Round 32 Reason6, Manual6 (follow-ups triaged fix): approvalCarriesHereWhy gives each refusal its own reason (a shallow or unreadable history, an anchor that does not hold, a commit of the scope's own trailer, one without another spec's trailer, named by its hash), and review verify reports it instead of blaming the scope's movement for every case; the manual says a sealed approved bundle whose content is exactly the current one is that content's approval, not a carry-over (D3), in both languages and the scaffold. Test TestADeclinedCarryOverSaysItsCause (mutation: FAIL).
- 2026-12-13: Round 32 blocker Local6: the carry decision itself, with a run or a permitted non-run attestation, reads HEAD through the carry's capture and compares the prepared files with HEAD's blobs byte for byte (liveCheckoutDiffersFromHead), so an assume-unchanged or skip-worktree edit with a clean status and empty logs carries nothing. TestAHiddenEditDoesNotCarryAnApproval covers the run-backed path end to end, where the bundle lookup already declines the hidden edit; its mutation of the new check survives there, and the non-run attestation path the finding names has no dedicated fixture.
- 2026-12-13: Round 32 blocker Child6: the live check of a carried approval reads each pinned submodule's index flags and declines the carry when the child marks an entry assume-unchanged or skip-worktree, whose edit status cannot see; with Local6 this check now runs on every carry, the run-backed fallback included (hiddenIndexEntry, TestAHiddenIndexEntryIsFound, mutation: FAIL). The child is declined as ambiguous rather than compared byte for byte, and nested children below it are judged by its status only.
- 2026-12-13: Round 32 blocker Anchor6: when no run bound the reviewed checkout and the bundle's checkout anchor is past its change-set head, every commit between them that touched the scope's paths must name another known spec; an untrailed edit and its revert before the record landed leave the bytes equal and the anchor past both, so such an anchor is declined as ambiguous instead of skipping both touches. No dedicated test reaches this step (its fixture needs a landed record and a non-run checkout); the pose and cli carry tests pass.
- 2026-12-13: Round 33 Child7: the submodule status of a carried approval runs with core.fileMode=true, passed on to nested children, so a chmod in a child configured with core.fileMode=false is a change of its own. Test TestAChildModeChangeIsSeenWhateverItsFileMode; mutation fails.
- 2026-12-13: Round 33 Anchor7: for a carry no run bound, the ambiguity walk starts at the last commit up to the anchor that carries the scope's own trailer and touches its paths, not at the subject head the digest leaves out; a subject head set to the revert of an untrailed edit no longer skips the walk, and no such commit is ambiguous. Extracted unboundAnchorAmbiguity; test TestAnUnboundAnchorIsJudgedFromTheScopesOwnCommit; mutation fails.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Batch round 34: Anchor8 (the walk's start is the newest candidate whose trailer names exactly the scope; beta-extra is not beta), Nested8 (a carry's live check follows nested submodule pins all the way down; the run-proof carry waives only a subject that drifted), Checkout8 (an ordinary run that sealed the bundle's checkout commit binds the anchor as a batch-head run does). The drift restriction has no discriminating test: its mutant survives.
- 2026-12-13: Batch round 35: Anchor9 (the walk's start must be a commit of the change sets the approved bundle names, as the index records them; a later trailer-tagged revert outside them leaves the anchor ambiguous), Spacing9 (the start's prefilter greps the trailer prefix alone; the exact parse decides), Mode9 (each submodule and nested submodule's tracked files must be materialized with the execute bits their pins record, any execute bit counting), Identity9 (an unchanged scope is recognized by its sealed identity, sealedBundleMatches, so a declared implementation the preparation omits still waives no live-check failure; no dedicated test).
- 2026-12-13: Batch round 36 approval N1: the live carry check compares each pinned submodule's files with what its pinned commit writes, all the way down (gitMaterializedChangesForInContext), so a line made CRLF under text eol=lf, cleaned back by Git with status clean, is a differing checkout. N2: a subject path HEAD does not record must be proven absent from the checkout in the live comparison; a recreation under an ignore rule carries nothing. Both tested; mutants killed.
- 2026-12-13: Batch round 36 N1 follow-through: the recursive byte comparison of a pinned submodule runs after the mode, hidden-entry and nested-pin checks, so their specific diagnostics come first (TestAGrandchildHiddenEditIsSeen, Mode9, failed in verify_push with the generic byte message); a byte-only difference such as a CRLF line is still caught.
- 2026-12-14: Batch round 37 approval Link11: the live carry comparison refuses a subject entry that is a link (its hashed target can change with no commit; dispatch inputs refuse links too); tested, mutant killed. Inputs11: every consumed governed-config, review-profile and rule input of the prepared bundle passes the same live regular-file check (verifyDispatchInput) the ordinary verification makes, so a rule replaced by a link to identical bytes does not carry; no carry-level test (verifyDispatchInput's link refusal is tested on the dispatch path).
- 2026-12-14: Batch round 38 approval Absent12: a sealed removal passes only when its path is proven absent (ErrNotExist); one that cannot be inspected carries nothing. OldPin12: the removed sides are checked before submodule entries are skipped, so a renamed submodule's old path recreated under an ignore rule is caught. Pin12: a submodule whose path, or a directory above it, is a link is refused before Git runs in it, as the ordinary dispatch refuses. Tested; three mutants killed.
- 2026-12-14: Round 39 Gone13: a removed path and a rename's old side must be absent from the checkout and from the commit compared, sealed or HEAD; deleting the path from the checkout alone no longer carries an approval.
- 2026-12-14: Round 39 Ancestor13 and Parent13 (follow-ups fixed now): a removed path, and a path the commit lacks, are proven absent through real directories only: a missing directory above proves the absence, as a fresh checkout of a witnessed deletion leaves it, and a link above proves nothing.
- 2026-12-14: Round 40 Literal14: the tree reads of the carry (removed sides, entries, submodules, the commit's inputs and the approval anchor) pass --literal-pathspecs, so a path such as :old.go is that file and never pathspec magic. Tested in both checkout states.

### Follow-ups
- [open] Round 33 Batch7: requiring every digest at both snapshots rejects a shared entry changed between them on the next eligible edit, waits because selecting the authenticated snapshot per entry changes the carry proof's contract, which needs its own decision record (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 Rename7: a rename-only subject gets no attribution, so an eligible edit to the destination fails before either side is walked, waits because proving the rename from its change set needs rename attribution in the path attribution model, a change of its own (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 View7: a file growing or replaced after Lstat bypasses the byte limit and the operation view, and the proof rereads HEAD outside capture, waits because moving the proof onto the captured bounded view is part of the stage-2 restructuring of governance reads planned for Phase B (owner:@pose-maintainers crit:medium review:2027-01-31)
