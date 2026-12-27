---
name: pose-review
description: Use para PR ou code review sob POSE — verifica escopo controlado, contratos preservados, impacto de segurança/observabilidade, validação proporcional ao risco, e propõe escalação quando aplicável. Trigger keywords - review, code review, PR review, parecer, revisar PR, code-review, ultrareview.
when_to_use: Avaliando um diff/PR (próprio ou de outro autor) sob POSE. Use ANTES de comentar/aprovar para garantir cobertura uniforme: rules aplicáveis, evidência de validate, consulta a decision-logs prévios, decisão acionável.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read
---

# Skill: pose-review

Fluxo POSE para revisão técnica de PR ou diff local.

## Required reading

1. [AGENTS.md](../../../AGENTS.md) — precedência.
2. [`.pose/governance/workflows/review.md`](../../../.pose/governance/workflows/review.md) — checklist + seleção obrigatória de rules + modo revisor.
3. Rules de domínio aplicáveis. `security` prevalece em conflito.

Resolva a tarefa selecionada com `pose context --task <referência-tipificada-ou-qualificada> --json` antes do review. Siga a autoridade canônica e pare diante de ambiguidade, vínculo obsoleto, metadado não suportado ou `transfer-in-progress`. Use o escopo `xref:` qualificado em operações entre projetos; toda escrita externa exige vínculo explícito em `POSE_PROJECT_ROOTS` e o `context_revision` atual via `--expect-context`. Mantenha evidências de review e trailer `POSE-Spec:` no repositório de autoridade.

## Steps

Consulte `operating-practices.json` nas regras da instância. Consulte `first-inventory` antes da primeira rodada e `batch-triage` ao classificar os achados. Confira `batch-order` antes de editar e `batch-finish` ao sair do lote.

1. Identificar o tipo da mudança: feature | bugfix | refactor | doc | misto.
2. Rodar `pose assess tech-debt` durante a revisão de código para garantir que marcadores (`TODO`, `FIXME`, `stub`, `panic`) estejam cobertos por follow-ups ou specs. Rodar `pose assess integrate` ao tocar contratos entre módulos (Protobuf, Kafka, REST, MCP).
3. Resolver `pose review bundle <escopo> --explain` quando a policy estiver habilitada; parar em blockers e reter os digests do bundle e do plano.
4. Executar primeiro as tools obrigatórias ativas, registrar por que cada recomendada foi usada ou dispensada e manter tools de conclusão adiadas até a atestação.
5. Selecionar rules aplicáveis para cada componente. Use:
   ```bash
   pose suggest review --path <dir-afetado>
   ```
5. Consultar `.pose/knowledge/` por decision-logs prévios sobre o módulo (risco já aceito, follow-up pendente, gatilho de revisão):
   ```bash
   find .pose/knowledge -name "*<modulo>*.md" -type f -not -path '*/archive/*'
   ```
6. Exigir evidência determinística de `pose validate --strict` correspondente aos delivery targets. Se ausente, bloquear até execução.
7. Avaliar nas dimensões: correção funcional, contratos públicos, segurança, observabilidade, performance, regressão.
8. Classificar findings por severidade (`crítico | alto | médio | baixo`) com evidência e ação esperada por item. Se um finding bloqueia segue a regra de convergência da política de revisão quando o projeto a declara (`convergence.blocks`; declarada, por padrão só bloqueia um achado high, ou um medium que quebra um requisito declarado ou um contrato público com cenário concreto); todo outro finding é follow-up, julgado pelo mérito como diz o passo 13 do workflow de revisão: um achado não bloqueante não é adiado por ser baixo ou por não citar requisito.
9. Verificar se há sinal de recorrência sistêmica:
   ```bash
   pose recurrence-check --tolerant --window-days 14
   ```
   Se flagged no mesmo escopo do PR, use o skill `pose-recurrence-escalation` em vez de só comentar no PR.
10. Quando aceitar risco residual, condicionar merge a monitoramento ou postergar ação, criar handoff:
   ```bash
   pose new-knowledge handoff review-<pr-slug> --owner @<squad>
   ```
11. Avaliar todos os critérios obrigatórios, inclusive fronteiras entre componentes.
12. Selar com `pose review bundle <escopo> --seal`.
13. Preparar a parte mecânica com `pose review auto-attest <bundle-id> --reviewer agent:<id>`, sem `--apply`, e ler `review_attestation.pending`. Registrar cada julgamento pendente com uma conclusão explícita usando `pose review attest`; `auto-attest --apply` recusa julgamentos sem resposta. Uma attestation explícita registra `--criterion ID|passed|evidence` (ou `not-applicable` com rationale, ou `finding` nomeando um finding registrado) e `--finding ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]`; todo finding precisa de severidade e ação, e um finding `accepted-risk` ou `wont-fix` também precisa de dono, rationale e data de revisão. Um critério `passed` só pode citar evidência que o bundle selado contém, de uma classe que o critério aceita.
    Para atestar um escopo de outro projeto, use o `xref:` qualificado como alvo de `pose review attest`, passe `--expect-context <digest>` junto com `--apply` e mantenha o vínculo explícito; o ID do bundle sozinho não seleciona a autoridade.
14. Rodar `pose review verify <escopo>` e `pose review-check <escopo>`; fechar somente quando ambos confirmarem uma atestação válida e aprovada.
15. Emitir decisão final: **aprovado | aprovado com ressalvas | mudanças solicitadas | reprovado**.
16. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Output requirements

- Parecer com seção "Rules aplicadas no review" preenchida (template em `workflows/review.md`).
- Digests do bundle/plano e disposição das tools obrigatórias, recomendadas e adiadas para conclusão.
- Findings por severidade com ação esperada.
- Decisão final clara e acionável.
- Handoff opcional quando há risco residual aceito.

A disposição `within-limit` exige justificativa e o ID do limite aceito selado no bundle.
