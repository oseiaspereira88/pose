---
slug: pose-review-matrix-after-layout-migration
status: in-progress
created_at: 2026-12-18
completed_at:
supersedes:
depends_on: pose-instance-path-resolver, pose-instance-relocation-journal
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: governance:review-matrix-after-layout-migration
---

# Spec: A revisão identifica a matriz editada depois da migração

## 1. Intent

### Goal
Preparar a revisão de uma edição da matriz no layout 2 com o caminho que o Git observou. Preservar a prova exigida para leituras históricas.

### Business value
Na revisão 7651cc848, `pose review bundle spec:pose-spec-catalogue-indexed-by-identity --explain` recusa a matriz. O grafo converteu o caminho para o vocabulário do layout 1 e a revisão o interpretou como uma referência ao conteúdo migrado. O journal confere com os bytes de 0043f62a6. A primeira edição posterior ocorreu em d97a72829.

### Constraints
Seguir o resolvedor existente e o contexto de knowledge:pose-instance-layout-and-migration. Sem alterar os formatos, o journal, as matrizes dos projetos ou a validade de provas seladas. Respeitar o limite de commits da atribuição e a captura governada das leituras Git.

### Non-goals
Não promover um arquivo apenas porque existe no destino. Não mudar a resolução de históricos, os perfis de retenção ou a seleção de specs.

## 2. Requirements

- R1: No layout 2, uma modificação atribuída somente à matriz física atual deve entrar no sujeito com esse caminho, digest, classe de governança, atribuição de blobs e detecção de alterações de validação.
- R2: Um caminho legado, uma alteração mista ou uma atribuição insuficiente não autoriza trocar a referência histórica. O leitor histórico deve continuar recusando divergência de digest.
- R3: Recusar destino inseguro, conflito de realocação, divergência da origem registrada e alterações locais. Preservar layout 1, grafo publicado e demais caminhos.

## 3. Technical Plan

### Affected areas
Selecionar a identidade da matriz antes de deduplicar as entradas de revisão. Conferir os caminhos físicos somente nos commits atribuídos. A classificação e os detectores usam o vocabulário lógico. O Git, o status e as provas de conteúdo usam o caminho físico.

### Artifacts
- created: .pose/execution/starts/pose-review-matrix-after-layout-migration.json
- created: pose-mcp/internal/pose/review_matrix_test.go
- created: pose-mcp/internal/pose/review_matrix.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/design_delta.go
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md

### Delivery targets
- governance:review-matrix-after-layout-migration module:pose-mcp profile:backend-go entrypoint:pose-mcp/cmd/pose/main.go

### Technical risks
Uma prova de nome mal delimitada pode aceitar uma edição de outro autor no intervalo de commits. Consultar os commits atribuídos sem percorrer seus ancestrais. Reverter a correção restaura a recusa conservadora anterior.

## 4. Tasks

- [x] Reproduzir o bloqueio real e localizar a normalização do grafo.
- [x] Cobrir os casos positivos e negativos e corrigir o leitor.
- [x] Verificar a matriz, o sujeito real e o controle histórico.
- [ ] Obter revisão independente e encerrar pelo gate.

## 5. Decisions

A alteração é local à preparação da revisão. O contrato de realocação existente continua vinculando cada referência histórica ao digest de origem.

## 6. Validation

### Strategy
Reproduzir em um Git temporário com origem, migração e edição em commits separados. Comparar a preparação da revisão do catálogo e o acesso direto à referência antiga. Exercitar alterações alheias, histórico misto, conflito e sujeira local.

### Deterministic checks
Executar `pose lint-spec pose-review-matrix-after-layout-migration --strict --ready-check`, `pose validate --strict --module pose-mcp`, `pose artifact-check --spec pose-review-matrix-after-layout-migration --strict` e `pose check --strict`.

### Requirement trace

- R1 [satisfied] test:TestReviewMatrixAfterLayoutMigration
- R2 [satisfied] test:TestReviewMatrixAfterLayoutMigration
- R3 [satisfied] test:TestReviewMatrixAfterLayoutMigration

## 7. Final Report

### Residual risks
O preparo continua dependente de evidência de validação atribuída ao escopo. A correção de caminho não atesta a revisão.

### Delivered scope
O teste de regressão reproduziu a referência errada e a perda da atribuição de blobs. Após o ajuste, o sujeito da revisão do catálogo contém a matriz física com o digest do arquivo atual. O teste verifica o checkout do sujeito, a distinção entre edição e adição de um check, a recusa de uma edição escondida do status, um link externo de conteúdo idêntico, conflito e origem inválida. O leitor histórico continua recusando os bytes divergentes. Para edições mistas e sem prova de origem, aplica-se a resolução histórica. Consulte a decisão de layout e a spec pose-instance-relocation-journal.

### Execution log

- A implementação de 107aae858 já integrava a base. Na rodada local 05, o teste passou a conferir os dois blobs exatos do segmento e observadores sem commits, acima do orçamento conjunto ou com renomeação.
- A prévia local do catálogo com `pose review bundle spec:pose-spec-catalogue-indexed-by-identity --explain --json` incluiu `.pose/governance/validation-matrix.json` como governança, com o digest físico e o intervalo de blobs de 90d6acba a 6e1778cd. O grafo e a matriz permaneceram intactos. A prévia apontou falta de evidência de validação estruturada atribuída ao catálogo. Sem selo, revisão independente ou fechamento.
