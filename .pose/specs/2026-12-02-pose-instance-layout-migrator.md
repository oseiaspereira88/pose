---
slug: pose-instance-layout-migrator
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 16
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-layout-migrator
---

# Spec: Migrador do layout da instância

## 1. Intent

### Goal

Um migrador aplica o mapa da ADR de layout com plano versionado, prévia, aplicação, retomada após interrupção e uso pelo `pose update`.

### Business value

Sem migrador, o novo layout só vale para instalações novas, e as instâncias existentes (pose-dist, Harne8) continuam pagando o custo do layout atual.

### Constraints

Reaproveita os contratos de publicação, coordenação de escritores e journal do POSE e o inventário do `pose migrate v7 --dry-run`. Mover não reescreve bytes de registros selados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose migrate layout --dry-run` lista cada movimento com origem, destino, digest e conflitos; `--apply` exige o digest da prévia e recusa insumos que mudaram.
- R2: Uma interrupção deixa um estado retomável e idempotente; a nova versão de layout só é publicada depois de verificado o estado migrado.
- R3: O `pose update` invoca o migrador quando o plano é inequívoco e para com instruções quando não é.
- R4: A verificação histórica de evidências anteriores à migração continua verde, provado em cópias do pose-dist e do Harne8.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/layout_migration.go
- created: pose-mcp/internal/pose/layout_migration_test.go
- modified: POSE.md
- modified: docs-site/docs/cli.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/update_layout.go
- created: pose-mcp/internal/cli/update_layout_test.go
- modified: pose-mcp/internal/cli/maintenance.go

### Delivery targets
- capability:instance-layout-migrator module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/migrate_dryrun.go

## 5. Decisions
- D1: Cada movimento é um rename de pasta ou arquivo de `.pose/`; o journal ganha entradas de diretório, cujos registros se verificam pelos próprios digests, e o journal se move primeiro, para todo movimento seguinte ser gravado no seu destino.
- D2: O `--apply` recusa enquanto restarem leitores fora do resolvedor (a trava de literais de `pose-instance-path-resolver`): uma instância migrada antes disso quebraria esses leitores. A prévia funciona desde já.
- D3: Um item que o mapa não conhece é recusado, não movido; `review-private` fica assim até `pose-review-private-placement` decidir seu destino.
- D4: A integração com o `pose update` (R3) e a migração das cópias do pose-dist e do Harne8 (R4) esperam a trava chegar a zero.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar prévia, aplicação e retomada
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes da prévia, das recusas (leitores não prontos, plano diferente, item desconhecido) e da retomada após interrupção, com a resolução de um caminho selado pelo journal; a prévia no pose-dist.

### Requirement trace
- R1 [satisfied] test:TestLayoutMigrationPreviewAndRefusals
- R2 [satisfied] test:TestLayoutMigrationResumesAndResolvesSealedPaths
- R3 [satisfied] test:TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous
- R4 [deferred-integration: a migração das cópias do pose-dist e do Harne8 espera a trava de literais (D4)]

### Execution log
- 2026-12-02 (R3): o `pose update` aplica a migração quando o motor grava um layout mais novo que o da instância (trava de prontidão ligada), o plano não tem entradas desconhecidas nem conflitos e `.pose/` não tem mudanças não commitadas; antes de entregar o maquinário, para que os arquivos distribuídos caiam no lugar do novo layout. Fora disso, para com o comando que resolve; um `--dry-run` só relata o plano. O teste compila o binário atual e o de prontidão, instala no layout 1, prova a prévia, a recusa com `.pose/` suja, a migração e o `check --strict` depois.
- 2026-12-02 (prontidão): numa cópia migrada do pose-dist, `pose index`, `check --strict` (mesmos 77 avisos do layout 1), `specs`, `followups`, `review-plan`, `lint-spec`, `artifact-check`, `roadmap-check`, `settings`, `doctor` e `state` dão o mesmo resultado que no layout 1; `review bundle` e `surface-check` recusam pelos mesmos motivos nos dois layouts (evidência de validação não atribuída, adiamento de gates). Ajustes: o histórico de gerações fica em `index/generations/` (a alternativa da ADR, porque nenhum leitor fixado foi confirmado dispensável) e a aplicação remove os diretórios que o plano esvaziou (`indexes/`). A leitura de prontidão continua desligada até rodar revisão, fechamento e `validate` numa instância migrada.
- 2026-12-02: a prévia no pose-dist dá 48 movimentos e recusa `review-private` (decisão pendente); `cache` fica onde está. A suíte, rodada enquanto o migrador estava pela metade, pegou a trava de literais (o migrador soletra caminhos do layout 1 por definição e saiu da trava) e a classe de `.pose/migrations/`. A revisão e o fechamento aguardam o lote.
- 2026-12-02 (prontidão): migração de uma cópia do pose-dist com um binário de prontidão (`-ldflags -X ...layoutV2ReadinessOverride=ready`). Primeira tentativa: o mapa mandava `knowledge/` para dentro de si mesma; corrigido (a família `knowledge/` é a própria pasta). Depois: o índice falhava porque entrypoints e o `task-map.json` citam caminhos do layout 1; corrigido com `ResolveInstanceRef`. Depois: 3.327 erros no `check --strict`, quase todos declarações de artefato que não casavam com os caminhos rastreados; o grafo de entrega passou a trabalhar no vocabulário do layout 1 (`LayoutV1Path` nos caminhos rastreados e observados). Restam 1.368: evidência de validação não encontrada (495), revisões que parecem vencidas porque o sujeito inclui caminhos (492) e manifestos de release com caminhos antigos (~160).

## 7. Final Report

### Delivered scope
`pose migrate layout` com prévia, aplicação guardada e retomada, e o journal com entradas de diretório.

### Files and modules changed
`pose-mcp/internal` (migrador, journal, CLI, ajuda, classificação), o manual e a referência da CLI.

### Validation executed
Testes do migrador e a prévia no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
O `--apply` está guardado até a trava de literais zerar.

### Follow-ups
