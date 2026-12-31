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
- modified: pose-mcp/internal/cli/index_reuse_bypass_round28_test.go
- modified: pose-mcp/internal/cli/patch_inputs.go

- created: pose-mcp/internal/index/descriptor.go
- created: pose-mcp/internal/index/disk_test.go
- created: pose-mcp/internal/index/material.go
- created: pose-mcp/internal/index/publisher.go
- created: pose-mcp/internal/index/reader.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/index_commit.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/index_generation_test.go
- modified: pose-mcp/internal/pose/storage_index_cost_test.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- created: pose-mcp/internal/index/projects.go
- created: pose-mcp/internal/index/projects_test.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- created: pose-mcp/internal/index/generation.go
- created: pose-mcp/internal/index/generation_test.go
- modified: pose-mcp/internal/cli/index_generation_build_test.go
- created: pose-mcp/internal/index/graph.go
- created: pose-mcp/internal/index/graph_test.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- created: pose-mcp/internal/delivery/README.md
- created: pose-mcp/internal/index/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md
- created: .pose/execution/starts/pose-delivery-and-index-leave-the-cli.json
- created: pose-mcp/internal/delivery/graph.go
- created: pose-mcp/internal/delivery/changes.go
- created: pose-mcp/internal/delivery/changes_test.go
- created: pose-mcp/internal/index/modules.go
- created: pose-mcp/internal/index/modules_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/pose/module_discovery.go
- modified: pose-mcp/internal/pose/delivery_integrity.go

### Delivery targets
- capability:delivery-and-index-leave-the-cli module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 transfere parsing de mudanças, projeção de grafo e construção do mapa de módulos. R2 verifica a rota tipada atual e o registro em processo. R3 compara a saída com a versão anterior em cópias temporárias isoladas. R4 executa o teste de direção de imports.

### Execution log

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

- R1 [deferred-integration: restam adaptadores de descoberta e autorização da entrega] test:TestCollectorOnePass test:TestPublisherRechecksBeforeCommit test:TestDeliveryChangeFraming test:TestIndexSpecGraph
- R2 [satisfied] test:TestDeliveryIntegrityToolReadsProjectScopedGraphAndReversePath
- R3 [deferred-integration: geração recusada na base no Harne8] test:TestIndexGenerationRetriesOutputAndBindingsAsOneReadView
- R4 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
