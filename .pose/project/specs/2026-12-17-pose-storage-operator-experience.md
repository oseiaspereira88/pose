---
slug: pose-storage-operator-experience
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-historical-verdicts, pose-storage-cleanup-plans, pose-storage-housekeeping, pose-spec-discovery-selects-active-work
priority: 17
components: pose-mcp
task_type: feature
delivers: surface:storage-operator-experience, contract:storage-operator-experience
surface: standard
---

# Spec: Experiência de operação, suporte e diagnóstico

## 1. Intent

### Goal
Permitir que uma pessoa identifique a causa do crescimento, consulte a garantia de uma entrega e execute uma ação segura sem explorar os diretórios internos.

### Business value
Diagnosticar o armazenamento exigiu scripts, leitura do código e inspeção do journal. Um projeto adotante deve conseguir responder às mesmas perguntas pela ferramenta.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não habilitar escrita via MCP sem contrato próprio nem anunciar como disponível um nível de verificação ainda não qualificado.

## 2. Requirements

- R1: Integrar ao doctor alertas com origem, limiar, impacto, razão de proteção e próximo comando. Separar crescimento normal, perda de cobertura, atraso de consolidação, falta de espaço e corrupção.
- R2: Publicar ajuda, exemplos e contratos de status, analyze, retention, verify e cleanup, cobrindo texto, JSON, saída parcial e códigos de erro. Expor pelo MCP consultas paginadas somente leitura, com project_id, revisão e limites.
- R3: Disponibilizar guias em inglês e português, scaffold e docs-site para instalação nova, projeto migrado, CI, operação offline, restauração e recusa. Mostrar o que continua acessível após cada perfil.
- R4: Exercitar os fluxos de revisão imediata e adiada. A lista ativa deve indicar como localizar histórico e pendências sem sugerir que conclusão libera arquivos. Não divulgar nomes privados ou credenciais em diagnósticos.

## 3. Technical Plan

### Affected areas
Compor UX das operações do domínio sem reimplementar elegibilidade no CLI. Usar as mesmas causas tipadas em texto, envelope e MCP. Testar exemplos contra o binário construído e sincronizar a distribuição.

### Artifacts
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/mcpserver/catalog.go
- modified: pose-mcp/internal/mcpserver/server.go
- created: pose-mcp/internal/mcpserver/storage.go
- created: pose-mcp/internal/mcpserver/storage_test.go
- modified: README.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- modified: docs-site/docs/review-and-trust.md
- created: docs-site/docs/storage.md
- modified: docs-site/mkdocs.yml

### Delivery targets
- surface:storage-operator-experience module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go
- contract:storage-operator-experience module:pose-mcp profile:api-contract entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Projetar saídas com exemplos de sucesso, bloqueio e recuperação.
- [ ] Integrar doctor, ajuda, MCP de leitura e manuais.
- [ ] Verificar documentação executável e proteção de dados.

## 5. Decisions

A primeira resposta deve dizer o que ocupa espaço, o que está protegido e qual ação segura é possível.

## 6. Validation

### Strategy
Validar comandos documentados nas duas línguas em instalações limpas e migradas. Rodar pose assess integrate, testes MCP de isolamento e contratos, docs-check e build estrito do site. Comparar as razões exibidas em cada superfície.

### Deterministic checks
Execute `pose lint-spec pose-storage-operator-experience --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
