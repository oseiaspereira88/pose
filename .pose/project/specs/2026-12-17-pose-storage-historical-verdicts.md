---
slug: pose-storage-historical-verdicts
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-closure-record, pose-storage-evidence-portability
priority: 13
components: pose-mcp
task_type: feature
delivers: surface:storage-historical-verdicts
surface: standard
---

# Spec: Garantias explícitas na verificação histórica

## 1. Intent

### Goal
Permitir verificar a decisão preservada e informar separadamente se a auditoria detalhada e a reprodução ainda são possíveis.

### Business value
Um usuário precisa saber exatamente o que uma resposta verde comprova.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não enfraquecer o significado de verify, history-check, closeout-check ou de um consumidor legado por fallback silencioso.

## 2. Requirements

- R1: Oferecer `pose storage verify` por identidade ou inventário, com garantia solicitada, alcançada e lacunas em texto e JSON. Distinguir decisão autenticada, auditoria dos bytes e reprodução do ambiente.
- R2: Verificar vínculos, assinaturas, pin e revogação, ordem, projeto, política histórica, rejeições e substituições. Invalidar a garantia correspondente diante de desvio, conflito ou reabertura.
- R3: Exigir dados originais recuperáveis para auditoria e ambiente qualificado para reprodução. Falta de material obrigatório, prova inválida ou disponibilidade desconhecida falha explicitamente.
- R4: Manter leitores sem negociação no contrato anterior. Só leitores qualificados podem consumir um comprovante como decisão histórica. Não usá-lo para aprovar uma nova mudança ou executar um fechamento novo.
- R5: Resolver pendências atuais e comprovar que podem continuar abertas apesar de uma decisão histórica válida.

## 3. Technical Plan

### Affected areas
Compartilhar avaliador tipado entre CLI e domínio. Separar estado do material, autoridade atual e resultado no momento do fechamento. Tornar visíveis as razões sem divulgar conteúdo privado.

### Artifacts
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/storage.go
- created: pose-mcp/internal/pose/storage_verification.go
- created: pose-mcp/internal/pose/storage_verification_test.go
- created: pose-mcp/internal/cli/storage_verify.go
- created: pose-mcp/internal/cli/storage_verify_test.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/help_catalog.go

### Delivery targets
- surface:storage-historical-verdicts module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Construir tabela de garantias e erros.
- [ ] Implementar verificação independente por nível.
- [ ] Exercitar transições, revogação e leitores antigos.

- [ ] Registrar o check `storage-verification-levels` na matriz e produzir resultado estruturado com proveniência da revisão candidata.

## 5. Decisions

Autenticidade da declaração e disponibilidade de todos os insumos são observações independentes.

## 6. Validation

### Strategy
Cruzar os três níveis com originais íntegros, pacote disponível, serviço offline, objeto ausente, decisão adulterada e emissor revogado. Comparar com as saídas legadas em projeto sem adoção.

### Deterministic checks
Execute `pose lint-spec pose-storage-historical-verdicts --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
