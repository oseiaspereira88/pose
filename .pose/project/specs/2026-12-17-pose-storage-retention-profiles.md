---
slug: pose-storage-retention-profiles
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure
priority: 6
components: pose-mcp
task_type: feature
delivers: surface:storage-retention-profiles
surface: standard
---

# Spec: Perfis e relógios de retenção com adoção explícita

## 1. Intent

### Goal
Permitir comparar políticas de retenção e prever seus efeitos sem autorizar expurgo.

### Business value
Idade de arquivo é enganosa após migração. Equipes distintas têm exigências de auditoria diferentes.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não alterar retroativamente o contrato de um run nem ligar expiração via retention_ttl_seconds.

## 2. Requirements

- R1: Expor `pose storage retention` com origem da configuração, versão, garantias, eventos usados, exceções, horizonte e previsão por perfil. Recusar versões e valores desconhecidos.
- R2: Simular Essential com 30 dias de evidência detalhada e 7 de logs, Balanced com 90 e 30, Audit sem expiração automática. Esses números são hipóteses a validar antes de publicar defaults.
- R3: Calcular prazos em UTC a partir do último marco obrigatório de encerramento, consolidação verificada ou liberação de obrigação. Para logs usar término comprovado. Reabertura suspende o relógio. Relógio ausente, futuro ou regressivo bloqueia.
- R4: Dar precedência à proteção mais forte entre compromisso original, retenção explícita, política e consumidores. Vincular alterações a autoridade, revisão, prévia e consentimento registrado. Mudança de perfil não libera material legado.
- R5: Na ausência de adoção manter o comportamento atual. Mostrar a diferença entre tempo mínimo e elegibilidade efetiva, inclusive para conhecimento e relatórios com journal.

## 3. Technical Plan

### Affected areas
Criar esquema versionado por instância. Separar a consulta da autorização de mudança. Novas instalações só recebem um padrão depois do gate de rollout. Configuração local não pode enfraquecer a política compartilhada.

### Artifacts
- modified: pose-mcp/internal/pose/storage_references.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- created: .pose/execution/starts/pose-storage-retention-profiles.json
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/cli.go
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/storage.go
- created: pose-mcp/internal/pose/storage_retention.go
- created: pose-mcp/internal/pose/storage_retention_test.go
- created: pose-mcp/internal/cli/storage_retention.go
- created: pose-mcp/internal/cli/storage_retention_test.go
- modified: pose-mcp/internal/cli/help_catalog.go

### Delivery targets
- surface:storage-retention-profiles module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Especificar precedência e migração de perfis.
- [x] Implementar cálculo em tempo injetado.
- [x] Testar retenção explícita e opção estrita.

## 5. Decisions

A consulta não oferece adoção. Versão 1 aceita apenas proteções adicionais por escopo e leitores declarados na política compartilhada. Não há atualização de perfil local, substituição, expiração, gravação de política ou autorização de expurgo. Uma alteração dessas garantias exigirá decisão, revisão, prévia e consentimento posterior.

A idade abre uma triagem. A decisão depende da garantia aceita e dos leitores em vigor.

## 6. Validation

### Strategy
Usar relógio falso em limites exatos, ano bissexto, migração com mtime novo, reabertura e redução de prazo. Comparar perfis com a mesma história e verificar que a simulação deixa bytes, quota e aprovação intactos.

### Deterministic checks
Execute `pose lint-spec pose-storage-retention-profiles --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageRetentionCLI
- R2 [satisfied] test:TestStorageRetentionClocks
- R3 [satisfied] test:TestStorageRetentionProjectedClockIgnoresMtime
- R4 [satisfied] test:TestStorageRetentionClocks
- R5 [satisfied] test:TestStorageRetentionCLI

## 7. Final Report

### Delivered scope
A CLI de desenvolvimento oferece `pose storage retention` e os filtros opcionais de perfil e escopo. A simulação usa o calendário UTC, distingue trabalho reaberto e relógio desconhecido e verifica o registro de execução e o digest do transcript antes de contar o log. Cada cenário informa quantos marcos mínimos já passaram e o próximo marco observado. Os testes cobrem ano bissexto, limite exato, regressão, evento ausente ou futuro, retenção explícita, troca de configuração e sigilo.

No censo de 18/12/2026 sobre a revisão 8cfef9cc3, com esta spec em andamento, 509 specs tinham pelo menos 30 dias desde o fechamento e 149 tinham pelo menos 90. A cobertura permaneceu parcial. Nenhuma contagem estabelece autorização ou economia de espaço.

### Residual risks
A data de fechamento indica apenas o mínimo hipotético. A garantia anterior continua em vigor. Os futuros produtores de consolidação e liberação de obrigações terão de comprovar os demais eventos antes de usar um prazo efetivo. A prévia mantém zero arquivos elegíveis. Adoção de perfil, mudança de garantias e expiração continuam em aberto.

### Execution log

2026-12-27 — 622f6bfc5. Três testes aprovados para CLI, relógios e independência de mtime. Simulação sem adoção ou expiração.
