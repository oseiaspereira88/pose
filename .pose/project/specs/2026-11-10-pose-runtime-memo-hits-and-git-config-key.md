---
slug: pose-runtime-memo-hits-and-git-config-key
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-worktree-runtime-resident-cache
remediates:
priority: 3
components: pose-mcp
task_type: bugfix
delivers: capability:pose-runtime-memo-hits-and-git-config-key
---

# Spec: Acertos do memo por comando e configuração do Git na chave

## 1. Intent

### Goal

O envelope de `pose runtime run` traz os acertos do memo do próprio comando mesmo com faixas concorrentes, e a chave do memo inclui a configuração global e de usuário do Git.

### Business value

`memo_hits` é a diferença de um contador global e inclui os de comandos concorrentes; a chave usa o `.git/config` do repositório mas não o config global e de usuário, que também mudam o que um `git log` responde (`log.follow`); a admissão dos bytes de um acerto contra o orçamento de uma operação quase esgotado não tem teste.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `memo_hits` é contado por operação.
- R2: [withdrawn: a chave do memo passou a conter o digest da configuração efetiva do Git na revisão do roadmap `pose-shared-runtime`, spec `pose-worktree-runtime-resident-cache`]
- R3: Um teste admite um acerto contra um orçamento quase esgotado e vê o recuso do budget.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-runtime-memo-hits-and-git-config-key.json
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/resident_git_memo_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/runtime_host.go
- modified: pose-mcp/internal/cli/runtime_host_test.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/surface_check.go

### Delivery targets

- capability:pose-runtime-memo-hits-and-git-config-key module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Isolar o contador de cada comando nas leituras governadas.
- [x] Exercitar a recusa de bytes em acerto do memo.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Testar comandos sobrepostos, acertos reais e orçamento quase esgotado. Executar testes locais com detector de corrida, vet e build da CLI. R2 permanece retirado.

### Requirement trace

- R1 [satisfied] test:TestHostedMemoHitsBelongToTheCommand
- R3 [satisfied] test:TestResidentHitCannotExceedRemainingBudget

## 7. Final Report

### Execution log

- 2026-12-27. R1. A reprodução com sobreposição controlada registrou um único acerto global e um em cada resposta. Após a correção, só o comando que consultou o memo registra o acerto. As consultas governadas usam o contador do Store da chamada. As estatísticas globais permanecem disponíveis.
- 2026-12-27. R3. Com um byte disponível, a segunda leitura achou a entrada e recusou seus bytes com errGovernanceReadViewBudget. O teste de configuração efetiva foi preservado para R2 retirado.
- 13 testes locais passaram com e sem -race, incluindo faixas, timeout e equivalência standalone. Sockets Unix executados fora do sandbox. go vet nos pacotes cli e pose, build e lint estrito passaram.
