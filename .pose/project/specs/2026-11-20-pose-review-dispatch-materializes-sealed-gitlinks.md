---
slug: pose-review-dispatch-materializes-sealed-gitlinks
status: done
created_at: 2026-11-20
started_at: 2026-11-20
depends_on: pose-review-subject-submodule-classification
priority: 1
components: pose-mcp
delivers: capability:review-dispatch-materializes-sealed-gitlinks
completed_at: 2026-12-13
---

# Spec: Materialize sealed gitlinks during review dispatch

## 1. Intent

### Goal

Allow a governed review to reach the reviewer when its sealed subject includes a materialized gitlink. A detached checkout of the parent commit currently leaves an empty directory at the gitlink and fails worktree identity verification.

### Business value

Harne8 can obtain native governed approval for changes that include a pose-dist pin.

### Constraints

Keep the selected origin, sealed commit, setup deadline, checkout verifiers, process containment and resource cleanup authoritative.

### Non-goals

Initialize unrelated submodules, resolve a remote URL or review changes inside a submodule.

## 2. Requirements

- R1: Materialize each scoped gitlink at the commit recorded in the sealed parent tree and bound to the subject digest. Use only committed objects already available in the selected local origin, including nested gitlinks required to verify the scoped repository.
- R2: Keep Git metadata private to the run and give equivalent repeated checkouts the same snapshot. Preserve origin files and Git metadata.
- R3: Fail before running the adapter when needed objects are unavailable or the pin, source worktree or resulting checkout fails verification. Apply the existing setup process, capture and cleanup limits. Check each sealed child tree against the committed byte ceiling before transfer. Account for the populated worktree and its private object stores in their own cleanup inventories.

## 3. Technical Plan

### Approach

Use the validated origin's local submodule and stage a standalone detached checkout inside the private review worktree. Keep its private Git directory adjacent to that worktree. See the [ADR](../adr/2026-11-20-materialize-review-gitlinks-from-the-sealed-local-origin.md).

### Artifacts
- created: pose-mcp/internal/pose/git_no_lazy_fetch_guard_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- created: pose-mcp/internal/pose/git_no_lazy_fetch_test.go
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/index_partial_clone_test.go
- created: pose-mcp/internal/pose/review_dispatch_gitlinks_round28_test.go
- created: pose-mcp/internal/pose/review_dispatch_gitlinks_round30_test.go

- created: .pose/specs/2026-11-20-pose-review-dispatch-materializes-sealed-gitlinks.md
- created: .pose/adr/2026-11-20-materialize-review-gitlinks-from-the-sealed-local-origin.md
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/git_snapshot_budget_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- created: pose-mcp/internal/pose/review_dispatch_gitlinks.go
- modified: pose-mcp/internal/cli/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/cli/review_dispatch_test.go
- created: pose-mcp/internal/pose/review_dispatch_setup_clock_test.go
- created: pose-mcp/internal/pose/gitlink_store_controls_test.go
- created: pose-mcp/internal/pose/review_run_governs_no_fetch_test.go
- created: pose-mcp/internal/pose/gitlink_control_inventory_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/gitlink_store_admission_test.go
- created: pose-mcp/internal/pose/gitlink_control_read_test.go

### Delivery targets

- capability:review-dispatch-materializes-sealed-gitlinks module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Materialize the sealed scoped Git repositories under the existing setup budget.
- [x] Exercise success and rejection through native dispatch.
- [ ] Qualify the candidate against the engine gates and a real Harne8 review.

## 5. Decisions

Use local shallow object transfer with private Git administration and stable relative markers. The ADR records the trust boundary and lifecycle.

Batch review of 2026-12-04 (run rrn-f3ecb55ef61135a1): every engine and setup Git command runs with `GIT_NO_LAZY_FETCH=1`, so a missing object fails without fetching from a promisor remote (F1); the checkout tree's exact size and entry count are kept at capture, and a gitlink is never added to a tree of unknown size (F2); the source identity is read by the setup's bounded runner (F3); aggregate entries and depth are checked against the cleanup's bounds before any write (F4); the private store budget includes the pinned commit object, refused above 1 MiB, its trees and Git's own files (F5). Keeping the setup's stderr apart from the tree output is left as a follow-up (F6).

## 6. Validation

Run the CLI regression against the parent first. It must reach sealing and fail before the adapter with the empty submodule identity error. After the fix, assert the exact scoped revision and nested payload, absence of unrelated checkouts, skipped hooks, unchanged origin and worktree cleanup. Exercise repeat dispatch for a stable tree digest and hidden-worktree changes for rejection before execution. Run existing dispatch, containment and snapshot tests, then CI and the native Harne8 review.

### Requirement trace

- R1 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks
- R2 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks
- R3 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks test:TestReviewCleanupCoversLargePrivateGitlinkStore test:TestReviewGitlinkSetupChecksAvailabilityAndSizeBeforeFetch test:TestEngineGitNeverFetchesLazily test:TestAnExpiredSetupNeverLaunchesTheReviewer

### Execution log
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): git-config-view-mismatch — com Git que buscaria objetos, configuração injetada pelo ambiente (`GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_COUNT`) é recusada, e a proteção lê os mesmos arquivos de configuração que os leitores (teste); origin-rechecks-without-guard — toda verificação da origem passa pela exigência; guard-probes-outside-setup-limits — a sonda de versão tem prazo (o resto do achado, o executor de grupo de processos e a travessia em lotes, fica follow-up). gitlink-discovery-follows-index, checkout-verification-outside-deadline e old-git-guard-overruns-scope reabrem itens adiados; ficam follow-ups com os baixos.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N1 — a configuração de clone parcial é lida do repositório, sem as sobreposições do ambiente (teste); N2 — a checagem de execução roda sob o contexto de quem chama; N3 — a saída das consultas é limitada; N9 — a exigência é conferida de novo antes de reler a origem depois do agente; N7 — os follow-ups de separação de captura, já feitos, ficam [done], e o do orçamento de árvore duplicado sai. Ficam N4 (verificação do checkout materializado fora do prazo da preparação) e N8 (descoberta pelo índice mutável e não pelas árvores seladas), além dos baixos N5 e N6. O mesmo commit leva o N8 da spec `pose-review-scope-reads-its-own-transcripts` em `review_dispatch.go`.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — a proteção percorre gitlinks com diretório Git próprio em qualquer profundidade, até 8 níveis e 1000 repositórios; N2 — uma listagem acima de 4 MiB, uma travessia além do limite ou uma configuração ilegível recusam, em vez de passar (teste com repositório parcial dois gitlinks abaixo e com configuração inválida); N3 — a checagem roda dentro do prazo e do cancelamento da preparação; N6 — o estouro de captura é nomeado antes do cancelamento que ele causou. Ficam N4 e N5 (orçar objetos de árvore serializados e entradas do armazenamento privado: inventário próprio, e a transferência já tem limite de bytes).
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos gitlink-setup-capture (a saída padrão é o dado, o erro padrão fica separado e limitado, e a falha sai por categoria e código de saída, sem o texto do Git) e gitlink-cli-version-floor (a referência diz o piso exato por patch e a alternativa do clone completo). Fica unlisted-tree-object-budget (orçar objetos de árvore serializados exige inventário próprio do armazenamento; a transferência já tem limite de bytes).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-fd0e7c57493ed017, sob a regra de convergência): standalone-partial-gitlink-not-guarded — a checagem inclui os gitlinks com diretório Git próprio; origin-preflight-runs-after-verification — a exigência é conferida no início da execução, antes de verificar a origem; gitlink-preflight-outside-setup-limits — a travessia tem limite de entradas e as sondas têm prazo. Os não bloqueantes ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-7563c88fddfbf76f, sob a regra de convergência do mantenedor): no-fetch-version-floor — o Git só conta como seguro a partir de 2.44.1, 2.45.1 e 2.46 (teste dos casos de borda); partial-origin-guard-coverage — a exigência de não buscar objetos é conferida antes do primeiro objeto lido, no planejamento do dispatch e na coleta do índice, na origem e nos repositórios de submódulo; promisor-config-detection — um `partialclonefilter` também caracteriza promisor. unlisted-tree-object-budget e gitlink-setup-capture ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 4, run rrn-becf2cb5a978fa94): F1 — um Git anterior ao 2.44, que ignora `GIT_NO_LAZY_FETCH`, faz o dispatch recusar uma origem que é clone parcial antes de qualquer leitura; F2 — a mensagem do índice e a referência do CLI mandam buscar o histórico sem o filtro do clone, ou usar um clone sem `--filter`; F3 — o promisor é lido como booleano do Git (`yes` conta; um remote com `true` no nome e promisor falso, não) (teste); F4 — o armazenamento privado de cada gitlink é admitido com o checkout contra o teto da limpeza antes de qualquer transferência.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-036c3f30f692a1f4): F1 — os gitlinks que a verificação do worktree exige são os mesmos que o checkout materializa, então num batch head um gitlink que difere do checkout não é exigido (a reprodução do revisor fica para a próxima rodada); F2 — num clone parcial em que o motor não consegue ler o histórico sem buscar, a coleta para com o remédio em vez de publicar change sets vazios, e a referência do CLI documenta isso (teste `TestAPartialCloneIsRecognizedAndNotFetched`); F3–F5 já são riscos aceitos.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigido N3 — a verificação do checkout selado corre no relógio de setup, que só para depois dela, e um setup que terminou (prazo ou cancelamento) nunca lança o revisor (teste que reprova sem a correção). O resto espera, com o motivo abaixo.
- 2026-12-10 (rodada 22, GL10-ControlInventory): o inventário de controle dos stores de gitlink agora tem limites agregados, valendo para todos os stores juntos: 4096 entradas, profundidade 16 e 16 MiB lidos. Cada diretório é lido no máximo até o limite, sem listar o resto (`TestTheControlInventoryIsBoundedAcrossStores`; as duas mutações reprovam).
- 2026-12-10 (rodada 23): GL11Inventory — o orçamento do inventário de controle passou a descontar os bytes efetivamente lidos, não o tamanho visto antes da leitura. Ele também ganhou um prazo de 30s, verificado a cada entrada. `TestTheControlInventoryChargesWhatItReadsAndStopsInTime` cobre os dois pontos, e as duas mutações reprovam.
- 2026-12-10 (follow-up GL12Docs da rodada 24): o manual, em inglês e pt-BR, e o espelho do scaffold passam a listar os pré-requisitos do despacho com gitlinks selados. Cada repositório aninhado selado precisa estar inicializado na origem, com o pin, a árvore e os pins aninhados presentes localmente, porque nada é buscado. Um pin ausente recusa o despacho e nomeia o gitlink. O piso de Git é 2.31 (`--path-format`).
- 2026-12-11 (rodada 26, rejulgamento por mérito): GL14-Remedy as falhas de leitura do tree, do commit e da cópia local de objetos de um gitlink selado dizem o remédio (git -C <caminho> fetch na origem, ou checkout do pin uma vez); GL14-DispatchDocs o manual (en, pt-BR, dist) diz o mesmo. Os relógios (SetupClock, GuardClock, ControlClock) vão para uma spec que leva o contexto do chamador ao planejamento do despacho, junto de G43Routing/G43Planning e Autocrlf11Clock; os limites dos stores privados (TreeBytes, StoreEntries, StoreControls, IndexScope, Duplicate) e os fixtures (IndexFixture, LaunchFixture, InventoryFixture) vão para uma spec de admissão limitada dos stores de gitlink.
- 2026-12-11 (rodada 27, GL15-OldGitRemedy/GL15-DispatchDocs): docs-site/docs/cli.md recomendava um clone completo como alternativa a atualizar o Git para a revisão delegada; o clone completo vale para o index, e o despacho exige um Git que honra GIT_NO_LAZY_FETCH em qualquer clone. A seção de pose delegate passa a nomear os pré-requisitos (Git 2.31, piso no-lazy-fetch, repositórios aninhados iniciados com o pin presente) e remete ao manual.
- 2026-12-11 (rodada 27, GL15-SetupClock/TreeBytes/StoreEntries): a configuração confere o relógio depois da verificação e depois do baseline, então uma configuração expirada não tira o baseline nem lê os stores privados (TestASetupEndedDuringVerificationTakesNoBaseline). A listagem do pin inclui as árvores (ls-tree -t), então uma subárvore sem folhas conta em bytes, entradas e profundidade (TestALeaflessSubtreeIsCounted). O fetch mantém um pack (unpackLimit 1) e cada store privado é cobrado em 96 entradas contra o teto de limpeza dos stores antes da transferência (TestAPrivateStoreIsChargedBeforeTransfer). As mutações reprovam. Follow-ups consolidados de 24 para 9 entradas.
- 2026-12-11 (rodada 27, GL15-IndexFixture/LaunchFixture/InventoryFixture/Remedy): o clone parcial passa por pose index (recusa com remédio, geração preservada); o teste de setup expirado afirma que o adaptador não produziu saída; um arquivo de controle que cresce entre stat e leitura é cobrado pelos bytes lidos (readControlFile substituível em teste); init e checkout de um gitlink dizem que os objetos estão presentes e que o diretório de runtime é o que corrigir. Mutações reprovam.
- 2026-12-11 (rodada 27, GL15-SetupClock): a verificação do checkout, a da materialização e o baseline rodam suas leituras Git no contexto do setup (snapshotGitContext, WorktreeDivergenceForContext, gitMaterializedChangesForInContext, materializedBytesMatch, dispatchDiskSnapshotContext); as funções antigas passam context.Background(). Uma leitura ainda em curso quando o relógio acaba é morta, e a falha diz que o setup terminou (setupFailure). TestTheVerificationStopsAGitReadAtTheSetupClock com um git lento no PATH; a mutação reprova.
- 2026-12-11: Round 28 GL16-N1: the materialization verifier passes the setup context to the child's recursive worktree check.
- 2026-12-12: Round 28 GL16-N7 and GL16-N8.
- 2026-12-12: The created claim already covers the file.
- 2026-12-12: Round 30 G18F7: a sealed gitlink path holding a control character is named escaped beside the command, which becomes git fetch run in the gitlink, so the command shown is valid shell. Test TestAControlCharacterPathStaysOutOfTheCommand; a mutation fails it.

## 7. Final Report

The CLI fixture reached the empty gitlink identity error on the parent commit and passed after local materialization. Harne8 reached its real Opus review and confirmed cleanup on the adopted engine fixture. The focused engine review reproduced retained private metadata above 128 MiB. The correction checks tree sizes before transfer and inventories the private Git stores separately. Candidate qualification is pending.

### Follow-ups
Consolidated on 2026-12-11 (batch round 27): one entry per theme, with the earlier rounds' references; the duplicates of rounds 7–12 are folded in (round 9 duplicate-gitlink-followups, round 12 duplicate-budget-followups, round 27 GL15-Duplicate).
- [done] Separate bounded stdout and stderr and return sanitized failure categories (batch review F6; round 5, gitlink-setup-capture). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The private store's entries are charged before transfer against the stores' own cleanup ceiling, and the fetch keeps one pack so the charge bounds what a store holds; tree records are listed (ls-tree -t), so a leafless subtree is charged in bytes, entries and depth (rounds 7 N4/N5, 8 N5/N6, 9 private-store-leafless-tree-budget and private-store-entry-admission, 12 private-store-tree-bytes and private-store-entries, 27 GL15-TreeBytes and GL15-StoreEntries; TestAPrivateStoreIsChargedBeforeTransfer, TestALeaflessSubtreeIsCounted). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The CLI reference lists the dispatch prerequisites (Git 2.31, the no-lazy-fetch floor whatever the clone, nested repositories initialized with their pins) and keeps the full-clone remedy for the index only (round 12 dispatch-gitlink-prerequisites-undocumented, 27 GL15-DispatchDocs and GL15-OldGitRemedy). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-dispatch-git-guard-is-scoped] The old-Git guard's scope and clock: dispatch now requires a Git that honours GIT_NO_LAZY_FETCH and walks no repository (rounds 8 N8, 9 gitlink-discovery-follows-index, guard-probes-outside-setup-limits and old-git-guard-overruns-scope, 12 committed-child-outside-guard, guard-setup-budget and old-git-scope, 14 N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] GL15-GuardClock (round 27): the version probe in planning runs on its own ten-second bound and is remembered; the setup's own call runs on the setup clock (RequireGitNeverFetchesContext(setupCtx)), so a slow probe delays planning by at most ten seconds once per process. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] GL15-IndexScope (round 27): only `pose index` still walks nested repositories, and only with a Git older than 2.44.1 or 2.45.0; it refuses (fails closed) and its remedy is to update Git, which dispatch requires anyway. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The setup clock reaches inside each stage (rounds 8 N4, 9 checkout-verification-outside-deadline, 12 checkout-verification-budget, 27 GL15-SetupClock and GL15-ControlClock): the checkout verification, the materialization check and the baseline snapshot run their Git reads on the setup context (snapshotGitContext and the *Context variants down to the line-ending comparison), so a read still running when the clock ends is stopped and the failure says the setup ended; the control inventory keeps its own deadline between entries (TestTheVerificationStopsAGitReadAtTheSetupClock, TestASetupEndedDuringVerificationTakesNoBaseline). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The fixtures reach the entry points (rounds 9 index-remedy-test-misses-entrypoint, 12 index-fixture-coverage, 27 GL15-IndexFixture, GL15-LaunchFixture, GL15-InventoryFixture and GL15-Remedy): pose index in a blob:none clone stops with the refetch remedy and leaves generation.json as it was (TestIndexInAPartialCloneStopsWithItsRemedy); the expired-setup test asserts the adapter produced no output, not the reservation; a control file that grows between stat and read is charged by the bytes read (TestAControlFileIsChargedByTheBytesRead); an unwritable runtime says the objects are present and the runtime directory is what to fix (TestAnUnwritableRuntimeSaysWhatToFix). Mutations killed. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] GL15-StoreControls (round 27): the private stores live in the operation's 0700 runtime directory and are compared before and after the adapter; authenticating every input against a process the operator runs as the same user is outside the trusted-process model the ADR declares. (owner:@pose-maintainers crit:low review:2027-01-31)
