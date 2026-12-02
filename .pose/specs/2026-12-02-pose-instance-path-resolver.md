---
slug: pose-instance-path-resolver
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision, pose-instance-relocation-journal
remediates:
priority: 24
components: pose-mcp
task_type: refactor
surface: standard
delivers: capability:instance-path-resolver
---

# Spec: Resolvedor de caminhos por família e versão de layout

## 1. Intent

### Goal

Todo leitor e escritor do motor obtém caminhos de `.pose/` por um resolvedor por família (`project`, `governance`, `execution`, `evidence`, `delivery`, `knowledge`, `cache`) que lê a `layout_version` em `.pose/project.json`.

### Business value

Hoje os caminhos de `.pose/` estão espalhados como literais pelo motor; migrar o layout sem um ponto único exigiria tocar cada leitor duas vezes. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nesta spec o resolvedor devolve os caminhos atuais para a versão 1; a versão 2 é a do layout novo. Um motor que não conhece a versão para com instrução clara.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Os caminhos sob `.pose/` passam pelo resolvedor (`InstanceRel`, `InstancePath`); um teste de fonte impede que a contagem de literais fora dele cresça em qualquer arquivo, e a contagem só diminui até zero.
- R2: `.pose/project.json` declara `layout_version`; ausente vale 1.
- R3: Um motor diante de uma `layout_version` maior que a que conhece recusa com a instrução de atualizar.
- R4: Com a versão 1, saídas e índices ficam idênticos byte a byte.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/instance_layout.go
- created: pose-mcp/internal/pose/instance_layout_test.go
- created: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/cli/cli.go

The resolver conversion touched 94 more production files of `pose-mcp/internal` mechanically (each `filepath.Join(root, ".pose", "a", ...)` became `InstancePath(root, "a/...")`); they are attributed by the commit trailer.

### Delivery targets
- capability:instance-path-resolver module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/instance_layout.go

## 5. Decisions
- D1: Conversão por trava, como a de prints diretos: o resolvedor e uma linha de base por arquivo que só pode diminuir, em vez de trocar os ~600 literais de uma vez.
- D2: Os chamadores nomeiam o artefato pelo caminho do layout 1; o resolvedor mapeia para o layout 2 pelo prefixo mais longo da tabela da ADR. Para o layout 1, o caminho resolvido é idêntico ao anterior, o que torna a conversão mecânica segura.
- D3: A versão é lida de `.pose/project.json` uma vez por raiz e processo; `projectRoot()` recusa uma versão desconhecida antes de qualquer comando ler caminhos internos.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar o resolvedor, a trava e a primeira conversão
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes do mapeamento por versão e da recusa; a trava de literais; a suíte completa depois da conversão mecânica.

### Requirement trace
- R1 [satisfied] test:TestPosePathLiteralsOnlyShrink
- R2 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout
- R3 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout
- R4 [satisfied] check:test

### Execution log
- 2026-12-02: ~517 referências a `.pose/` em ~150 arquivos de produção (603 ocorrências na contagem da trava). A conversão mecânica trocou 244 chamadas `filepath.Join(..., ".pose", ...)` em 94 arquivos; a suíte completa passou sem falhas. Restam os literais de string (`".pose/..."`) e os `Join` relativos, convertidos nas próximas etapas com a trava. A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
O resolvedor por versão de layout, a recusa de versão desconhecida, a trava de literais e a conversão das chamadas `Join` com raiz.

### Files and modules changed
`pose-mcp/internal` (resolvedor, 94 arquivos convertidos, `cli.go`).

### Validation executed
Testes do resolvedor e a suíte completa. Revisão e fechamento aguardam o lote.

### Residual risks
O resolvedor lê `project.json` do disco, fora da visão de leitura governada; a versão é um insumo estável, mas não fica no fecho de leitura das operações.

### Follow-ups
- [open] Converter os literais de string e os `Join` relativos que restam sob `.pose/` até a trava chegar a zero. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Ler `layout_version` pela visão de leitura governada, para a versão entrar no fecho das operações. (owner:@pose-maintainers crit:low review:2027-01-31)
