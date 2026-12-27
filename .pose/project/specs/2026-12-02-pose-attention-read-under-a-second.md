---
slug: pose-attention-read-under-a-second
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 7
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-attention-read-under-a-second
---

# Spec: A leitura do Attention perto de 1 s no corpus do Harne8

## 1. Intent

### Goal

A projeção de Attention responde perto da meta de 1 s registrada em `pose-obligation-projection`, no corpus do Harne8.

### Business value

Hoje cada leitura do Attention leva de 30 a 37 s no Harne8 (follow-up de `harne8-adopt-agency-readiness`), o que torna a superfície impraticável.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `harne8-adopt-agency-readiness`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição localiza onde vão os 30 a 37 s.
- R2: A leitura no corpus do Harne8 fica abaixo de 3 s, com a meta de 1 s registrada como próxima etapa se não for atingida.
- R3: A saída da projeção é idêntica antes e depois.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-attention-read-under-a-second.json
- modified: pose-mcp/internal/pose/governance_history_batch.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/git_batch.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/artifact_ref_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/index_material_kept.go
- modified: pose-mcp/internal/pose/index_material_kept_test.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/roadmaps.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- created: pose-mcp/internal/cli/attention_corpus_test.go
- modified: pose-mcp/internal/pose/review_plan_test.go
- created: pose-mcp/internal/pose/roadmap_scope_prefix_test.go

### Delivery targets

- capability:pose-attention-read-under-a-second module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Cumprir o requisito de desempenho pendente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestProjectionIsReadOnlyAndNavigableToItsSource
- R3 [satisfied] test:TestStateAttentionAndMCPShareIDs test:TestBundleScopePrefixKeepsAmbiguityAndTruncation

## 7. Final Report

### Delivered scope

Harne8 1a523ef5, com GIT_TRACE2_EVENT, 97,771 s e 3700 processos passaram para 40,062 s e 1687. A projeção só diferiu em horários, idades e duração dos produtores. O perfil apontou 45,57 s de CPU na verificação de recibos e 31,66 s na preparação de revisões, com chamadas sobrepostas.

Uma segunda medição de CPU mostrou 22,12 s na leitura repetida dos prefixos JSON. Com a leitura dos escopos por digest e o status compartilhado de 07.06, state --attention --json levou 12,053 s e 1643 processos Git. As 881 obrigações e a identidade do snapshot coincidiram com a versão anterior à frente. Apenas generated_at, observed_at, age_seconds e producer_seconds variaram.

### Residual risks

R2 pendente. Closeout levou 10,80 s e start 8,06 s em paralelo. A verificação de insumos federados e o plano de revisão ainda pesam na leitura. O próximo limite é 3 s, com meta de 1 s.

### Execution log
- 2026-12-27. Execução concorrente de specs e marcos com coleta em ordem e validação final após a junção. A mesma leitura de prefixo atende à verificação de ambiguidade do cabeçalho sem substituir a validação integral. Build, go vet e 32 testes localizados com -race em internal/pose e internal/cli passaram, inclusive a equivalência dos IDs da CLI e MCP.
- 2026-12-27. Resoluções diretas de specs reaproveitadas por catálogo e leitura auditada. Mantidas autorização, admissão de layout, travessia de dependências e verificação de redirecionamentos. TestArtifactGraphSnapshotReauthorizesAndCopiesDirectSpecs e testes ArtifactGraph passaram.
- 2026-12-27. Leitura em lote de blobs de specs e roadmaps com revisão integral na construção isolada e na reconferência. TestMaterialBatchPreservesGitEvidence passou. O perfil chegou a 930 processos Git na combinação com a resolução direta. artifact-check --strict --from 8a4320a8b^ --to f4e629261 falhou na verificação histórica show/3 de pose-clean-activation-evidence. Nenhum digest publicado foi alterado.
- 2026-12-27, 07.03.R2. O plano lê e valida o índice a cada chamada, reaproveitando o mapa reverse por digest e produtor. go test ./internal/pose -run Test(ReviewPlan|LatestBundleScopes|ProjectionIsReadOnly) -count=1 passou. Medições intermediárias em 4,940 e 4,751 s com JSON normalizado igual. Continuidade em knowledge:pose-continuation-07.
- 2026-12-27, 07.03.R2. go test -race ./internal/pose -run TestIndexMaterial -count=1 passou em 09c0b0e78. Reutilização do prefixo por produtor na operação auditada. go test ./internal/pose -run Test(LatestBundleScopes|BundleScopePrefix|ProjectionIsReadOnly|IndexMaterial) -count=1 e build da CLI passaram.

- 2026-12-27, 07.03.R2 em andamento. Go 1.26.11, GOMAXPROCS=4, Harne8 1a523ef5. Na main b080b4a4, primeira leitura 7,009 s e mediana quente 6,397 s (3 amostras). O perfil mostrou 2,43 s de CPU na construção federada. Coordenei a construção por chave na operação e reutilizei os metadados já congelados. Duas leituras de diagnóstico em 7,074 s e 5,918 s, com JSON normalizado igual e 1386 processos Git na execução instrumentada. go test ./internal/pose -run Test(IndexMaterial|GovernanceReadView|ProjectionIsReadOnly) -count=1 passou, incluindo alteração do insumo após leitura concorrente.

Implementação e testes locais, sem fechamento.
- Rodada local 07. Harne8 1a523ef5, com GIT_TRACE2_EVENT, 97,771 s e 3700 processos passaram para 40,062 s e 1687. A projeção só diferiu em horários, idades e duração dos produtores. O perfil apontou 45,57 s de CPU na verificação de recibos e 31,66 s na preparação de revisões, com chamadas sobrepostas.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
