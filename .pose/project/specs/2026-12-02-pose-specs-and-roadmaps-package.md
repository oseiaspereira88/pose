---
slug: pose-specs-and-roadmaps-package
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 32
components: pose-mcp
task_type: refactor
delivers: capability:specs-and-roadmaps-package
surface: standard
---

# Spec: Pacote de specs e roadmaps

## 1. Intent

### Goal

Catálogo, parse, ciclo de vida, trace e follow-ups de specs e roadmaps formam um pacote próprio.

### Business value

É a capacidade mais consultada por todas as outras e hoje é parte do `Store`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Parse, catálogo, ciclo de vida, trace e follow-ups moram no pacote.
- R2: As outras capacidades consultam specs por esse pacote.
- R3: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/specs/transfer.go
- created: pose-mcp/internal/specs/transfer_test.go
- modified: pose-mcp/internal/cli/adoption_metrics.go
- modified: pose-mcp/internal/cli/amend.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/commit.go
- modified: pose-mcp/internal/cli/delegated_verdicts_test.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/governed_effects_test.go
- modified: pose-mcp/internal/cli/lint_slug_path_test.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: pose-mcp/internal/cli/multirepo_agent_flow_test.go
- modified: pose-mcp/internal/cli/portfolio_projection.go
- modified: pose-mcp/internal/cli/portfolio_projection_test.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/review_groups.go
- modified: pose-mcp/internal/cli/setup.go
- modified: pose-mcp/internal/cli/spec_format.go
- modified: pose-mcp/internal/cli/spec_format_test.go
- modified: pose-mcp/internal/cli/specs_cmd_test.go
- modified: pose-mcp/internal/cli/specs_parallel.go
- modified: pose-mcp/internal/cli/state_attention.go
- modified: pose-mcp/internal/cli/state_providers.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/cli/trace_replay.go
- modified: pose-mcp/internal/cli/trace_replay_test.go
- modified: pose-mcp/internal/cli/upgrade_test.go
- modified: pose-mcp/internal/mcpserver/server.go
- modified: pose-mcp/internal/pose/action_recovery_preflight_test.go
- modified: pose-mcp/internal/pose/action_request.go
- modified: pose-mcp/internal/pose/action_scoping.go
- modified: pose-mcp/internal/pose/action_target_scoping_test.go
- modified: pose-mcp/internal/pose/artifact_claims_boundary_test.go
- modified: pose-mcp/internal/pose/artifact_ref_test.go
- modified: pose-mcp/internal/pose/assumption_validity_test.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_review_policy.go
- modified: pose-mcp/internal/pose/closeout_review_policy_test.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/estimate.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- modified: pose-mcp/internal/pose/flow_policy.go
- modified: pose-mcp/internal/pose/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/governance_replay.go
- modified: pose-mcp/internal/pose/governed_effects.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- modified: pose-mcp/internal/pose/legacy_inventory.go
- modified: pose-mcp/internal/pose/milestone_closes_when_reached_test.go
- modified: pose-mcp/internal/pose/milestone_review_proportional_test.go
- modified: pose-mcp/internal/pose/next_work.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/parallel_specs.go
- modified: pose-mcp/internal/pose/pointers.go
- modified: pose-mcp/internal/pose/readiness.go
- modified: pose-mcp/internal/pose/readiness_phases.go
- modified: pose-mcp/internal/pose/readiness_test.go
- modified: pose-mcp/internal/pose/release_claimed_fragments.go
- modified: pose-mcp/internal/pose/release_selection.go
- modified: pose-mcp/internal/pose/release_sufficiency.go
- modified: pose-mcp/internal/pose/remediation_lineage_test.go
- modified: pose-mcp/internal/pose/review_approval_follows_children_test.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: pose-mcp/internal/pose/review_operation_view_test.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_scope_operation_view_test.go
- modified: pose-mcp/internal/pose/roadmap_reviews_findings_test.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/spec_catalogue_test.go
- modified: pose-mcp/internal/pose/spec_discovery_projection.go
- modified: pose-mcp/internal/pose/spec_discovery_projection_test.go
- modified: pose-mcp/internal/pose/spec_facts.go
- modified: pose-mcp/internal/pose/spec_lookup_test.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/pose/spec_snapshot_test.go
- modified: pose-mcp/internal/pose/spec_test.go
- modified: pose-mcp/internal/pose/spec_transfer_test.go
- modified: pose-mcp/internal/pose/start_test.go
- modified: pose-mcp/internal/pose/storage_residue.go
- modified: pose-mcp/internal/pose/techdebt.go
- created: pose-mcp/internal/specs/progress.go
- created: pose-mcp/internal/specs/reader.go
- created: pose-mcp/internal/specs/reader_test.go
- created: pose-mcp/internal/specs/start.go
- created: pose-mcp/internal/specs/start_test.go
- created: pose-mcp/internal/specs/visit.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/closeout_adr_associations.go
- modified: pose-mcp/internal/pose/estimate_test.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- created: pose-mcp/internal/specs/lifecycle.go
- created: pose-mcp/internal/specs/lifecycle_test.go
- created: pose-mcp/internal/specs/roadmap_catalogue.go
- created: pose-mcp/internal/specs/split.go
- created: pose-mcp/internal/specs/split_test.go
- created: .pose/execution/starts/pose-specs-and-roadmaps-package.json
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_catalogue.go
- modified: pose-mcp/internal/pose/roadmaps.go
- modified: pose-mcp/internal/pose/remediation_lineage.go
- modified: pose-mcp/internal/pose/trace.go
- modified: pose-mcp/internal/pose/trace_mutations.go
- modified: pose-mcp/internal/pose/followups_parse.go
- created: pose-mcp/internal/specs/spec.go
- created: pose-mcp/internal/specs/catalogue.go
- created: pose-mcp/internal/specs/roadmaps.go
- created: pose-mcp/internal/specs/trace.go
- created: pose-mcp/internal/specs/trace_mutations.go
- created: pose-mcp/internal/specs/followups.go
- created: pose-mcp/internal/specs/spec_test.go
- created: pose-mcp/internal/specs/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/followups.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/knowledge_usage.go
- modified: pose-mcp/internal/cli/semantic_suggest.go
- modified: pose-mcp/internal/core/README.md
- created: pose-mcp/internal/core/coverage.go
- modified: pose-mcp/internal/pose/assessment_scan.go
- modified: pose-mcp/internal/pose/followup_candidates.go
- modified: pose-mcp/internal/pose/followup_candidates_test.go
- modified: pose-mcp/internal/pose/followup_metadata_routing_test.go
- modified: pose-mcp/internal/pose/legacy_ledger.go
- modified: pose-mcp/internal/pose/obligation_sources.go
- modified: pose-mcp/internal/pose/residual_dimensions.go
- modified: pose-mcp/internal/pose/residual_identity.go
- modified: pose-mcp/internal/pose/residual_identity_test.go
- modified: pose-mcp/internal/pose/residual_nature_commitment_test.go
- modified: pose-mcp/internal/pose/residual_triage.go
- modified: pose-mcp/internal/pose/source_coverage.go
- modified: pose-mcp/internal/pose/techdebt_coverage_test.go
- created: pose-mcp/internal/specs/followup_candidates.go
- created: pose-mcp/internal/specs/followup_read.go
- created: pose-mcp/internal/specs/followup_read_test.go
- renamed: pose-mcp/internal/pose/followup_routing.go -> pose-mcp/internal/specs/followup_routes.go
- created: pose-mcp/internal/specs/followup_routes_test.go
- created: pose-mcp/internal/specs/path_slug.go
- created: pose-mcp/internal/specs/residual_dimensions_test.go
- created: pose-mcp/internal/specs/residual_identity_test.go
- created: pose-mcp/internal/specs/residuals.go
- created: pose-mcp/internal/specs/similarity.go
- created: pose-mcp/internal/specs/similarity_test.go

### Delivery targets
- capability:specs-and-roadmaps-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 cobre parse de ciclo de vida, índices por identidade, roadmaps, trace, mutantes e metadados de follow-up. R2 compara consumidores e leituras com a versão anterior. R3 executa a guarda de imports.

### Execution log

- self-review: at=2027-01-01T20:27:46Z session=same passes=3 findings=2 fixed=2 stop=clean

2027-01-01 · R1 concluído. Foram para `internal/specs` a leitura dos follow-ups nos
três layouts, as identidades e dimensões do trabalho residual, as rotas entre specs,
os candidatos a reconciliação e a busca de textos parecidos. `SourceCoverage`, usada
por vários pacotes, foi para `internal/core`. Nenhum teste se perdeu e
TestFollowupSourceReadsEveryLayoutThroughItsPorts é novo.

2027-01-01 · Comparação com o motor de 9e0739e07 em quatro fixtures: layouts 1 e 2,
specs planas, em pasta e divididas, catálogo íntegro e catálogo com perda. As 722
comparações de saída, código e árvore de arquivos não mostraram diferença. Elas cobrem
new-spec, new-roadmap, start, validate, index, selo, atestação e fechamento de uma
spec, além das leituras de followups, specs, next, check e state. Outros 24 cenários de
spec-transfer entre três projetos também deram resultado igual.
No checkout do pose-dist, nove leituras, duas prévias de bundle e uma de fechamento
também coincidiram. `followups --similarity` e `portfolio-projection` não terminaram na
árvore inteira: foram comparadas, e coincidiram, só com as 90 specs mais recentes.

2027-01-01 · A autorrevisão achou dois problemas, ambos corrigidos: verificações da
matriz não executavam os testes que mudaram de pacote, e `techdebt.go`, lido como
modelo neutro, citava o caminho do módulo (TestProjectAgnosticSourceTemplates). O
segundo foi a única falha da suíte completa, e o teste passou depois da correção.

2027-01-01 · A ordem dos erros de `pose check` com catálogo incompleto varia entre
execuções. O motor anterior já variava; não foi alterado aqui.

2026-12-28 · Continuidade 13. A prévia e a recuperação da transferência compartilham RewriteTransferReferences. TestTransferReferenceFields separa dependências, consumo e referências de milestones. Passaram Transfer e TransitionStart em specs e pose. Travas e diário federado ainda pertencem ao adaptador. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. O catálogo substitui as consultas de Store na CLI, MCP e demais consumidores. Progress aplica as regras de marcos. StartPlan e StartJournal assumem prontidão, aplicação, retomada e cancelamento com a visão e as travas do chamador. Foram comparadas 24 execuções com b240dd1d9. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. O catálogo usa a visão de arquivos do chamador. A transição de início valida os dois digests e permite retomar a publicação interrompida. TestTransitionStartResume cobre retomada e conflito. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. A leitura ordenada das seções legadas usa a visão
de arquivos fornecida pelo adaptador. Em três fixtures (status presente,
ausente ou link pendente), specs, filtro por status, followups e next
geraram 12 pares idênticos de stdout, stderr e código de saída frente a
24d079f60. Inclui recusa por catálogo incompleto e perda de cobertura.

Parse de specs e marcos, índice e cópias isoladas, filtros, interpretação de
follow-ups e trace com mutantes foram extraídos. As consultas pelo adaptador
usam o mesmo pacote. A leitura de specs divididas, o controle da descoberta e
as mutações de ciclo de vida continuam no Store. A comparação preservou 359301
bytes em specs --visibility all --json e 880 no lint estrito da spec de core.
Duas sessões stdio sobre essa spec coincidiram byte a byte (67864 e 62362
bytes, incluindo initialize e tools/list).

### Decision D1
- Basis: R1
- A trava de ciclo de vida continua no adaptador. O dono dela é a identidade de processo que as execuções delegadas, os runtimes e a geração dos índices também usam. O pacote recebe a trava pronta em StartJournal.

### Decision D2
- Basis: R1
- A descoberta de arquivos, com confinamento de caminhos e orçamento de leitura, continua no adaptador. Ela depende do layout da instância e da visão de leitura da operação, que a regra de imports deixa fora do pacote.

### Requirement trace

- R1 [satisfied] test:TestStartJournalRecovery test:TestCatalogueProjection test:TestSplitSpecReadPort test:TestFollowupSourceReadsEveryLayoutThroughItsPorts
- R2 [satisfied] test:TestCatalogueReopensAndChecksFallback test:TestSpecCatalogueResolverRebindingAndConcurrentReads
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
`internal/specs` é dono do parse, do catálogo, do ciclo de vida, do trace, dos
follow-ups e dos roadmaps. As demais capacidades consultam por ele; a trava e a
descoberta de arquivos ficam no adaptador. Sem mudança de comportamento.
