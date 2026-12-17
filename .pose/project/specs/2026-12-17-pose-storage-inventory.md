---
slug: pose-storage-inventory
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-artifact-classes
priority: 3
components: pose-mcp
task_type: feature
delivers: surface:storage-inventory
surface: standard
---

# Spec: Inventário explicável e somente leitura

## 1. Intent

### Goal
Responder quanto a instância ocupa, por que cresceu e quem mantém cada conjunto, por CLI e JSON.

### Business value
O levantamento manual precisou separar 43 arquivos locais do material versionado e distinguiu duplicação física de representações exigidas.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR em proposta](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não executar manutenção, publicar índices ou expor nomes e conteúdo de sessões privadas.

## 2. Requirements

- R1: Oferecer `pose storage status` resumido e `pose storage analyze` detalhado por família, tipo, escopo, produtor e coorte, com `--json` versionado. Mostrar a revisão e a origem de cada número.
- R2: Separar bytes lógicos, alocação disponível, versionados no HEAD, mudanças locais, ignorados e estimativas históricas opcionais. Declarar unidades e tratamento de hardlinks. Nunca anunciar ganho de rede com base em bytes locais.
- R3: Apurar idade por evento semântico e publicar uma faixa desconhecida. Mostrar uso protegido, temporário e estimado sem somar duas vezes os objetos compartilhados.
- R4: Limitar tempo, entradas, leituras e memória. Informar cobertura parcial, causa e ação corretiva diante de corrida, limite, falta de Git ou acesso negado. Redigir identificadores privados antes da saída.

## 3. Technical Plan

### Affected areas
Percorrer por descritores confinados e sem seguir links. Reutilizar o catálogo e a visão de leitura. Registrar totais diretos e agregados em campos distintos e paginar os detalhes dentro da mesma revisão.

### Artifacts
- created: pose-mcp/internal/pose/storage_inventory.go
- created: pose-mcp/internal/pose/storage_inventory_test.go
- created: pose-mcp/internal/cli/storage.go
- created: pose-mcp/internal/cli/storage_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go

### Delivery targets
- surface:storage-inventory module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Fixar o schema de saída e os limites padrão.
- [ ] Implementar censo e agregação.
- [ ] Cobrir erros parciais, privacidade e leitura sem efeitos.

## 5. Decisions

Recuperável é uma projeção condicionada à política e à cobertura. O inventário sozinho não autoriza ações.

## 6. Validation

### Strategy
Comparar com um censo independente em clone limpo, árvore suja, sem Git e com hardlinks. Interromper uma leitura no meio. Conferir texto e JSON, códigos de saída e igualdade de toda a árvore antes e depois.

### Deterministic checks
Execute `pose lint-spec pose-storage-inventory --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
