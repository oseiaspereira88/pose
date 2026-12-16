---
slug: pose-patch-rendering-full-index
status: done
created_at: 2026-12-06
completed_at: 2026-12-13
supersedes:
depends_on:
remediates: spec:pose-index-streamed-budget-follows-history@defect-fix
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:patch-rendering-full-index
---

# Spec: Digests de patch com nomes completos, e digests publicados com a renderização gravada

## 1. Intent

### Goal

A identidade de um change set de trailers não muda porque o repositório cresceu: digests novos usam nomes completos de objeto, e os já publicados ficam com o digest, a renderização e a identidade gravados.

### Business value

Com `core.abbrev=auto`, um `pose index --no-reuse` daria identidade nova aos 677 change sets publicados do pose-dist, citados por 2.021 bundles e 526 specs done (rodada 8 da revisão em lote, N1 de `pose-index-streamed-budget-follows-history`).

### Constraints

Nenhuma identidade publicada muda; nada no histórico fechado é migrado (ADR patch-rendering-full-index).

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Digests novos de change set de trailers usam a renderização `show/3`, com `--full-index`; nada nela depende do tamanho do repositório.
- R2: Um change set publicado cujos commits não mudaram é mantido com o digest, a renderização (`show/2` ou `show/3`) e a identidade gravados; uma renderização desconhecida é calculada de novo.
- R3: Sob `--no-reuse` (`pose index` e `pose check`), um change set `show/2` é renderizado de novo como `show/2`; se os bytes diferirem, ou a leitura não terminar, o digest e a identidade gravados ficam e o comando avisa.
- R5: `pose artifact-check` dá a um change set de trailers publicado, de commits inalterados, a identidade que o índice e o `check` dão.
- R4: No pose-dist, `pose index` e `pose index --no-reuse` com o motor novo mantêm as identidades de todos os change sets publicados.

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-06-patch-rendering-full-index.md
- created: .pose/specs/2026-12-06-pose-patch-rendering-full-index.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_batched_reads_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/change_set_streamed_digest_test.go
- created: .pose/reports/2026-12-06-patch-rendering-identity-measure.md
- created: pose-mcp/internal/cli/artifact_check_published_identity_test.go
- created: pose-mcp/internal/cli/index_unreadable_publication_test.go
- created: pose-mcp/internal/cli/descriptor_tracked_test.go
- created: pose-mcp/internal/cli/patch_reuse_state_test.go
- created: pose-mcp/internal/cli/legacy_trailer_repeat_test.go
- created: pose-mcp/internal/cli/patch_record_selection_test.go
- created: pose-mcp/internal/cli/index_show2_seeded_round28_test.go

### Delivery targets
- capability:patch-rendering-full-index module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

### Accepted limits
- L1: R2 e R4 valem a partir de c9d7ab339 (2026-12-08), que faz uma publicação ilegível parar o índice. Antes dele, o commit 2fca8f699 (2026-12-07) re-derivou como `show/3` 538 conjuntos `show/2`; nos grafos verificados pelo Git, 526 listas ordenadas inalteradas têm identidade de substituição, 484 delas de specs hoje `done`. Essas identidades ficam. Aceito porque restaurar as antigas re-identificaria essas specs uma segunda vez, depois de os fechamentos gravarem as atuais, e o motor atual recusa a publicação que causou a troca (revisão em lote, rodada 28, N1202; follow-up de N11Recovery).
- L2: Onde a guarda recusa o reuso (um driver de diff como `diff.default.binary`, atributos fora do commit, um clone promisor), a decisão 5 da ADR prevalece sobre a 2 para conjuntos `show/3`: o conjunto é lido de novo e, se os bytes mudarem, publica a identidade nova. Um conjunto `show/2` mantém a identidade e o digest gravados, pela decisão 3. Aceito porque um digest `show/3` que a releitura não confirma não pode ser mantido como prova, e a preservação da R2 vale onde o reuso é seguro (revisão em lote, rodada 28, N1208).

## 4. Tasks

- [x] ADR
- [x] Renderização `show/3` e reuso pela renderização gravada (R1–R3)
- [x] Medição no pose-dist (R4)

## 5. Decisions
- D1: Ver ADR patch-rendering-full-index.
- D2 (rodada 10 da revisão em lote, N1): o `pose index --verify` confere os arquivos publicados contra as entradas gravadas e não renderiza patches; a reverificação de `show/2` fica com o `--no-reuse`, que é quem renderiza de novo.

## 6. Validation

### Strategy
Testes das duas renderizações e do reuso pela renderização gravada; medição no pose-dist dos IDs publicados contra os de `pose index` e `pose index --no-reuse` com o motor novo.

### Requirement trace
- R1 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering
- R2 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering test:TestAnUnreadablePublicationStopsTheIndex
- R3 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering test:TestTheNoReuseCommandsKeepASeededShow2Set
- R5 [satisfied] report:.pose/reports/2026-12-06-patch-rendering-identity-measure.md test:TestArtifactCheckKeepsThePublishedIdentityAndTheCurrentMaterial
- R4 [satisfied] report:.pose/reports/2026-12-06-patch-rendering-identity-measure.md

## 7. Final Report

### Delivered scope
A renderização show/3, o reuso pela renderização gravada e a reverificação show/2 sem identidade nova, medidos no pose-dist.

### Execution log
- 2026-12-07 (revisão em lote, rodada 10): N2 — o `artifact-check` lia só o histórico de fechamento e calculava a spec em andamento de novo em `show/3`; passa a dar a identidade do change set publicado de commits iguais (no pose-dist, `pose-index-streamed-budget-follows-history` volta a `cs-7a0cd55fdeda`, a do índice). N3 — uma releitura `show/2` que não termina avisa que ficou sem verificação, em vez de passar calada. N4 — o desvio do reuso é lido uma vez por coleta. N5 — `GIT_ATTR_SOURCE` desliga o reuso. N1 — a R3 nomeava o `--verify`, que não renderiza patches: restrita ao `--no-reuse` (D2).
- 2026-12-06 (R4): num clone do pose-dist, `pose index` e `pose index --no-reuse` com o motor novo mantêm 676 das 677 identidades publicadas; a outra é a da spec que ganhou um commit depois da publicação, calculada de novo como `show/3`. Sob `--no-reuse`, 545 change sets `show/2` avisam deriva e ficam com a identidade gravada.
- 2026-12-06: R1–R3 implementados. Os change sets de intervalo explícito (`git diff <base> <head>`) são uma consulta histórica, nunca reaproveitados, e ficam fora desta mudança.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: N4 já estava fechado pela guarda da classe de variáveis de ambiente do Git (qualquer GIT_* fora de uma lista curta desliga o reuso, definida mesmo vazia). Corrigidos N2 e N3: o artifact-check toma do conjunto publicado só a identidade e a renderização, mantém o material digest lido agora do HEAD e reporta esse conjunto à frente de uma entrada de histórico de relatório dos mesmos commits (teste pelo comando que reprova sem a correção, com uma edição sem trailer num caminho atribuído). O resto espera, com o motivo abaixo.
- 2026-12-08 — follow-up N1 da rodada 14 adiantado: o leitor da publicação distingue um índice sem descritor (sem publicação) de uma publicação ilegível, que para a coleta com diagnóstico em vez de reidentificar os conjuntos show/2.
- 2026-12-08 (revisão em lote, rodada 15, run rrn-9dfb10f3162c2fb2): N1 e N4 corrigidos (o guard lê `diff.<driver>.<chave>`; com o guard recusando, o artifact-check não combina a identidade publicada com o digest fresco); N2 corrigido (um descritor rastreado em HEAD e ausente na árvore é publicação ilegível); N3 corrigido (`recordedPatchDecisions`: uma recusa do guard renderiza o conjunto show/2 de novo como show/2 e mantém a identidade); N6 corrigido (o artifact-check para numa publicação ilegível e num erro de coleta, como o index); N5 reclassificado como em `pose-delivery-contracts-wait-localized` N2.
- 2026-12-10 (rodada 23):
- R7Parity: o artifact-check decide a identidade publicada como o índice (`adoptPublishedIdentity`). Um conjunto show/2 mantém a identidade mesmo onde a guarda recusa o reuso, e um show/3 recusado é lido de novo.
- R7Tuple: a identidade publicada vem com o digest de patch de que foi feita, e não com o renderizado agora.
- R7ExternalBinding: a guarda de reuso é lida de novo no fim da coleta, e um reuso que ela deixou de permitir não é publicado: a coleta falha e pede nova tentativa. As fontes de atributo fora do projeto (as pessoais, as do sistema e o diretório comum de um worktree ligado) não são capturadas pela operação, mas a decisão fica presa a ela. Esta parte não tem teste próprio, porque trocar essas fontes no meio da coleta exigiria um gancho de teste.

`TestArtifactCheckAdoptsThePublishedIdentityAsTheIndexDoes` cobre R7Parity e R7Tuple, e as duas mutações reprovam.
- 2026-12-10 (rodada 24, N3): sem descritor legível, a ausência de publicação só é aceita quando confirmada. Vale se `ls-tree HEAD` não lista o descritor ou se o HEAD é unborn, isto é, o branch não nomeia commit (`descriptorTrackedAtHead`). Qualquer outra falha do probe, como orçamento de leitura ou I/O do Git, vira erro e não "nenhuma publicação". O teste cobre unborn, ausente, rastreado e HEAD com objeto ilegível, este último também por `publishedChangeSetsChecked`. Os dois mutantes reprovam.
- 2026-12-10: a verificação de N3 tratava "not a git repository" como falha do probe e reprovava check, index e surface-check em instâncias fora do Git. Fora de um repositório, nada foi publicado pelo Git, e isso é ausência confirmada. O verify_push pegou o problema antes do push, e o teste ganhou o caso.
- 2026-12-10 (rodada 24, N2): o artifact-check passa a seguir a decisão do index (`recordedTrailerPatches` e `recordedPatchDecisions`) antes de ler qualquer patch. Um conjunto publicado e inalterado cujo patch não pode mais ser lido mantém a identidade e o digest publicados. Uma leitura que falha em outro conjunto é reportada, não pulada em silêncio, e a leitura dos commits com trailer ou da publicação também para com erro. O teste remove o blob do primeiro conteúdo, de modo que o patch não renderiza mas a árvore sim, e exige o conjunto publicado. O mutante sem o digest registrado reprova.
- 2026-12-10 (rodada 24, N1): o guard de reuso passa a devolver também uma impressão do estado que leu (`patchReuseState`). Ela reúne a configuração que casa e, para cada arquivo de atributos consultado e o diretório que o contém, existência, tamanho, modo e mtime. O index compara essa impressão do começo ao fim da coleta, e um reuso que ela não sustenta mais não é publicado. O artifact-check ganhou a mesma guarda final, que antes não tinha. Um arquivo criado e removido entre as duas leituras muda o mtime do diretório e é visto. O teste prova o caso transitório, e o mutante sem o diretório reprova. Resta uma janela entre a última leitura e a publicação, a mesma da verificação de refs.
- 2026-12-10: a vinculação do guard (N1) fazia o index ler o estado mesmo sem conjunto registrado, o que somava 10 subprocessos Git e reprovava `governance_operation_performance_test`. O guard volta a ser lido só quando há digest registrado a reusar, como antes do curto-circuito.
- 2026-12-10: a impressão do guard (N1) era montada com `fmt.Fprintf` num Builder, o que a guarda de pontos de impressão conta e acusou como crescimento (verify_push, `TestDirectPrintSitesOnlyShrink`). Ela passa a ser montada com `WriteString`.
- 2026-12-11 (rodada 26, Patch10PublicationReadParity): artifact-check lia a publicação duas vezes, uma para o digest e outra para adotar a identidade, e descartava a renderização da decisão. Uma publicação trocada entre as leituras podia deixar um digest show/2 rotulado show/3. Agora há uma leitura só; a renderização da decisão rotula o conjunto, como no index (artifact_integrity.go, laço de specs), e a adoção usa a mesma captura. Sem teste da transição concorrente, que exige um gancho entre as leituras que já não existem; os testes de artifact-check e de renderização passam.
- 2026-12-11 (rodada 26, rejulgamento por mérito): Patch10MeasureRecipe a receita faz checkout do commit medido e cada execução parte do índice publicado, com as três versões guardadas para comparar. Os demais follow-ups da rodada 26 desta spec são carregados de rodadas anteriores e já têm disposição: Patch10PublicationRecovery e Patch10ExternalBinding (L2/L3), Patch10DriftScope (dono da fila de avisos por operação, junto de ISB10Drift), Patch10LegacyFanout e Patch10LegacyCoverage (vão para a mesma spec de fan-out legado).
- 2026-12-11 (rodada 27, N11DuplicateTrailers, N11RecordSelection): a comparação show/2 transmitia uma vez um commit cuja mensagem repete o trailer da spec, enquanto o caminho por spec que gravou o digest o transmite uma vez por repetição; agora segue a multiplicidade. Com vários registros publicados que casam, o reaproveitamento ficava com o último e a adoção de identidade com o primeiro, sem validar a sintaxe do digest; agora ambos tomam o primeiro registro com digest sha256 bem formado, e a adoção não pula para um registro posterior quando o primeiro é recusado. O fixture de R7Parity usava digests malformados que o índice nunca reaproveitaria. TestTheLegacyComparisonKeepsARepeatedTrailer e TestBothConsumersTakeTheSameRecord; as mutações reprovam.
- 2026-12-12: Round 28 N1201: both consumers take the first valid show/2 record of a spec's commits, else the first valid one, so --no-reuse still replays a show/2 record that follows a show/3 one.
- 2026-12-12: Round 28 N1206: a seeded show/2 publication through pose index --no-reuse and pose check --no-reuse keeps its digest and identity, reports the drift, and still keeps them after a failed patch stream; dropping the show/2 branch fails the test. N1202: L1 records the identities re-derived on 2026-12-07. N1208: L2 states that a refused guard reads a show/3 set fresh (ADR decision 5 over 2).
- 2026-12-12: Round 29 Tuple13: the index and artifact-check reuse a published set only when its id is the one its spec, range and digest derive; all 723 published sets hold.

### Follow-ups
- [covered: pose-index-legacy-patch-reads-are-bounded] Diagnostics belong to the operation that produced them (rounds 10 N6, 14, 26 Patch10DriftScope, 27 N11Drift): R3 there. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Legacy comparisons read a shared commit once (rounds 10 N7, 14, 26 Patch10LegacyFanout, 27 N11Fanout): R1 there. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] A typed drift warning in the result (rounds 10 N8, 14): R10 there. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Both no-reuse entry points exercised with a seeded show/2 publication, real drift and a failed read (rounds 10 N9, 14, 26 Patch10LegacyCoverage, 27 N11Coverage): R4 there. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-index-legacy-patch-reads-are-bounded] Attribute sources outside the root are not bound for the whole operation (rounds 26 Patch10ExternalBinding, 27 N11External; round 26 wrongly cited limits L2/L3, which this spec does not declare): R9 there declines reuse instead. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] The measurement recipe pins the checkout and keeps the three outputs (rounds 10 N10, 14, 26 Patch10MeasureRecipe, 27 N11Recipe): fixed in round 26. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Under --no-reuse a known show/2 record is compared even where the guard refuses reuse, and the outcome reported (round 14 N10): recordedPatchDecisions compares it and keeps the recorded identity (round 15 N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] A repeated trailer and several matching records (round 27 N11DuplicateTrailers, N11RecordSelection): the comparison streams a repeated commit per repetition, and the reuse and the identity adoption take the same first valid record. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] Recover the show/2 identities re-derived as show/3 on 2026-12-07 (rounds 26 Patch10PublicationRecovery, 27 N11Recovery): measured, commit 2fca8f699 turned 538 show/2 sets into show/3 because the engine of the day took an unreadable publication as absent; c9d7ab339 (2026-12-08) makes such a read stop the index, and the current engine refuses that same publication. R4 held when measured on 2026-12-06; restoring the old identities now would re-identify the same 487 done specs a second time, after closeouts recorded the current ones, so the current identities stand. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] A descriptor or delivery-index read failure is never taken for an empty publication: it stops reuse with a diagnostic (batch round 14, N1): waits because it changes the publication reader that index, check and close share, and needs the measured generation pair as its fixture. Feito em 2026-12-08: uma publicação que existe e não pode ser lida para a coleta com diagnóstico, e um índice sem descritor continua lido como sem publicação (teste TestAnUnreadablePublicationStopsTheIndex, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
