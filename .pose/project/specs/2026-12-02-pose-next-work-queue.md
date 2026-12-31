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
- [ ] Implementar e testar
- [ ] Revisão e fechamento

## 6. Validation

### Strategy

R1 verifica prioridade, bloqueios e início transacional em repositório temporário. R2 confere tentativas ativas sem despachar. R3 e R4 comparam ações e pendências observadas. R5 testa disputa e recusa segura sem criar tentativas fictícias. R6 compara JSON da CLI e MCP.

### Execution log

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

- R1 [deferred-integration: reserva local, sem coordenação entre checkouts] test:TestNextWorkExclusive test:TestNextWorkReservationLifetime
- R2 [deferred-integration: vínculo opcional por membro, falta qualificar despacho em processos independentes] test:TestNextWorkFlags test:TestNextWorkReviewReservation test:TestNextWorkUnmarkedReservation test:TestNextWorkDispatchClaim test:TestNextWorkDispatchFlags
- R3 [deferred-integration: falta vincular validação ao resultado vigente] test:TestNextWorkRead test:TestNextWorkValidationAndReport test:TestNextWorkSections
- R4 [deferred-integration: faltam despacho e validação integrada das transições] test:TestNextWorkRead test:TestNextWorkRemediation
- R5 [deferred-integration: falta qualificar concorrência entre processos e recuperação do cache] test:TestNextWorkExclusive test:TestNextWorkReservationLifetime test:TestNextWorkConcurrentGroup
- R6 [deferred-integration: falta matriz de paridade multiprojeto] test:TestNextWorkParity test:TestNextWorkClaimPreviewAndApply

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
