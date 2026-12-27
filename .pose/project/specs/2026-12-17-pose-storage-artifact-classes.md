---
slug: pose-storage-artifact-classes
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-lifecycle-decision, pose-instance-layout-decision
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:storage-artifact-classes
surface: standard
---

# Spec: Cada produtor declara o ciclo de vida dos seus artefatos

## 1. Intent

### Goal
Classificar as saídas do motor pela função, inclusive arquivos de naturezas diferentes dentro da mesma pasta.

### Business value
Um checkpoint e uma reserva de tentativa moram em execution, mas só a reserva explica o consumo de quota.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não inferir descartabilidade pelo diretório, por tamanho zero ou por extensão.

## 2. Requirements

- R1: Cobrir os produtores dos dois layouts por identidade estável, incluindo emissões de CLI, MCP, scaffolds, migrações e jobs. Aceitar as classes permanente, probatória, operacional, temporária e derivada.
- R2: Declarar para cada tipo o responsável, a origem canônica, sensibilidade, local permitido, consumidores, política Git, evento de promoção, relógio e condições de remoção.
- R3: Fazer a validação recusar produtores novos sem classificação e regras ambíguas. Tratar entradas externas sem regra como desconhecidas e mantê-las intactas.
- R4: Separar as sete projeções de index, o descritor e task-map.json. Preservar barreiras, journals, chaves, locks vivos e arquivos pessoais fora da coleta.

## 3. Technical Plan

### Affected areas
Criar um catálogo tipado no domínio e um teste de cobertura para os pontos de escrita. Reutilizar InstancePath e a classificação de insumos da revisão. Permitir que um tipo operacional seja promovido a prova antes do selo.

### Artifacts
- created: pose-mcp/internal/pose/storage_classes.go
- created: pose-mcp/internal/pose/storage_classes_test.go
- modified: pose-mcp/internal/cli/install_review_subject_test.go
- created: .pose/execution/starts/pose-storage-artifact-classes.json
- modified: .pose/governance/validation-matrix.json

### Delivery targets
- capability:storage-artifact-classes module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Mapear tipos e transições do inventário.
- [x] Implementar resolução com precedência explícita.
- [x] Integrar o teste de cobertura à matriz.

## 5. Decisions

A identidade semântica sobrevive a uma realocação. A localização é uma restrição adicional.

## 6. Validation

### Strategy
Usar fixtures com todos os produtores, incluindo misturas em execution, knowledge e index. Introduzir um escritor sem classe, duas regras concorrentes, um symlink e um nome desconhecido. Exigir erro de cobertura sem recomendar descarte.

### Deterministic checks
Execute `pose lint-spec pose-storage-artifact-classes --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageProducerCoverage
- R2 [satisfied] test:TestStorageProducerCustody
- R3 [satisfied] test:TestStorageMixedProducers
- R4 [satisfied] test:TestStorageProducerCoverage

## 7. Final Report

### Delivered scope
O catálogo descritivo identifica produtores e tipos nos dois layouts. O teste de instalação e atualização verifica a cobertura junto à classificação de insumos de revisão. Reutilizamos o resolvedor sem mudar sua semântica. Após a decisão R4 (`act-bb2c742770d8a132`, opção base), o catálogo associa cada tipo a classe inicial, fonte, sensibilidade, consumidores, política Git, promoção, relógio e condição de saída. O produtor e a família de armazenamento identificam o dono e o local. A promoção define a obrigação anterior ao selo. O censo não infere vínculos históricos nem os modifica. Todos os tipos permanecem protegidos.

### Execution log

2026-12-27 — 0e043faca. Passaram os três testes de cobertura, custódia e produtores mistos. Classes iniciais não autorizam remoção.
