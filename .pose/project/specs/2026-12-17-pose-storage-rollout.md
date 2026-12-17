---
slug: pose-storage-rollout
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-operator-experience, pose-storage-pack-adoption, pose-storage-index-publication-cost, pose-storage-evidence-expiry
priority: 18
components: pose-mcp
task_type: feature
delivers: surface:storage-rollout
surface: standard
---

# Spec: Qualificação de adoção, migração e reversão

## 1. Intent

### Goal
Entregar a matriz de adoção e os mecanismos para entrar, pausar ou voltar de cada capacidade de armazenamento de forma independente.

### Business value
Uma instalação pode alternar CLI, processos MCP residentes, hooks e versões de CI. O êxito do operador local não qualifica todo o ecossistema.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não amarrar a entrega à v8, publicar release, alterar outro projeto ou autorizar apagar provas como consequência de update.

## 2. Requirements

- R1: Separar flags de observação, cache, arquivo físico, pacote, substituição, comprovante e expiração. Projetos legados mantêm o contrato original. Instalação nova só adota defaults qualificados e documentados.
- R2: Inventariar CLI, MCP, worktrees, CI, hooks, consumidores externos e pins. Bloquear mudança de formato diante de leitor ou escritor incompatível. Demonstrar atualização escalonada, interrupção, rollback e recuperação offline.
- R3: Executar as quatro escalas com relatório comparativo assinado pela revisão responsável. Exigir orçamentos aprovados, zero alteração indevida de veredito ou obrigação, zero vazamento privado e restauração exata do material exigido.
- R4: Fazer a prévia indicar espaço temporário, revisão, consentimentos, itens recusados e última etapa reversível. Exigir reapreciação do plano após mudança de contexto, sem aplicar uma migração a partir de uma mera atualização.
- R5: Publicar a matriz de funcionalidades permitidas por perfil. Se a prova de expiração não foi aprovada, demonstrar sua indisponibilidade. Mesmo com decisão favorável exigir autorização própria para o primeiro uso real.

- R6: Impedir que a mudança de perfil, o upgrade ou a expiração de um prazo ligue o executor de expurgo probatório. Quando disponível, exigir ativação explícita por projeto, política e geração e ensaio em cópia antes do primeiro plano real.

## 3. Technical Plan

### Affected areas
Usar o mecanismo de adoção vigente, o instalador e o update. Separar ensaios em cópias de mudanças nas instâncias reais. Entregar um procedimento verificável de rollback com restauração dos originais antes de voltar a um leitor antigo.

### Artifacts
- modified: .pose/governance/validation-matrix.json
- created: pose-mcp/internal/pose/storage_adoption.go
- created: pose-mcp/internal/pose/storage_adoption_test.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/cli/maintenance.go
- created: scripts/qualify_pose_storage.py
- created: docs-site/docs/storage-migration.md
- modified: docs-site/mkdocs.yml

### Delivery targets
- surface:storage-rollout module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Montar matriz e qualificar leitores.
- [ ] Medir escala e executar recuperação em cópias.
- [ ] Publicar runbook, limites e decisão por capacidade.

- [ ] Registrar o check `storage-adoption-matrix` na matriz e produzir resultado estruturado com proveniência da revisão candidata.

## 5. Decisions

A adoção é independente da versão de lançamento. Uma opção pode ficar desativada sem impedir a operação das demais.

## 6. Validation

### Strategy
Cruzar instalação limpa, layout 1 suportado, layout 2 com leitores mistos, clone sem cache, projeto federado, CI e worktrees. Simular crash, rollback e troca de versão durante apply. Comparar histórico, autoridade, artefatos e release antes e depois.

### Deterministic checks
Execute `pose lint-spec pose-storage-rollout --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
