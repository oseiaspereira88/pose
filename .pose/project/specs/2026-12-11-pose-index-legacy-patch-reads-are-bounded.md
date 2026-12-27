---
slug: pose-index-legacy-patch-reads-are-bounded
status: in-progress
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: bugfix # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Leituras de patch do índice fecham seus residuais

## 1. Intent

### Goal
As leituras de patch de change sets legados (show/2) leem cada commit compartilhado uma vez por operação, ficam dentro da memória e do orçamento declarados, e os avisos de deriva pertencem à operação que os produziu.

### Business value
A rodada 26 carregou achados das specs de orçamento do índice e de renderização: cada spec legada percorre o log de trailers inteiro e relê commits compartilhados, consumindo o orçamento compartilhado; filhos recursivos ficam num mapa antes do hash e podem passar de 64 MiB; a fila de avisos de deriva é global e duas operações sobrepostas podem zerar ou drenar a da outra; e a cobertura legada é de helpers, não de index e check --no-reuse. Reúne também os follow-ups abertos de `pose-index-streamed-budget-follows-history` (rodadas 8, 10 e 14). Esses achados foram adiados na rodada 26 com motivo próprio; esta spec os reúne para que não fiquem só como follow-ups.

### Constraints
Nenhum contrato público muda; os limites e prazos existentes continuam valendo.

### Non-goals
Mudar a identidade publicada de um change set.

## 2. Requirements

- R1: Um commit compartilhado por várias specs legadas é lido uma vez por operação (Patch10LegacyFanout).
- R2: A memória retida pelos filhos recursivos antes do hash fica dentro do limite declarado (ISB10Memory).
- R3: Os avisos de deriva pertencem à operação que os produziu; uma operação sobreposta não zera nem drena os da outra (ISB10Drift, Patch10DriftScope).
- R4: Um fixture publica uma geração show/2 e passa por pose index e pose check --no-reuse com deriva real e falha de stream (Patch10LegacyCoverage); o rastreio da R3 de pose-index-streamed-budget-follows-history passa pela seleção de produção e pelas flags (ISB10Trace).
- R5: Um lote que falha bem abaixo do orçamento da operação encaixa os descendentes que cabem em vez de mandá-los à leitura individual; um teste com limites escalados cobre a recuperação perto do orçamento (ISB10Split; rodada 14 N1; rodada 10 N11).
- R6: Uma comparação legada que encontra um patch com falha continua lendo os commits seguintes e reporta cada falha; o ADR, a ajuda (en e pt-BR) e a verificação de geração descrevem o mesmo comportamento, e `--quiet` não suprime a falha (ISB10Comparison; R2-N2; rodada 10 N8, N10).
- R7: O prefixo de um lote rejeitado e o prefetch não usado não consomem a folga que a leitura individual precisa: a admissão reserva a linha de base individual (ISB10Budget; rodada 8 N3).
- R8: Num worktree vinculado selado, os atributos que a renderização usa são resolvidos dentro da raiz da operação (rodada 14 N4).
- R9: Uma fonte de atributos fora da raiz (pessoal, do sistema, diretório comum de um worktree vinculado) que a operação não prende do começo à publicação recusa o reuso de digests show/3, inclusive quando o arquivo e o diretório pai estão ausentes nas duas amostras (rodada 27 N11External de `pose-patch-rendering-full-index`).
- R10: O resultado do `pose index` e do `pose check` registra cada deriva de renderização como aviso tipado (spec, causa), além do texto (rodada 10 N8 de `pose-patch-rendering-full-index`).

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-index-legacy-patch-reads-are-bounded.json
- created: pose-mcp/internal/cli/index_legacy_patch_test.go
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_batched_reads.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- modified: pose-mcp/internal/cli/patch_origin_round33_test.go
- modified: .pose/project/adr/2026-12-06-patch-rendering-full-index.md
- modified: pose-mcp/internal/cli/artifact_check_published_identity_test.go
- modified: pose-mcp/internal/cli/artifact_check_show3_round34_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/index_batched_allowance_test.go
- modified: pose-mcp/internal/cli/index_reuse_bypass_round28_test.go
- modified: pose-mcp/internal/cli/index_unsafe_rendering_round30_test.go
- modified: pose-mcp/internal/cli/patch_reuse_state_test.go
- modified: pose-mcp/internal/cli/trailer_patch_digest_cache_test.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/governance_read_view_stream.go

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da correção.

## 7. Final Report

### Requirement trace
- R1 [satisfied] test:TestPatch10LegacyFanout
- R2 [satisfied] test:TestISB10Memory
- R3 [satisfied] test:TestISB10DriftScope
- R4 [satisfied] test:TestTheNoReuseCommandsKeepASeededShow2Set test:TestRecordedTrailerPatchDigestsReuseOnlyTheSameList
- R5 [satisfied] test:TestISB10Split test:TestABatchStoppedAtItsLimitKeepsTheWholePatchesBeforeTheCut
- R6 [satisfied] test:TestISB10Comparison test:TestTheNoReuseCommandsKeepASeededShow2Set test:TestIndexVerifyNamesEveryStateAndPassesOnlyForACurrentSet
- R7 [satisfied] test:TestISB10Budget test:TestISB10BudgetRefundedPrefix
- R8 [satisfied] test:TestPatchExternalBinding
- R9 [satisfied] test:TestPatchExternalBinding test:TestTheReuseGuardStateSeesATransientAttributeFile
- R10 [satisfied] test:TestTheNoReuseCommandsKeepASeededShow2Set

### Execution log

- 2026-12-27: R5. Com 512 bytes de margem, os tamanhos dos lotes eram 4, 2, 2, 1, 1 e o terceiro patch faltava. O consumidor agora processa os filhos em ordem e libera a janela entre eles. O teste exige 4, 2, 2 e todos os patches.
- 2026-12-27: R6. Dois objetos ausentes separados por um commit válido produziam só o primeiro aviso. O trace confirma a leitura intermediária. O aviso de leitura impossível sobrevive ao modo silencioso. A verificação de geração continua sem comparar patches.
- 2026-12-27: R7. A admissão especulativa preserva o limite de um patch individual (128 MiB) ou de uma janela de listas (64 MiB). O teste com teto reduzido reproduziu o esgotamento e agora preserva a leitura obrigatória. A recusa pelo orçamento compartilhado descarta o prefixo sem subdivisão.
- 2026-12-27: R8 e R9. Conforme o achado R6-N4, o guarda recusa o acerto quando a fonte não pertence à raiz. A leitura nova mantém a semântica do Git. O teste usa worktree destacado vinculado e fontes externas ausentes. Sem execução de revisão independente.
- 2026-12-27: R10. Os dois comandos registram a causa em code e a referência spec:<slug> em path. O teste confere os dois tipos de aviso nos documentos JSON de ambos os comandos.

- 2026-12-27: R1. O trace do Git mostrou duas e três leituras dos commits compartilhados. A passagem conjunta faz uma leitura de cada e mantém o digest individual. Para trailers repetidos, um arquivo temporário privado guarda somente o patch corrente durante a repetição, com o limite da leitura individual.
- 2026-12-27: R2. Com 256 bytes restantes no lote, os filhos retinham 160 + 160 bytes. A admissão desconta os filhos já retidos do teto de 64 MiB. O teste mede os bytes dos patches retidos, sem estimar a memória total do processo.
- 2026-12-27: R3. Duas operações acumulavam os avisos na primeira consulta e a segunda não recebia nenhum. Cada leitura do grafo agora coleta os próprios avisos.
- 2026-12-27: R4. A geração show/2 e o teste das flags já existiam. O teste agora distingue divergência e falha de leitura em index e check --no-reuse e confere a identidade publicada. Testes locais, sem revisão ou fechamento. Próximo requisito R5.

- 2026-12-11: aberta como rascunho a partir do rejulgamento por mérito dos follow-ups da rodada 26.
