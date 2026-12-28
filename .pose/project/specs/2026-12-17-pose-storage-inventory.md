---
slug: pose-storage-inventory
status: in-progress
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
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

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
- created: .pose/execution/starts/pose-storage-inventory.json
- created: pose-mcp/internal/pose/storage_git.go
- created: pose-mcp/internal/pose/storage_blocks_unix.go
- created: pose-mcp/internal/pose/storage_blocks_other.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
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

- [x] Fixar o schema de saída e os limites padrão.
- [x] Implementar censo e agregação.
- [x] Cobrir erros parciais, privacidade e leitura sem efeitos.

## 5. Decisions

Recuperável é uma projeção condicionada à política e à cobertura. O inventário sozinho não autoriza ações.

## 6. Validation

### Strategy
Comparar com um censo independente em clone limpo, árvore suja, sem Git e com hardlinks. Interromper uma leitura no meio. Conferir texto e JSON, códigos de saída e igualdade de toda a árvore antes e depois.

### Deterministic checks
Execute `pose lint-spec pose-storage-inventory --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageReadOnlyCLI
- R2 [satisfied] test:TestStorageInventoryCensus
- R3 [satisfied] test:TestStorageBlockedAndSameSizeHeaderEdit
- R4 [satisfied] test:TestStoragePartialAndConfined

## 7. Final Report

### Delivered scope
A CLI de desenvolvimento fornece status e análise paginada, com schema 1. A inspeção distingue bytes locais e versionados e aceita um commit de comparação. No clone de 56df8864e o censo e git ls-tree concordaram em 19.209 arquivos e 1.219.037.814 bytes. Os testes incluem troca por link, interrupção, Git ausente, arquivo ignorado, árvore suja, hardlinks, sigilo e invalidação do cursor. Toda a medição continua protegida. O inventário mostra as classes iniciais e o staging reconhecido. Um mesmo objeto fica protegido uma vez, mesmo quando há hardlinks em classes distintas. A estimativa de recuperação permanece nula até o fecho de referências e a autorização aplicável. Revisão adiada.

O inventário trata specs bloqueadas como trabalho aberto. A segunda passagem confere também a declaração do projeto e os bytes dos cabeçalhos utilizados para determinar as coortes. O teste de regressão altera um status preservando tamanho e data. O censo local de 19.278 arquivos terminou sem lacunas.

### Execution log

2026-12-27 — 970d06450 e 99a22678a. Cinco testes passaram, incluindo CLI, censo sintético, confinamento, proteção e alteração do cabeçalho com o mesmo tamanho. Não repetido o censo opt-in da árvore real.
