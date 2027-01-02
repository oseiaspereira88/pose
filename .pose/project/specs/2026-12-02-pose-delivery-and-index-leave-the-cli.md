---
slug: pose-delivery-and-index-leave-the-cli
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-capability-package-pilot-settings
remediates:
priority: 19
components: pose-mcp
task_type: refactor
delivers: capability:delivery-and-index-leave-the-cli
surface: standard
---

# Spec: A coleta de change sets, o grafo de entregas e o índice saem da CLI

## 1. Intent

### Goal

A coleta de change sets, o grafo de entregas e a geração do índice passam de `internal/cli` para pacotes de capacidade, e o MCP os chama diretamente, sem o registro de comandos em processo.

### Business value

Hoje essa lógica de domínio fica em `internal/cli/artifact_integrity.go` e `index.go`, e o MCP só a alcança por nome e argumentos de texto (`RegisterInProcessCommand`). É a fronteira mais errada do motor, segundo o briefing de arquitetura.

### Constraints

Os índices publicados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist e no Harne8.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: As funções de coleta, grafo e índice moram em pacotes de capacidade e não importam `internal/cli`.
- R2: O MCP chama os casos de uso tipados; os comandos em processo correspondentes são removidos.
- R3: `pose index` gera os mesmos arquivos byte a byte no pose-dist e no Harne8.
- R4: O teste de imports cobre os novos pacotes.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: .pose/governance/validation-matrix.json
- created: .pose/execution/starts/pose-delivery-and-index-leave-the-cli.json
- modified: README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: pose-mcp/internal/cli/artifact_check_published_identity_test.go
- modified: pose-mcp/internal/cli/artifact_check_show3_round34_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/artifact_integrity_test.go
- removed: pose-mcp/internal/cli/change_set_single_pass_test.go
- removed: pose-mcp/internal/cli/change_set_streamed_digest_test.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/delivery_adapter.go
- created: pose-mcp/internal/cli/delivery_ports_test.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/index_generation_build_test.go
- modified: pose-mcp/internal/cli/index_partial_clone_test.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_reuse_bypass_round28_test.go
- created: pose-mcp/internal/cli/index_reuse_flags_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- modified: pose-mcp/internal/cli/index_unreadable_publication_test.go
- modified: pose-mcp/internal/cli/index_unsafe_rendering_round30_test.go
- modified: pose-mcp/internal/cli/install.go
- removed: pose-mcp/internal/cli/legacy_trailer_repeat_test.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/material_engine.go
- removed: pose-mcp/internal/cli/patch_compression_round31_test.go
- modified: pose-mcp/internal/cli/patch_digest_compression_test.go
- removed: pose-mcp/internal/cli/patch_inputs.go
- modified: pose-mcp/internal/cli/patch_inputs_test.go
- removed: pose-mcp/internal/cli/patch_origin_round33_test.go
- modified: pose-mcp/internal/cli/report.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- removed: pose-mcp/internal/cli/spec_trailer_log_round20_test.go
- modified: pose-mcp/internal/cli/stack_seed.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/cli/surface_check_test.go
- modified: pose-mcp/internal/cli/testdata/adversarial/README.md
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json
- modified: pose-mcp/internal/cli/update_layout.go
- modified: pose-mcp/internal/cli/validate_adapter.go
- modified: pose-mcp/internal/cli/validate_material_worktree_test.go
- modified: pose-mcp/internal/core/capture.go
- created: pose-mcp/internal/delivery/README.md
- created: pose-mcp/internal/delivery/archivals.go
- renamed: pose-mcp/internal/cli/baseline_ancestors_test.go -> pose-mcp/internal/delivery/baseline_ancestors_test.go
- created: pose-mcp/internal/delivery/baseline_commit_names_test.go
- renamed: pose-mcp/internal/cli/index_batched_allowance_test.go -> pose-mcp/internal/delivery/batched_allowance_test.go
- renamed: pose-mcp/internal/cli/index_batched_reads.go -> pose-mcp/internal/delivery/batched_reads.go
- renamed: pose-mcp/internal/cli/index_batched_reads_test.go -> pose-mcp/internal/delivery/batched_reads_test.go
- renamed: pose-mcp/internal/cli/patch_binary_sets.go -> pose-mcp/internal/delivery/binary_sets.go
- created: pose-mcp/internal/delivery/bounded_reads_test.go
- created: pose-mcp/internal/delivery/change_set_digest_test.go
- renamed: pose-mcp/internal/cli/change_set_root_test.go -> pose-mcp/internal/delivery/change_set_root_test.go
- created: pose-mcp/internal/delivery/changes.go
- created: pose-mcp/internal/delivery/changes_test.go
- created: pose-mcp/internal/delivery/changeset.go
- created: pose-mcp/internal/delivery/collection_test.go
- created: pose-mcp/internal/delivery/collector.go
- renamed: pose-mcp/internal/cli/descriptor_tracked_test.go -> pose-mcp/internal/delivery/descriptor_tracked_test.go
- renamed: pose-mcp/internal/cli/trailer_patch_digest_cache.go -> pose-mcp/internal/delivery/digest_cache.go
- renamed: pose-mcp/internal/cli/trailer_patch_digest_cache_test.go -> pose-mcp/internal/delivery/digest_cache_test.go
- created: pose-mcp/internal/delivery/export_test.go
- created: pose-mcp/internal/delivery/fifo_other_test.go
- created: pose-mcp/internal/delivery/fifo_unix_test.go
- created: pose-mcp/internal/delivery/graph.go
- created: pose-mcp/internal/delivery/helpers_test.go
- created: pose-mcp/internal/delivery/history.go
- renamed: pose-mcp/internal/pose/delivery_integrity_compact.go -> pose-mcp/internal/delivery/index_schema.go
- created: pose-mcp/internal/delivery/integrity.go
- created: pose-mcp/internal/delivery/integrity_test.go
- created: pose-mcp/internal/delivery/isolate_main_test.go
- renamed: pose-mcp/internal/cli/delivery_later_removal_gaps_test.go -> pose-mcp/internal/delivery/later_removal_gaps_test.go
- renamed: pose-mcp/internal/cli/delivery_later_removal_history_test.go -> pose-mcp/internal/delivery/later_removal_history_test.go
- renamed: pose-mcp/internal/cli/delivery_later_removal_raw_test.go -> pose-mcp/internal/delivery/later_removal_raw_test.go
- renamed: pose-mcp/internal/cli/index_legacy_patch_test.go -> pose-mcp/internal/delivery/legacy_patch_test.go
- created: pose-mcp/internal/delivery/material.go
- created: pose-mcp/internal/delivery/patch_compression_test.go
- created: pose-mcp/internal/delivery/patches.go
- renamed: pose-mcp/internal/cli/index_path_failure_publication_test.go -> pose-mcp/internal/delivery/path_failure_test.go
- created: pose-mcp/internal/delivery/ports_test.go
- created: pose-mcp/internal/delivery/published.go
- renamed: pose-mcp/internal/cli/patch_record_selection_test.go -> pose-mcp/internal/delivery/published_identity_test.go
- created: pose-mcp/internal/delivery/reads.go
- created: pose-mcp/internal/delivery/recorded_digests_test.go
- created: pose-mcp/internal/delivery/relocations.go
- created: pose-mcp/internal/delivery/removals.go
- created: pose-mcp/internal/delivery/reuse_guard.go
- renamed: pose-mcp/internal/cli/patch_reuse_state_test.go -> pose-mcp/internal/delivery/reuse_guard_test.go
- renamed: pose-mcp/internal/cli/index_revision_batch.go -> pose-mcp/internal/delivery/revision_batch.go
- renamed: pose-mcp/internal/cli/index_revision_batch_test.go -> pose-mcp/internal/delivery/revision_batch_test.go
- created: pose-mcp/internal/delivery/shared_rendering_test.go
- renamed: pose-mcp/internal/cli/attribution_follows_head_test.go -> pose-mcp/internal/delivery/trailer_log_test.go
- created: pose-mcp/internal/delivery/trailers.go
- created: pose-mcp/internal/index/README.md
- created: pose-mcp/internal/index/descriptor.go
- created: pose-mcp/internal/index/disk_test.go
- created: pose-mcp/internal/index/generation.go
- created: pose-mcp/internal/index/generation_test.go
- created: pose-mcp/internal/index/graph.go
- created: pose-mcp/internal/index/graph_test.go
- created: pose-mcp/internal/index/material.go
- created: pose-mcp/internal/index/modules.go
- created: pose-mcp/internal/index/modules_test.go
- created: pose-mcp/internal/index/projects.go
- created: pose-mcp/internal/index/projects_test.go
- created: pose-mcp/internal/index/publisher.go
- created: pose-mcp/internal/index/reader.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_integrity_cache.go
- modified: pose-mcp/internal/pose/delivery_integrity_compact_test.go
- modified: pose-mcp/internal/pose/delivery_relocated_artifact_test.go
- created: pose-mcp/internal/pose/delivery_repository.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- created: pose-mcp/internal/pose/delivery_types.go
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/governance_read_view_stream.go
- modified: pose-mcp/internal/pose/history_readers_raw_test.go
- modified: pose-mcp/internal/pose/index_commit.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/index_generation_test.go
- modified: pose-mcp/internal/pose/material_binding.go
- modified: pose-mcp/internal/pose/material_binding_test.go
- modified: pose-mcp/internal/pose/module_discovery.go
- modified: pose-mcp/internal/pose/release_archive.go
- modified: pose-mcp/internal/pose/relocation_authority_round31_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/relocation_stop_round33_test.go
- modified: pose-mcp/internal/pose/review_batch_head.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_policy_baseline.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/pose/spec_trailers.go
- modified: pose-mcp/internal/pose/storage_index_cost_test.go
- modified: pose-mcp/internal/pose/storage_producers_test.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/strict_json_test.go

### Delivery targets
- capability:delivery-and-index-leave-the-cli module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 transfere parsing de mudanças, projeção de grafo e construção do mapa de módulos. R2 verifica a rota tipada atual e o registro em processo. R3 compara a saída com a versão anterior em cópias temporárias isoladas. R4 executa o teste de direção de imports.

### Execution log

- self-review: at=2027-01-01T19:47:44Z session=same passes=2 findings=5 fixed=5 stop=clean

2027-01-01 · R1 concluído. `internal/delivery` lê os commits de cada spec, resolve os
change sets, calcula e reaproveita os digests de patch, procura as remoções
posteriores e monta o grafo. Ele recebe as leituras e o que é da instância por
portas, compostas em `pose.DeliveryRepository`. Em `internal/cli` ficaram os
comandos, as flags de reuso e a impressão dos avisos. A geração do índice já
passava por `internal/index`; o arquivo da CLI só reúne os catálogos e publica.
Os testes do que mudou foram junto, e nenhum se perdeu.

2027-01-01 · Comparação com o motor de 9e0739e07. Numa fixture com remoção,
renomeação, binário, caminho com acento, trailer duplo e artefato não declarado,
122 comparações deram saída, código e índices iguais: artifact-check,
artifact-backfill, surface-check, check, doctor, closeout-check, suggest e index
(com e sem reuso, com --verify, em inglês e português, com descritor ausente,
renderização antiga, atributos, política inválida e sem Git). No clone completo do pose-dist, `pose index --no-reuse`
dos dois motores gravou a mesma árvore `.pose/index`, byte a byte.

2027-01-01 · A revisão própria e a suíte acharam cinco falhas desta mudança, já corrigidas: a
lista dos ancestrais da baseline ignorava o leitor recebido, o artifact-check fora
de um repositório Git mudava o texto do erro, o inventário de chamadas ao Git
citava o arquivo antigo, dois caminhos lógicos escapavam da contagem de literais, e
sete checks da matriz de validação não executavam o pacote para onde seus testes foram.

### Decision D1
- Basis: R1
- `BuildDeliverySurface` continua em `internal/pose`. Ela julga o rastro de requisitos, os critérios dos roadmaps e os perfis de evidência, que são dos pacotes de specs e de validação. Movê-la agora criaria a dependência entre capacidades que a regra de imports proíbe.

### Decision D2
- Basis: R1
- O pacote não recebe o contexto da operação nem a visão de leitura. Ele diz apenas se uma leitura é observada, antecipada ou em lote, e quem compõe decide o orçamento. Assim a CLI, o MCP e os testes usam o mesmo código.

2026-12-30 · Continuidade 14. Antecipada a recusa de reuso para fontes de atributos externas. A reconstrução forçada testa falha do patch e preservação da geração anterior. Evidências e limites em knowledge:pose-continuation-14.

2026-12-28 · Continuidade 13. O coletor ordena cópias das listas de specs e roadmaps, preservando a ordem dos catálogos de origem. TestCollectorOnePass recusa resultado parcial quando a segunda aceitação falha. Três rodadas de index com race passaram. Qualificação de instâncias federadas pendente. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Collector coleta resoluções e aceitações na mesma leitura da projeção. Reader confere os digests e a estabilidade do descritor. Publisher publica a geração sob a trava, revalida as projeções reaproveitadas e o material e aplica a retenção após o commit. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. A coleta de projetos separa referências e raízes disponíveis, inclusive quando a autorização recusa a abertura. TestProjectSetKeepsUnboundReferences preserva a ordenação. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-10. R1 e R3. RepositoryMap reúne módulos e metadados. Encode produz os sete arquivos. PublishCaptured exige a auditoria da captura antes da escrita, recusa raízes ou referências expandidas e preserva o recibo em falha posterior ao commit. TestPublishCaptured e TestIndexGenerationEncoding. Dois clones independentes de fixture com serviços, aplicação, biblioteca, dependências e roadmap produziram os mesmos sete arquivos, descritor e cópias sob generations, com index --no-reuse e index --verify bem-sucedidos. Em Harne8 1a523ef55, os binários 2e797b7e5 e candidato recusaram graphforge/graphforge-web ausente, com stdout e stderr idênticos. Em pose-dist permanece a divergência publicada de show/3.

2026-12-28 — R1 e R3. Grafo de specs no pacote index com escopo de projeto,
recusa de duplicatas e ordem original das dependências. Mantida a referência
às resoluções para verificação da origem publicada. Em fixture local limpa
proj.index-build, index --no-reuse retornou 0 nas duas versões com stdout,
stderr e oito arquivos JSON idênticos byte a byte, inclusive generation.json.
Não houve gravação de índices no Harne8. Faltam coleta e publicação completas
e paridade dos repositórios inteiros.

Extração incremental de tipos, leitura de registros NUL, comparação de claims,
projeção reversa e mapa de módulos. A orquestração Git, a montagem completa
do grafo e a publicação continuam nos adaptadores. A rota pose_delivery_integrity
já usa GetDeliveryIntegrity e não existe ferramenta pose_index ou registro em
processo correspondente. 18 testes passaram com e sem race, além de vet e build.
Na cópia de Harne8 1a523ef5, ambas as CLIs recusaram a geração por diretório
ausente de surface:harne8-abm-insights. Os 12 arquivos iguais não provam R3.

### Requirement trace

- R1 [satisfied] test:TestCollectArtifactGraphInputsGitParity test:TestCollectorOnePass test:TestPublisherRechecksBeforeCommit test:TestDeliveryChangeFraming test:TestIndexSpecGraph
- R2 [satisfied] test:TestDeliveryIntegrityToolReadsProjectScopedGraphAndReversePath
- R3 [deferred-integration: falta o Harne8, que não está nesta máquina e cuja geração a base já recusava] test:TestIndexGenerationRetriesOutputAndBindingsAsOneReadView
- R4 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
A coleta de change sets, o grafo de entregas e a geração do índice moram em `internal/delivery` e `internal/index`, sem importar a CLI. Falta comparar o índice no Harne8 e fechar a spec em lote.
