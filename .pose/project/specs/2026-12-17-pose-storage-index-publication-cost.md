---
slug: pose-storage-index-publication-cost
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-scale-benchmarks, pose-index-commits-carry-pose-index
priority: 9
components: pose-mcp
task_type: feature
delivers: capability:storage-index-publication-cost
surface: standard
---

# Spec: Custo das gerações de índice e do histórico Git

## 1. Intent

### Goal
Reduzir mudanças de índice sem alteração semântica e quantificar o custo real no Git.

### Business value
O estudo de delivery-integrity encontrou 2.050 blobs na seleção pelos dois caminhos. Pacote de transporte, working tree e objetos locais têm perfis muito diferentes.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não remover task-map.json, o descritor atual ou snapshots de realocação. Não reescrever história nem executar manutenção global do Git.

## 2. Requirements

- R1: Medir checkout, objetos novos, pacote de transferência reproduzível e linhas alteradas com entradas idênticas, uma spec nova, versão publicada, lote e merge.
- R2: Garantir bytes e identidade estáveis para a mesma entrada. Evitar republicações idênticas e commits vazios respeitando travas, descritor, POSE-Index, revisão fixada e frescor.
- R3: Comparar a publicação atual com projeções locais reconstruíveis e particionamento determinístico. Adotar mudança de formato somente com orçamento aprovado, leitor de transição, compatibilidade de CI e restauração demonstrada.
- R4: Demonstrar leitura sem cache e sem rede em clone limpo e worktree de revisão. Uma projeção ausente não pode significar um conjunto vazio de obrigações.

- R5: Na leitura do índice publicado, contabilizar uma só vez os bytes imutáveis compartilhados pelas provas de uma execução. Manter os limites por proprietário e globais, cobrar cópias independentes e preservar a leitura sem cache quando excedidos.

## 3. Technical Plan

### Affected areas
Instrumentar o gerador antes de otimizar. Distinguir entradas governadas, conjunto publicado, gerações ignoradas e snapshots permanentes. Medir a frequência dos produtores de commits de índice após a adoção de POSE-Index.

### Artifacts
- modified: pose-mcp/internal/pose/delivery_integrity_cache.go
- modified: pose-mcp/internal/pose/graph_cache_measure_test.go
- created: pose-mcp/internal/pose/storage_index_cost.go
- created: pose-mcp/internal/pose/storage_index_cost_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/index_commit.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/index_generation_test.go
- created: scripts/bench_index_publication.py
- modified: pose-mcp/internal/cli/storage_scale_test.go
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/index-cost.md
- created: .pose/execution/starts/pose-storage-index-publication-cost.json

### Delivery targets
- capability:storage-index-publication-cost module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Medir a linha de base e propor opção compatível.
- [x] Suprimir publicações redundantes comprovadas.
- [x] Exercitar leitores antigos e clones novos.

## 5. Decisions

Usar o custo do cenário real de distribuição para julgar a mudança. Não inferir economia de rede pelo tamanho aparente.

- Preservar a geração e o vínculo da revisão local somente quando a reconstrução prova equivalência com o descritor completo de um commit exclusivo de índice. Conservar a publicação de cópias imutáveis e a troca do descritor ao final.
- Conforme `knowledge:adr-storage-lifecycle-review` e `knowledge:pose-instance-layout-and-migration`, preservar os originais, os registros de realocação e a compatibilidade do layout. Nenhum formato de armazenamento ou perfil foi adotado.

## 6. Validation

### Strategy
Gerar duas vezes a mesma árvore, alterar apenas um insumo, corromper o descritor e interromper publicação. Comparar claims, arestas, selos, atribuições, histórico, bytes e contagem de commits.

### Deterministic checks
Execute `pose lint-spec pose-storage-index-publication-cost --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageScale
- R2 [satisfied] test:TestStorageIndexOnlyReplacesChangedProjections
- R3 [satisfied] test:TestStorageScale
- R4 [satisfied] test:TestStorageScale
- R5 [satisfied] test:TestGraphByteEstimateChargesSharedProvenanceOnce

## 7. Final Report

### Delivered scope
Implementação em revisão adiada. O [ensaio de publicação](../../knowledge/reports/pose-storage-retention/2026-12-17/index-cost.md) registra os custos, o teste com leitor anterior, os controles de falha e os limites das alternativas. O encerramento depende das revisões e das dependências declaradas.

Na revisão 93f4ede14, o índice de 20.998.195 bytes ultrapassou a estimativa de 96 MiB por worktree. Os 51 acessos reconstruíram o grafo. Ao contar cada região de memória compartilhada das provas uma vez, a estimativa caiu de 102.859.502 para cerca de 70.648.000 bytes, ante 52.467.258 bytes medidos no heap. O ensaio registrou uma construção e 50 acertos. A tabela temporária rastreia até 8.192 regiões. O excesso continua contabilizado de forma conservadora. Não houve alteração de formato nem dos limites do cache.

### Execution log

2026-12-27 — b60955e10, 6058af891 e 344c97668. A fixture de publicação alterava o manifesto e o journal após a emissão do recibo, invalidando o replay. Preservados os bytes gerados. A comparação dos dois packs usa a mesma entrada no mesmo ensaio. Sem promessa de igualdade entre novas preparações em instantes distintos. Nove testes com e sem race, incluindo TestStorageScale, verificação offline, clone e worktree sem cache.
