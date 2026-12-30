---
slug: pose-federation-package
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-specs-and-roadmaps-package
remediates:
priority: 34
components: pose-mcp
task_type: refactor
delivers: capability:federation-package
surface: standard
---

# Spec: Pacote de federação entre projetos

## 1. Intent

### Goal

Projetos, xref, aceitação federada e transferência de specs formam um pacote próprio.

### Business value

Federação toca autoridade entre projetos; isolá-la torna a fronteira de autorização revisável num lugar só. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Aceitação federada, resolução de xref e transferência moram no pacote.
- R2: Nenhuma escrita em outro projeto ocorre fora do pacote, verificado por teste.
- R3: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/instance_io.go
- modified: pose-mcp/internal/pose/instance_io_linux.go
- modified: pose-mcp/internal/pose/instance_io_other.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/settings_test.go
- created: pose-mcp/internal/federation/revision.go
- created: pose-mcp/internal/federation/revision_test.go
- created: pose-mcp/internal/federation/helpers_test.go
- created: pose-mcp/internal/federation/coordination_test.go
- created: pose-mcp/internal/federation/inputs.go
- created: pose-mcp/internal/federation/locks.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- created: pose-mcp/internal/federation/references.go
- created: .pose/execution/starts/pose-federation-package.json
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/spec_transfer_locks.go
- created: pose-mcp/internal/federation/graph.go
- created: pose-mcp/internal/federation/acceptance.go
- created: pose-mcp/internal/federation/transfer.go
- created: pose-mcp/internal/federation/federation_test.go
- created: pose-mcp/internal/federation/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md

### Delivery targets
- capability:federation-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 compara resolução do grafo, manifesto de aceitação e transferência em fixtures. R2 verifica por AST as escritas de transferência e testa conflitos e bloqueios. R3 executa a guarda de imports.

### Execution log

2026-12-30 · Continuidade 14. O percurso de leitura não recebe criação, bloqueio ou publicação. A análise distingue a abertura confinada com flags somente de leitura e rejeita permissões de escrita. Evidências e limites em knowledge:pose-continuation-14.

2026-12-28 · Continuidade 13. RequiresPrimaryRevision identifica vínculos locais e aninhados com acesso injetado às raízes e caminhos. TestRevisionScope cobre caminhos irmãos, raiz indisponível e resolução incerta. Passaram três rodadas de federation com race e o recorte de índices de pose. Qualificação entre repositórios continua pendente. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. TestFederationHelperWrites acompanha referências a funções locais entre arquivos, inclusive callbacks recursivos. Mantém limites de ocorrências para travas compartilhadas e abertura somente de leitura. Passou com -race. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12. GovernanceSource verifica arquivos e objetos Git antes de devolver a prova. LockRoots e LockSpecs ordenam as aquisições e desfazem o lote em caso de falha. TestTransferLockRollback e TestGovernanceProofRejectsPartialInputs passaram sob race. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. A projeção federada do índice copia as dependências antes de retirar revisões locais e recalcular o digest. As consultas de autoridade permanecem no adaptador. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. Qualificação e comparação de referências de transferência
passam pela capacidade de federação. Cinco referências a métodos de escrita
escapavam da análise AST. A regra ampliada cobre seletores e valores de
método nos adaptadores examinados. Ainda falta análise transitiva de chamadas.
Comparação com fb0f18c7c em dois projetos Git isolados. Preview válido
retornou 0 com identidade, digest e plano idênticos. Projeto indisponível
retornou 1 com o mesmo erro. Ambas as árvores permaneceram limpas.

A travessia de xrefs recebe o resolvedor autorizado e mantém alturas de
sufixos no DAG, ciclos, limites por projeto e auditoria de estouro. Finalize
ordena dependências e fixa bloqueios, prontidão e digest. Arquivos de
transferência, diretórios e abertura do lock passam pelo pacote. O teste AST
vigia escritas diretas via os nos adaptadores conhecidos, inclusive aliases.
Ele não demonstra ausência de efeitos indiretos em outras capacidades. O Store
ainda autoriza os projetos, lê as provas e coordena as fases da transferência.

### Requirement trace

- R1 [deferred-integration: faltam recuperação da transferência e projeção de dependências] test:TestArtifactGraphSharedDAGChecksLongestPath test:TestTransferLockRollback test:TestGovernanceProofRejectsPartialInputs
- R2 [deferred-integration: falta cobrir efeitos indiretos e outros adaptadores] test:TestFederationAdapterWrites test:TestFederationAdapterIndirectWrites test:TestFederationHelperWrites test:TestIndirectTransferCallback
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
