---
slug: pose-storage-reference-closure
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-inventory, pose-spec-catalogue-indexed-by-identity
priority: 5
components: pose-mcp
task_type: feature
delivers: capability:storage-reference-closure
surface: standard
---

# Spec: Referências transitivas e retenção por obrigação

## 1. Intent

### Goal
Explicar os motivos que impedem remover cada objeto, inclusive dependências indiretas entre projetos.

### Business value
Foram observados 853 follow-ups abertos em 215 specs done. Há duas perdas de cobertura mesmo com saída zero.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não interpretar uma coincidência textual como autoridade nem uma busca vazia como autorização.

## 2. Requirements

- R1: Partir das raízes canônicas e seguir identidades, revisões, digests e realocações em specs e emendas, ADRs, ações, follow-ups, triagens, transferências, milestones, roadmaps, releases, selos, políticas, índices e leitores externos declarados.
- R2: Distinguir referência que exige bytes, dependência histórica de identidade, cópia derivada, menção incidental e retenção explícita. Explicar uma cadeia reproduzível de cada impedimento e preservar todas as razões relevantes.
- R3: Diante de produtor opaco, ciclo não resolvido, projeto inacessível, resultado truncado, binding divergente ou cobertura incompleta, bloquear a remoção no alcance afetado. Se não houver como limitar o alcance, bloquear a operação inteira.
- R4: Produzir uma visão assinável por digest com revisão, política, fontes, autoridade, versão e perdas. Revalidar mudanças concorrentes antes de qualquer mutação. Contabilizar recursos compartilhados uma vez.

## 3. Technical Plan

### Affected areas
Usar catálogo completo, resolutor histórico, inventário de consumidores e resolver de autoridade. Separar raízes ativas de compromissos imutáveis. Uma referência via journal pode continuar exigindo o destino mesmo depois da expiração.

### Artifacts
- created: .pose/execution/starts/pose-storage-reference-closure.json
- created: pose-mcp/internal/pose/storage_references.go
- created: pose-mcp/internal/pose/storage_reference_sources.go
- created: pose-mcp/internal/pose/storage_references_test.go
- modified: pose-mcp/internal/pose/storage_inventory.go
- modified: pose-mcp/internal/pose/amendments.go
- modified: .pose/governance/validation-matrix.json

### Delivery targets
- capability:storage-reference-closure module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Enumerar leitores e raízes por classe.
- [x] Implementar fecho limitado e razões.
- [x] Verificar perdas por fonte e escopo com duas instâncias.

## 5. Decisions

Cobertura é um dado do domínio. O código de saída do produtor não basta para afirmá-la.

## 6. Validation

### Strategy
Combinar um filho compartilhado, escopo terminal, release pendente, projeto remoto indisponível e follow-up inválido. Demonstrar que remover a última referência muda o digest e que o plano antigo passa a ser recusado.

### Deterministic checks
Execute `pose lint-spec pose-storage-reference-closure --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageReferencesExplainAndRevalidate
- R2 [satisfied] test:TestStorageReferencesExplainAndRevalidate
- R3 [satisfied] test:TestStorageReferencesLossesBlock
- R4 [satisfied] test:TestStorageReferencesRemoteAuthority

## 7. Final Report

### Delivered scope
A captura storage-references/v1 observa a árvore de origem duas vezes e inclui revisão, projeto, política, hashes das entradas públicas, resoluções federadas e perdas. A análise consulta catálogo e follow-ups completos e liga dependências, remediações, milestones, ações, transferências, provas seladas, índices, releases, emendas, realocações e declarações de proteção. Uma menção em prosa não cria dependência. A chave de contagem física é a mesma do inventário.

Cada causa conserva uma cadeia curta e determinística. As razões repetidas de uma mesma origem e classe são contadas juntas. Os testes incluem hardlink, obrigação em trabalho encerrado, ciclo, alteração de conteúdo, identidade remota indisponível e modificação no projeto remoto. A consulta pública pertence à spec de perfis.

### Residual risks
O diagnóstico é conservador. Uma lacuna impede certificar a leitura para remoção, inclusive quando há vínculos de outros projetos sem root autorizado. O digest permite rejeitar uma observação antiga. Nenhum caminho de mutação é habilitado. A qualificação de um expurgo futuro continua exigindo a prova do contrato original e verificação de todas as localizações e consumidores no momento da operação.

### Execution log

2026-12-27 — 8cfef9cc3. Três testes de cadeias de referência, revalidação, perdas e autoridade remota passaram. Nenhuma autorização de remoção.
