---
slug: pose-storage-pack-adoption
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-review-evidence-packs-preserve-witnesses, pose-storage-evidence-portability, pose-storage-scale-benchmarks
priority: 11
components: pose-mcp
task_type: feature
delivers: surface:storage-pack-adoption
surface: standard
---

# Spec: Substituição reversível de originais por pacotes verificados

## 1. Intent

### Goal
Permitir liberar espaço de representações redundantes depois de uma migração recuperável e sem perder bytes lógicos.

### Business value
Criar um pacote mantendo todos os originais aumenta o consumo. A troca física exige uma autorização própria.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não expirar evidência, remover histórico Git ou conceder uma exceção genérica a exclusões de arquivos.

## 2. Requirements

- R1: Exigir decisão explícita de substituição, leitores e escritores qualificados em todas as pontas, pacote verificado em segunda leitura e capacidade de restauração completa. Manter a origem quando um consumidor for desconhecido.
- R2: Produzir preview com identidades, blobs originais, pacote, espaço temporário, consumidores, economia líquida e digest. Exigir autorização local e digest atual para publicação.
- R3: Publicar o vínculo entre nomes lógicos e entradas antes de retirar cópias redundantes. Registrar testemunho de realocação por objeto e commit restrito. History-check só admite a troca exata comprovada e continua recusando adulteração.
- R4: Retomar sob trava a partir de cada fronteira durável. Na reversão recuperar bytes idênticos, preservar rejeições e impedir dois escritores canônicos. Não substituir automaticamente pacotes existentes por versões mutáveis.
- R5: Comprovar ganho líquido no checkout e medir deltas Git por atualização incremental. Se o custo superar o orçamento ou a leitura histórica divergir, manter o armazenamento anterior.

## 3. Technical Plan

### Affected areas
Implementar plano de migração e restauração distinto de cleanup. Antes de retirar cópias, verificar acessos por revisão fixada, clone sem cache, contestação de achado e comando isolado. Proteger snapshots de vinculação da poda.

### Artifacts
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/storage.go
- created: pose-mcp/internal/pose/storage_pack_migration.go
- created: pose-mcp/internal/pose/storage_pack_migration_test.go
- created: pose-mcp/internal/cli/storage_pack.go
- created: pose-mcp/internal/cli/storage_pack_test.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/pose/relocation_journal.go

### Delivery targets
- surface:storage-pack-adoption module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Qualificar o conjunto de leitores e preparar prévia.
- [ ] Implementar publicação transacional recuperável.
- [ ] Exercitar restauração, histórico bruto e comparação de custos.

- [ ] Registrar o check `storage-pack-roundtrip` na matriz e produzir resultado estruturado com proveniência da revisão candidata.

## 5. Decisions

A mudança troca a representação física. A obrigação de recuperar o original permanece.

## 6. Validation

### Strategy
Injetar interrupção em cada transição, disco cheio, perda de rede, assinatura inválida, publicação concorrente e remoção extra no commit. Comparar a verificação original, empacotada e restaurada de uma rodada recusada.

### Deterministic checks
Execute `pose lint-spec pose-storage-pack-adoption --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
