---
slug: pose-review-groups-share-a-session
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 6
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:review-groups-share-a-session
---

# Spec: Revisões de specs correlatas agrupadas numa sessão do revisor

## 1. Intent

### Goal

As specs pendentes de revisão podem ser agrupadas por correlação e revisadas numa mesma sessão do agente revisor: cada bundle continua sendo selado, revisado e concluído por si, mas a sessão que já leu o código e a matriz comuns continua de um membro para o próximo.

### Business value

Um lote de revisões adiadas (25 specs em 2026-12-02) custava uma sessão fria por spec, cada uma relendo o mesmo código, a mesma matriz e os mesmos resultados. Pedido do mantenedor em 2026-12-02: reaproveitar os artefatos da revisão no lote e agrupar as specs correlatas, para que reaproveitar a sessão faça sentido.

### Constraints

Independência e procedência não mudam: cada run tem o próprio registro, transcript, rascunho e conclusão, atribuídos ao seu bundle; nada concluído para um escopo conta como evidência de outro.

### Non-goals

Uma revisão única que aprove vários escopos; agrupamento automático sem um comando explícito.

## 2. Requirements

- R1: `pose review groups` propõe grupos das specs em andamento por correlação (`depends_on`, artefatos declarados em comum, afinidade de artefatos e de nome para quem ficaria sozinho), com no máximo seis membros e o comando que roda cada membro.
- R2: Os membros de um grupo compartilham uma execução de validação e uma geração do índice: cada um sela o próprio bundle no mesmo commit.
- R3: `pose delegate review <escopo> --group <nome>` grava o grupo no run; a partir do segundo membro, a primeira rodada continua a sessão do último run concluído do grupo quando o agente e o fornecedor são os mesmos e a sessão pode ser retomada; senão abre uma sessão nova e grava o motivo. Rodadas seguintes de um membro seguem o encadeamento do próprio escopo.
- R4: O brief de um membro que continua a sessão avisa que é outro escopo, julgado só pelas próprias evidências, e que o checkout pode estar em outro commit.
- R5: A medição do lote compara tempo e consumo com a revisão por spec.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/cli/delegate_review_group_test.go
- created: pose-mcp/internal/cli/review_groups.go
- created: pose-mcp/internal/pose/review_groups.go
- created: pose-mcp/internal/pose/review_groups_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_rounds.go
- created: .pose/specs/2026-12-02-pose-review-groups-share-a-session.md

### Delivery targets
- capability:review-groups-share-a-session module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

## 5. Decisions
- D1: A continuação de grupo reusa a maquinaria do encadeamento de rodadas (`ReviewThread`, retomada pelo comando de resume do agente, checkout no caminho do run anterior). Como numa rodada continuada, o checkout é recriado no mesmo caminho no commit do bundle novo, que pode diferir do que a sessão leu: cada bundle tem como commit de checkout a cabeça do próprio change set, então exigir o mesmo commit impediria quase toda continuação (medido ao selar o lote de 2026-12-02). A nota de grupo avisa e pede para reler o que for citado.
- D2: O grupo é nomeado por quem roda (`--group`), e o motor acha o último run concluído do grupo. Rodar um grupo é chamar a mesma linha para cada membro, em ordem; nenhum laço novo de execução.
- D3: A proposta de grupos liga specs por `depends_on` e por artefatos em comum (Jaccard ≥ 1/4, ignorando caminhos que mais de um terço das specs declara); quem ficaria sozinho entra no grupo de maior afinidade (artefatos em comum, inclusive os comuns, e palavras do slug) que tenha espaço. A proposta é uma sugestão: os membros podem ser rodados em qualquer agrupamento.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste de ponta a ponta com o agente falso de rodadas (sessão e resume), teste de unidade das condições de continuação e da proposta de grupos.

### Requirement trace
- R1 [satisfied] test:TestProposeReviewGroupsByCorrelation
- R2 [satisfied] test:TestReviewGroupMembersContinueOneSession
- R3 [satisfied] test:TestReviewGroupThreadContinuesOnlyAContinuableSession
- R4 [satisfied] test:TestReviewGroupMembersContinueOneSession
- R5 [deferred-integration: medido no lote de revisões que usa os grupos]

### Execution log
- 2026-12-02: no pose-dist, `pose review groups` propõe seis grupos para as 25 specs em andamento: desempenho de check e index (5), CI e matriz (3), entrega e lint (4), layout (6), configuração e paralelismo (3), integridade de revisão (3).

## 7. Final Report

### Delivered scope
`pose review groups` propõe grupos de specs correlatas; `pose delegate review --group` grava o grupo no run e continua a sessão do último run concluído do grupo na primeira rodada de cada membro, sob as condições de uma rodada continuada.

### Validation
Teste de ponta a ponta com o agente falso de rodadas, testes de unidade das condições de continuação e da proposta de grupos.
