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
- created: pose-mcp/internal/core/canonical.go
- created: pose-mcp/internal/federation/acceptance_walk.go
- created: pose-mcp/internal/federation/acceptance_walk_test.go
- created: pose-mcp/internal/federation/isolate_main_test.go
- created: pose-mcp/internal/federation/reach_test.go
- created: pose-mcp/internal/federation/source_proof.go
- created: pose-mcp/internal/federation/transfer_plan.go
- created: pose-mcp/internal/federation/transfer_ports.go
- created: pose-mcp/internal/federation/transfer_records.go
- created: pose-mcp/internal/federation/transfer_run.go
- created: pose-mcp/internal/pose/federated_source_untouched_test.go
- created: .pose/project/changelogs/unreleased/pose-federation-package.md
- created: pose-mcp/internal/pose/spec_transfer_layout_test.go
- modified: pose-mcp/internal/core/README.md
- modified: pose-mcp/internal/core/files.go
- modified: pose-mcp/internal/core/identity.go
- modified: pose-mcp/internal/pose/aggregate_operations.go
- modified: pose-mcp/internal/pose/artifact_ref_test.go
- modified: pose-mcp/internal/pose/closeout_review_policy_test.go
- modified: pose-mcp/internal/pose/evidence_gate_test.go
- modified: pose-mcp/internal/pose/federated_acceptance_test.go
- modified: pose-mcp/internal/pose/federated_source_proof_memo_test.go
- modified: pose-mcp/internal/pose/legacy_inventory.go
- modified: pose-mcp/internal/pose/milestone_review_proportional_test.go
- modified: pose-mcp/internal/pose/operation_context_test.go
- modified: pose-mcp/internal/pose/release_lifecycle.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_transfer_reconcile_test.go
- modified: pose-mcp/internal/pose/spec_transfer_test.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- modified: pose-mcp/internal/release/model.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json

### Delivery targets
- capability:federation-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 compara resolução do grafo, manifesto de aceitação e transferência em fixtures. R2 segue as chamadas de toda função que abre outro projeto, compara a origem antes e depois da prova e testa conflitos e bloqueios. R3 executa a guarda de imports.

### Execution log

- self-review: at=2027-01-01T16:07:27Z session=same passes=2 findings=4 fixed=4 stop=clean

2027-01-01 · R1 concluído. O pacote planeja, aplica e retoma a transferência, lê
e grava seus registros, percorre as dependências de outro projeto e julga a prova
da origem. Em `internal/pose` ficou o que abre projetos, lê a revisão e consulta
as políticas. Comparação com o motor de d944fbd37, com saída, código e arquivos iguais:
468 casos de aceitação na CLI e no MCP (origem pronta, suja, sem bundle, sem
atestado, política ausente, desligada ou inválida, ciclo, posse em conflito) e 24
cenários de transferência nos layouts 1 e 2. Da aceitação só foi mascarado o
id da leitura, que já muda entre duas execuções do mesmo motor.

2027-01-01 · R2 concluído. TestForeignProjectWrites resolve tipos e segue métodos,
funções passadas como valor e auxiliares a partir de toda função que abre outro
projeto em pose, cli e mcpserver. A prova da origem usa o leitor de fechamento da
própria origem, que divide tipos com os escritores. Ali a análise para, e
TestFederatedAcceptanceLeavesTheSourceUntouched compara a origem byte a byte, com
uma execução delegada morta que uma leitura local registraria como parada.

2027-01-01 · A comparação encontrou dois defeitos anteriores na transferência, já
corrigidos em commit separado e cobertos por teste. No layout 2, `spec-transfer
apply` falhava sempre com `path-escape`. Em qualquer layout, retomar depois de
criar o destino falhava com `destination-identity-conflict`.

### Decision D1
- Basis: R2
- A trava compartilhada com start e close e o diário de ações continuam com seus donos. O pacote decide quando agir e os chama por portas; mover os dois para cá duplicaria os escritores. O teste nomeia esses dois efeitos e recusa qualquer outro.

### Decision D2
- Basis: R1
- Um redirecionamento guardado num diretório que não corresponde à própria operação agora é recusado na leitura do registro. Antes, a recusa vinha do resolvedor, com o mesmo estado `transfer-state-invalid`.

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

- R1 [satisfied] test:TestAcceptanceProvesOnlyATrustedSource test:TestSourceProofNeedsCoveredTargets test:TestOwnershipConflicts test:TestSpecTransferAppliesInEveryLayout test:TestArtifactGraphSharedDAGChecksLongestPath test:TestTransferLockRollback test:TestGovernanceProofRejectsPartialInputs
- R2 [satisfied] test:TestForeignProjectWrites test:TestFederatedAcceptanceLeavesTheSourceUntouched test:TestFederationAdapterWrites test:TestFederationAdapterIndirectWrites test:TestFederationHelperWrites test:TestIndirectTransferCallback
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Aceitação federada, resolução de xref e transferência moram em `internal/federation`; `internal/pose` abre projetos e fornece leituras. Fechamento e revisão separada ficam para o lote.
