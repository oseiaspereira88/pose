---
slug: pose-instance-layout-docs-and-scaffold
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-migrator
remediates:
priority: 26
components: pose-mcp
task_type: doc-update
surface: standard
delivers: capability:fresh-install-declares-instance-layout
---

# Spec: Documentação e scaffold do layout novo

## 1. Intent

### Goal

Um `.pose/README.md` ensina os percursos comuns (retomar uma spec, verificar uma revisão, achar a evidência de uma entrega), e o manual, os templates, as skills e o scaffold usam o layout novo.

### Business value

Consumidores fora do motor (manuais, templates, scripts, CI, Action) ensinam caminhos de `.pose/`; sem atualizá-los, o layout novo quebra quem segue a documentação. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

O manual descreve as duas versões durante a transição.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `.pose/README.md` existe no scaffold e descreve cada família e três percursos comuns.
- R2: POSE.md (nas duas línguas), templates e skills não citam caminhos do layout antigo, salvo na seção de transição.
- R3: Uma instalação nova nasce com `layout_version: 2`.
- R4: O gate de documentação acusa caminho de `.pose/` inexistente.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/cli/instance_ref_path.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/governance_write_guard.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/project_file.go
- modified: tests/journeys/install-and-upgrade.sh

### Delivery targets
- capability:fresh-install-declares-instance-layout module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/install.go

## 5. Decisions
- D1: Uma instalação nova declara o layout em `.pose/project.json` antes da primeira escrita sob `.pose/`; cada escrita seguinte cai no lugar do layout pela fronteira de I/O nativa. A declaração do layout 2 segue a mesma trava de prontidão da aplicação do migrador (`layoutV2ReadersReady`): enquanto ela estiver desligada, instalações novas continuam no layout 1.
- D2: A fronteira de I/O leva qualquer grafia ao caminho canônico do layout 2, inclusive um arquivo acrescentado a um diretório já resolvido que o mapa manda para outra família (`indexes/` → `index/`, mas `validation-matrix.json` → `governance/`).
- D3: Classificadores de caminhos vindos do Git (`closeoutProducedPath`, a trava de transferência de autoridade) comparam no vocabulário do layout 1, via `LayoutV1Path`.
- D4: A documentação distribuída (POSE.md, templates, skills) continua citando o layout 1 nesta etapa: as referências resolvem nos dois layouts pela fronteira de I/O e pelos verificadores de link. A troca para o layout 2 (R2) acontece na mesma release que liga a prontidão.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar (R3 atrás da trava; R1, R2 e R4 seguem para pose-instance-layout-switch)
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Instalação nova com um binário de prontidão (`-ldflags -X ...layoutV2ReadinessOverride=ready`) e as jornadas de instalação; teste da fronteira de I/O.

### Requirement trace
- R1 [deferred-integration: o README da instância entra com a virada do layout, spec pose-instance-layout-switch]
- R2 [deferred-integration: a documentação troca de layout junto com a migração do próprio pose-dist, spec pose-instance-layout-switch]
- R3 [satisfied] test:TestLayoutPathLandsEitherSpellingOnTheCanonicalPath
- R4 [deferred-integration: o gate de documentação para caminhos .pose inexistentes entra com a virada, spec pose-instance-layout-switch]

### Execution log
- 2026-12-02: com o binário de prontidão, `pose install` num repositório vazio declara `layout_version: 2`, grava nas famílias certas e passa no `check --strict` e no `doctor`. As jornadas 1 (instalação nova) e 1b (spec de onboarding iniciada, revisada, atestada e fechada, índice, `check --strict` e lint) passam no layout 2; a jornada 2 recebe HTTP 403 da API do GitHub ao listar releases. Corrigidos no caminho: a trava de escrita de governança cria e verifica o diretório da família (`execution/`) e deixava de verificar a pasta de transferências no layout 2 (lia `.pose/transfers` direto); o `doctor` lia caminhos do layout 1 com `os.Stat`; o fechamento classificava os arquivos gerados pelo vocabulário do layout 1 sem normalizar; o script das jornadas procurava as specs só em `.pose/specs`.

## 7. Final Report

### Delivered scope
Uma instalação nova declara o layout antes da primeira escrita sob `.pose/` (layout 2 atrás da trava de prontidão); a fronteira de I/O leva qualquer grafia ao caminho canônico do layout 2; a trava de escrita de governança, o `doctor`, o classificador de arquivos gerados do fechamento e o script das jornadas funcionam no layout 2. O README, a troca da documentação e o gate de caminhos inexistentes seguem com a virada do layout (`pose-instance-layout-switch`).

### Validation
Com o binário de prontidão, as jornadas 1 e 1b (instalação nova; spec de onboarding revisada, atestada e fechada) passam no layout 2; teste da fronteira de I/O.
