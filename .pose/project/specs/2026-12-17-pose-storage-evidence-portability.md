---
slug: pose-storage-evidence-portability
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-governance-ledgers-indexed-by-scope
priority: 10
components: pose-mcp
task_type: feature
delivers: capability:storage-evidence-portability
surface: standard
---

# Spec: Acesso portátil a evidências e operação offline

## 1. Intent

### Goal
Resolver bytes por identidade e digest com um provedor local completo e uma interface opcional de armazenamento compartilhado.

### Business value
Uma prova precisa sobreviver a máquinas diferentes, CI e perda de cache sem impor serviço externo à adoção open source.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não introduzir dependência obrigatória de nuvem, credenciais versionadas ou ativação remota automática.

## 2. Requirements

- R1: Especificar leitura limitada, publicação imutável, verificação, exportação e restauração por identidade, tamanho e digest. O provedor local deve funcionar sem rede em clone autossuficiente.
- R2: Oferecer transporte compartilhado opcional com autorização por projeto, verificação de integridade no destino, limites e revalidação de disponibilidade. Não seguir URLs não autorizadas contidas nos objetos.
- R3: Distinguir ausência, indisponibilidade, acesso negado, esquema incompatível e corrupção. Nunca converter falha em aprovação, inventário vazio ou perda de obrigação.
- R4: Exportar um conjunto fechado portável com inventário e digests. Impedir inclusão de sessões, chaves, caminhos externos e conteúdo privado sem autorização. Exigir restauração independente antes de trocar a fonte.

## 3. Technical Plan

### Affected areas
Colocar a interface sob os leitores do domínio, antes da decodificação. Resolver registros soltos pela ordem atual de realocação. Qualificar um segundo provedor de diretório compartilhado, sem credenciais no repositório.

### Artifacts
- created: pose-mcp/internal/pose/storage_provider.go
- created: pose-mcp/internal/pose/storage_provider_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/relocation_journal.go

### Delivery targets
- capability:storage-evidence-portability module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Definir o contrato e erros públicos.
- [ ] Conectar leitor local e transporte opcional.
- [ ] Restaurar um escopo em um segundo checkout.

## 5. Decisions

Um cache perdido deve ser recuperável. A única cópia de uma prova nunca é classificada como cache.

## 6. Validation

### Strategy
Rodar a mesma suíte em armazenamento local e diretório compartilhado. Testar offline, exportação para máquina limpa, acesso cruzado, resposta truncada, objeto hostil e sumiço do fornecedor durante leitura.

### Deterministic checks
Execute `pose lint-spec pose-storage-evidence-portability --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
