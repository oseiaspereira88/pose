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
- modified: pose-mcp/internal/pose/layout_one_identity_test.go
- modified: pose-mcp/internal/pose/release_manifest_integrity.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_bundle_checkout_head_test.go
- modified: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/current_material_cache_test.go
- modified: pose-mcp/internal/pose/material_binding.go
- modified: pose-mcp/internal/cli/material_engine.go
- modified: pose-mcp/internal/cli/change_set_root_test.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_ledger_memo_test.go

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
- [x] Demonstrar a leitura abaixo de 3 s no Harne8
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestProjectionIsReadOnlyAndNavigableToItsSource
- R2 [deferred-integration: mediana quente de 4,224 s no Cloud na continuidade 12] test:TestAttentionHarne8
- R3 [satisfied] test:TestStateAttentionAndMCPShareIDs test:TestBundleScopePrefixKeepsAmbiguityAndTruncation test:TestAttentionDiffOnlySharesVerifiedPairs test:TestAttentionCheckoutHeadIsAudited

## 7. Final Report

### Delivered scope

Harne8 1a523ef5, com GIT_TRACE2_EVENT, 97,771 s e 3700 processos passaram para 40,062 s e 1687. A projeção só diferiu em horários, idades e duração dos produtores. O perfil apontou 45,57 s de CPU na verificação de recibos e 31,66 s na preparação de revisões, com chamadas sobrepostas.

Uma segunda medição de CPU mostrou 22,12 s na leitura repetida dos prefixos JSON. Com a leitura dos escopos por digest e o status compartilhado de 07.06, state --attention --json levou 12,053 s e 1643 processos Git. As 881 obrigações e a identidade do snapshot coincidiram com a versão anterior à frente. Apenas generated_at, observed_at, age_seconds e producer_seconds variaram.

Em 2026-12-27, TestAttentionHarne8 passou no corpus 1a523ef5, comparando b080b4a4 e a implementação de f47b1ddcd, sem builds concorrentes. CLI em processos independentes, Linux amd64, Go 1.26.11, GOMAXPROCS=4. Após a primeira leitura por binário (6,983 e 2,572 s), medianas de cinco leituras quentes de 6,325 e 2,605 s. As cinco candidatas levaram 2,641 / 2,605 / 2,491 / 2,501 / 2,636 s. Com POSIX_FADV_DONTNEED por arquivo antes de cada leitura, três amostras por binário, 7,076 / 6,874 / 6,506 s e 2,911 / 2,915 / 2,831 s. Nas duas séries as 881 obrigações e todo o JSON, salvo os quatro campos temporais acima, coincidiram. Perfis separados com pprof e GIT_TRACE2_EVENT passaram de 8,66 para 4,71 s de CPU amostrada e de 1643 para 930 processos Git. O perfil instrumentado final levou 3,13 s.

### Residual risks

A meta ideal de 1 s permanece para a próxima etapa. O corpus já tinha seis limitações de índice e freshness unknown. A cobertura permaneceu incompleta nas duas versões. O descarte de páginas é consultivo, sem garantia de cache físico vazio.

### Execution log

2026-12-28 · Continuidade 13. O leitor de cada snapshot de release reutiliza a versão de layout de um único commit completo. Não guarda falhas nem referências móveis. Passaram 13 testes de layout, manifesto, snapshot e limite de Store. Medição local em pose-dist, sem qualificar a meta de Harne8. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Pares imutáveis de commits na mesma raiz compartilham apenas diffs bem-sucedidos por projeção, limitados a 64 pares e 8 MiB. O escopo classifica cada caminho novamente. No Harne8 1a523ef55, 738 processos Git passaram para 686 e as 881 obrigações coincidiram fora dos campos de tempo. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. Uma projeção reaproveita a resolução do commit de checkout até a auditoria final. TestAttentionCheckoutHeadIsAudited recusa a mudança de HEAD. A comparação normalizada manteve as 881 obrigações em Harne8. Verificações e limites em knowledge:pose-continuation-12.

- 2026-12-28. R2 e R3, CLI após o lote por árvore. TestCurrentMaterialBatchBindsOnlyCacheMisses e TestAttentionMaterialGraphMatchesIndividualTrees cobrem troca de HEAD, entradas ausentes, falha do lote e equivalência por conjunto. Foram 29 testes localizados com e sem -race, vet e build. Em 1a523ef5, TestAttentionHarne8 preservou o JSON normalizado e 881 obrigações. Medianas quentes na base e na candidata 6.578279926s 2.507151538s. A frio consultivo, medianas de 7,304 s e 2,795 s. Uma leitura excedeu 3 s (3,057 s). GIT_TRACE2_EVENT em separado passou de 930 para 788 processos. A meta ideal de 1 s continua pendente.

- 2026-12-28. Após a frente 15, TestAttentionHarne8 mediu medianas quentes de 6,732 s e 2,825 s. No descarte consultivo por arquivo, 7,206 s e 3,058 s (3,107 / 2,986 / 3,058). Em perfil separado foram 930 processos Git. TestAttentionPolicyParseIsOperationLocal verifica análise por consumidor com cópias independentes e atribuição de mudança na auditoria. Recorte de 26 testes normais e race, build e vet passaram. Sozinha a reutilização da política não resolveu a variação a frio (mediana de 3,107 s).

- 2026-12-27. 138 testes localizados em internal/pose e internal/cli, 38 distintos com -race e TestAttentionHarne8 em separado passaram. Procedimento no handoff. Sem validação integral do módulo nesta rodada.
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
