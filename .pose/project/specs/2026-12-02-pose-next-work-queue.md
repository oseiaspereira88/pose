---
slug: pose-next-work-queue
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-flow-policy-settings
remediates:
priority: 8
components: pose-mcp
task_type: feature
delivers: surface:next-work-queue
surface: standard
---

# Spec: Próximo trabalho livre e próxima ação, para implementação e revisão

## 1. Intent

### Goal

Uma porta única responde, para agentes e pessoas, qual a próxima spec livre para implementar, qual a próxima revisão livre para puxar, e qual a próxima ação pendente de uma implementação ou de uma revisão dadas, reservando o item de forma atômica para que dois agentes não peguem o mesmo.

### Business value

Com o modo adiado, as pendências de implementação e as de revisão passam a ser filas distintas, e vários agentes trabalham em paralelo (`work.max_parallel_specs`). Hoje a pergunta "o que puxo agora" exige cruzar `pose specs`, `pose specs parallel-plan`, `pose state attention`, a trava de start e o ledger de tentativas de revisão, e nada impede dois agentes de escolher o mesmo item antes de reservá-lo. Pedido do mantenedor em 2026-12-02.

### Constraints

Reaproveita o que já existe: a trava atômica de `pose start` (reserva de implementação), a reserva de tentativa do ledger de revisões (reserva de revisão), a projeção de obrigações (`pose state attention`), o plano de fechamento (`pose close` em prévia) e `pose review groups`. A fila respeita `flow.policy` e `review.deferred_mode`.

### Non-goals

Despachar sozinho (`pose-flow-automated-dispatch`).

## 2. Requirements

- R1: `pose next implementation [--claim] [--agent <id>]` devolve a próxima spec livre para implementar: rascunho pronto para start ou spec em andamento sem dono, com dependências satisfeitas, em ordem de prioridade; `--claim` faz o start atômico em nome do agente.
- R2: `pose next review [--claim] [--agent <id>]` devolve a próxima revisão livre: spec em andamento com implementação concluída e sem tentativa de revisão viva, ou o próximo grupo de revisão no modo em lote; `--claim` reserva a tentativa (ou o grupo) em nome do agente.
- R3: `pose next spec:<slug>` devolve a próxima ação pendente da implementação (completar a spec, iniciar, implementar, validar, escrever o relatório, selar, pedir revisão, fechar), com o comando que a executa.
- R4: `pose next review:<escopo>` devolve a próxima ação pendente da revisão (selar, despachar, concluir, corrigir os achados da rodada, fechar), com o comando.
- R5: Dois agentes que pedem `--claim` ao mesmo tempo nunca recebem o mesmo item; uma reserva abandonada expira pelas regras que a trava de start e o ledger já têm.
- R6: Saída `--json` estável e a mesma resposta pela ferramenta MCP correspondente.

## 3. Technical Plan

### Artifacts
- created: .pose/project/changelogs/unreleased/pose-next-work-queue.md
- created: pose-mcp/internal/pose/next_queue.go
- created: pose-mcp/internal/pose/next_step.go
- created: pose-mcp/internal/pose/next_step_test.go
- created: pose-mcp/internal/mcpserver/next_work_parity_test.go
- modified: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/pose/work_operations.go
- created: pose-mcp/internal/pose/next_work_process_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/storage_maintenance_test.go
- modified: pose-mcp/internal/mcpserver/server_test.go
- modified: pose-mcp/internal/mcpserver/common_domain_handoff_test.go
- modified: pose-mcp/internal/mcpserver/route_inventory.go
- modified: pose-mcp/internal/mcpserver/testdata/tool-catalog.golden.json
- modified: docs-site/docs/mcp.md
- modified: pose-mcp/internal/pose/start.go
- created: .pose/execution/starts/pose-next-work-queue.json
- created: pose-mcp/internal/pose/next_work.go
- created: pose-mcp/internal/pose/next_work_test.go
- created: pose-mcp/internal/cli/next_work.go
- created: pose-mcp/internal/cli/next_work_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/mcpserver/server.go
- modified: pose-mcp/internal/mcpserver/catalog.go
- created: pose-mcp/internal/mcpserver/next_work_test.go
- modified: docs-site/docs/cli.md

### Delivery targets
- surface:next-work-queue module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento

## 5. Decisions

### Decision D1
- Basis: R1, R2
- O rastreio dos requisitos decide se a implementação terminou. A lista de tarefas termina em "Revisão e fechamento", e por ela uma spec pronta voltava para a fila de implementação e nunca chegava à de revisão. Sem rastreio, valem as tarefas.

### Decision D2
- Basis: R5
- A reserva fica no diretório comum do Git, ao lado das travas de escrita, com trava própria. Vale para todos os worktrees do repositório na máquina. Outro clone não a vê, como já ocorre com a trava de start e o ledger de tentativas.

## 6. Validation

### Strategy

R1 verifica prioridade, bloqueios e início transacional em repositório temporário. R2 confere tentativas ativas sem despachar. R3 e R4 comparam ações e pendências observadas. R5 testa disputa e recusa segura sem criar tentativas fictícias. R6 compara JSON da CLI e MCP.

### Execution log

- self-review: at=2027-01-01T12:00:31Z session=same passes=2 findings=1 fixed=1 stop=clean

2027-01-01 · Autorrevisão. A reserva expira em dez minutos e as marcas de execução são de cada checkout. Outro worktree voltava a oferecer uma revisão em curso. A fila agora lê as marcas dos demais worktrees. TestNextWorkSeesAReviewRunningInAnotherWorktree falha sem a correção.

2027-01-01 · R1 e R2. Neste repositório, `pose next implementation` indicava pose-check-warnings-are-real, que só aguarda revisão. Agora indica pose-review-run-reaping-beyond-linux com R1, R2 e R4 em aberto. Na acumulação, o grupo é formado só com specs prontas. Antes, um membro em andamento segurava o grupo inteiro.

2027-01-01 · R3 e R4. A ação sai do estado que o motor já calcula para o bundle, das tentativas e das conclusões. `validate` deixa de depender só do texto do log quando a revisão é consultada. TestNextWorkReviewLifecycle percorre validar, selar, revisar, corrigir e fechar sobre registros reais. TestNextWorkReviewSteps cobre run ativo, morto, concluído, recusado, interrompido e com falha. No modo adiado em lote, a spec pronta responde `await-batch`.

2027-01-01 · R5. TestQueueClaimProcess disputa a mesma revisão com seis processos em três worktrees e exige um vencedor. A reserva resiste à remoção do cache. Um ledger danificado é recusado com o arquivo a remover, e a fila volta depois disso. A implementação em worktree próprio, no branch spec/<slug>, não é oferecida a outro.

2027-01-01 · R6. TestNextWorkParityAcrossProjects compara CLI e MCP em dois projetos do mesmo servidor, com uma dependência entre eles. A CLI passa a ler pelo mesmo resolvedor federado do MCP.

2026-12-31 · A referência gerada da CLI inclui pose next e a tabela MCP ordena pose_next_claim pelo catálogo vigente. python3 docs-site/reference.py passou após a regeneração conjunta das entradas do manual.

2026-12-28 · Continuidade 13. TestQueueDispatchProcess disputa a mesma reserva entre dois processos, interrompe um filho após vincular e antes da publicação e confere o ledger até a expiração. Cinco rodadas com TestNextWorkDispatchClaim passaram. A coordenação entre checkouts distintos e a execução externa seguem pendentes. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. A reserva de revisão retorna review_claim via CLI e MCP. pose delegate review aceita --queue-claim e vincula uma vez por spec sob trava antes de publicar a tentativa. O vínculo é opcional, local e não substitui admissão. Após falha de publicação a reserva vinculada aguarda expiração. Evidências em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. TestToolsList verifica a presença das duas operações de fila entre as 69 ferramentas. Em clone descartável de 1a7aaf30e, duas rodadas de quatro processos CLI disputaram a implementação. Um vencedor por rodada, escopos distintos, seis recusas por trava ocupada.

2026-12-28 — knowledge:pose-continuation-09. TestNextWorkConcurrentGroup disputa o mesmo grupo com dois agentes e exige um vencedor e um único registro de posse e expiração para os dois membros.

2026-12-28 — knowledge:pose-continuation-09. Reserva de fila local com
releitura sob a trava de governança, gravação condicional em um único
arquivo para o grupo e prazo de dez minutos do ledger. O start concluído
não bloqueia a próxima reserva. Registro de tentativa sem recibo também
impede seleção mesmo antes do marcador. pose_next_claim exige apply para
mutação. Nenhum despacho ou tentativa fictícia. A identidade do agente
é declarada pelo cliente. A reserva fica limitada ao checkout e depende
da preservação do cache. O assessment encontrou três rotas HTTP sem
consumidor observado (/admin/refresh, /healthz e /mcp).

2026-12-28 — R3 e R4. Três fixtures de tarefas completas retornavam
apply-lifecycle-transition mesmo sem registro de validação ou relatório.
Agora a orientação distingue validate e write-report e mantém bloqueios
e limitações da projeção. Texto no log não comprova sucesso. Achados
abertos ou com mudanças solicitadas orientam fix-findings na tentativa
vigente ou no último bundle negativo. Sem escrita ou despacho.

2026-12-27 — TestEveryMCPRouteHasADeclaredClass identificou a ausência de pose_next no inventário. Classificação corrigida como consulta de domínio direta.


2026-12-27 — Seleção consultiva e início exclusivo de draft na CLI. Sob a
trava de start, uma reserva recusa replay mesmo quando um start comum seria
idempotente. O ledger de revisão requer plano de despacho, bundle, adaptador e
motivo. A fila não inventa esses dados nem inicia revisão. A trava de start
termina com a transação e o registro de início não prova uma sessão ativa.
Uma spec antiga sem registro é uma sugestão com propriedade desconhecida.
O catálogo MCP adiciona uma consulta read. A primeira execução detectou
a descrição de project_id e a mensagem de argumento obrigatório divergentes.
Os dois contratos foram corrigidos sem alterar as asserções.

### Requirement trace

- R1 [satisfied] surface:next-work-queue evidence:integration test:TestNextWorkQueuesFollowTheTrace test:TestNextWorkProgress test:TestNextWorkExclusive test:TestNextWorkReservationLifetime test:TestNextWorkSkipsASpecOfAnotherWorktree
- R2 [satisfied] test:TestNextWorkQueuesFollowTheTrace test:TestNextWorkAccumulatesWhatIsReady test:TestNextWorkSeesAReviewRunningInAnotherWorktree test:TestNextWorkReviewReservation test:TestNextWorkUnmarkedReservation test:TestNextWorkDispatchClaim test:TestNextWorkDispatchFlags test:TestQueueDispatchProcess
- R3 [satisfied] test:TestNextWorkRead test:TestNextWorkValidationAndReport test:TestNextWorkSections test:TestNextWorkAccumulatesWhatIsReady
- R4 [satisfied] test:TestNextWorkReviewLifecycle test:TestNextWorkReviewSteps test:TestNextWorkRemediation
- R5 [satisfied] test:TestQueueClaimProcess test:TestNextWorkReservationsCrossWorktrees test:TestNextWorkConcurrentGroup test:TestNextWorkReservationLifetime test:TestNextWorkLedgerPerProject
- R6 [satisfied] surface:next-work-queue evidence:integration test:TestNextWorkParityAcrossProjects test:TestNextWorkParity test:TestNextWorkClaimPreviewAndApply

## 7. Final Report

### Delivered scope
`pose next` e `pose_next` indicam o próximo trabalho livre e a próxima ação de uma spec ou revisão, com o comando. A reserva é única entre os worktrees do repositório.

### Residual risk
A reserva coordena quem usa a fila, na mesma máquina. Ela não impede um despacho direto, que segue sob o ledger de tentativas. Depois de dez minutos, uma spec em andamento sem worktree próprio volta a ser oferecida com `ownership-unrecorded`.
