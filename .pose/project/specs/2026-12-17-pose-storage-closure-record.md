---
slug: pose-storage-closure-record
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-spec-archive-preserves-reference-history
priority: 12
components: pose-mcp
task_type: feature
delivers: capability:storage-closure-record
surface: standard
---

# Spec: Comprovante consolidado de fechamento de spec

## 1. Intent

### Goal
Emitir um comprovante verificável do julgamento da entrega vinculado à transição de fechamento.

### Business value
O evento de localização do arquivo prova o movimento. A decisão de engenharia precisa preservar o compromisso avaliado e as condições de aprovação.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não assinar retroativamente uma spec antiga, alterar quotas, apagar runs ou aceitar prova resumida como auditoria detalhada.

## 2. Requirements

- R1: Definir spec-closure/v1 com projeto, identidade, revisão, requisitos e emendas, compromissos de implementação, commits, artefatos, validações, política, responsáveis e obrigações pendentes por ID.
- R2: Cobrir todas as rodadas, inclusive rejeições e interrupções, achados, disposições, provas de autoridade, revogações conhecidas, ordem causal e digests. Indicar cobertura incompleta como bloqueio de consolidação.
- R3: Vincular os bytes canônicos e o emissor autorizado ao evento spec-close-record/v1 do journal de arquivo sem recursão de digests. Distinguir a transição de lifecycle do comprovante de engenharia.
- R4: Reservar identidade antes da publicação e retomar sem duplicar fechamento após falha. Diferenciar fechamento concluído com consolidação pendente de falha anterior ao close. Impedir expiração enquanto pendente.
- R5: Para histórico sem comprovante, expor o contrato original e a data de eventual observação. Jamais criar nova aprovação com data antiga.

## 3. Technical Plan

### Affected areas
Projetar o comprovante de fontes verificadas sob a visão do closeout. Vincular primeiro os insumos à transição e depois o comprovante à identidade imutável do evento. Usar assinatura e pin do projeto, sem copiar material privado.

### Artifacts
- created: pose-mcp/internal/pose/storage_closure.go
- created: pose-mcp/internal/pose/storage_closure_test.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/closeout_receipt.go

### Delivery targets
- capability:storage-closure-record module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Fixar esquema canônico e matriz de autoridade.
- [ ] Integrar emissão, pendência e retomada.
- [ ] Testar migração histórica sem fabricação de provas.

## 5. Decisions

Manter as obrigações registradas no instante da decisão. A consulta atual resolve pendências e revogações posteriores sem reescrever o registro.

## 6. Validation

### Strategy
Repetir close com e sem crash e comparar identidades. Suprimir uma rejeição, trocar o emissor e substituir uma obrigação por outra com mesmo texto. Rejeitar todos os casos. Exercitar emenda e spec dividida.

### Deterministic checks
Execute `pose lint-spec pose-storage-closure-record --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
