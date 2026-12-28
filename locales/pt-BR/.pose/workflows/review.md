# Workflow: Review

## Objetivo

Validar se a mudança está correta, segura para produção e alinhada ao escopo e às specs.

## Precondições

- Diff final está disponível e legível por commits/lotes coesos.
- Contexto de requisito/spec da mudança está acessível.
- Evidências de validação do implementador estão anexadas (incluindo saída de `pose validate`).
- Critérios de aceite e risco esperado foram definidos.

## Checklist de execução

Consulte `operating-practices.json` nas regras da instância. Consulte `first-inventory` antes da primeira rodada e `batch-triage` ao classificar os achados. Confira `batch-order` antes de editar e `batch-finish` ao sair do lote.

1. Resolver `pose review bundle <escopo> --explain` (ou `pose_review_bundle`) quando a policy de bundles estiver habilitada; senão, resolver `pose review-plan <escopo> --explain`.
2. Confirmar escopo semântico, identidades de patch/tree, componentes mapeados e digest do plano do bundle.
3. Executar primeiro as tools obrigatórias ativas, justificar o uso ou descarte das recomendadas e deixar as tools de conclusão adiadas até existir uma atestação.
4. Selecionar explicitamente as `rules` do plano e registrar no parecer.
5. Resolver conflitos entre `rules` pela alternativa mais restritiva, com prioridade para `security` quando houver risco de exposição, autorização ou integridade.
6. **Consultar `.pose/knowledge/`** por handoffs ou decision-logs que contextualizem a mudança (riscos prévios, follow-ups pendentes, decisões aceitas com gatilho de revisão).
7. Revisar aderência às specs, contratos e instruções locais.
8. Checar correção funcional e consistência de casos limite.
9. Avaliar riscos de segurança, observabilidade e performance.
10. Executar as assessments selecionadas pelo plano, inclusive tech-debt e integração quando aplicáveis.
11. Exigir evidência do `check` `pose validate` conforme matriz `.pose/governance/validation-matrix.json` e cobertura proporcional ao risco.
12. Identificar regressões potenciais e impactos de rollout/rollback.
13. Classificar achados por severidade e sugerir ações objetivas. Se um achado bloqueia é decisão da revisão, pela regra de convergência da política de revisão quando o projeto a declara (`convergence.blocks`; declarada, por padrão só bloqueia um achado high, ou um medium que quebra um requisito declarado ou um contrato público com cenário concreto); se é corrigido agora é do implementador: um achado não bloqueante não é adiado por ser baixo ou por não citar requisito. O implementador julga cada um pelo mérito, corrige agora os que claramente valem a pena (corretos, pequenos, dentro do escopo) e registra só o resto como follow-up, dizendo por que cada um espera. Num lote de revisão, a decisão é registrada por follow-up com `pose review batch triage`. O motor recusa um adiamento cujo motivo é o mesmo de outro follow-up do lote ou só repete por que ele não bloqueia: o motivo diz por que este follow-up fica melhor depois.
14. **Produzir handoff** em `.pose/knowledge/` quando achados resultarem em risco aceito, monitoramento pós-merge ou ação postergada (`pose new-knowledge handoff <slug>`); link no parecer.
15. Selar o sujeito validado com `pose review bundle <escopo> --seal`; parar se algum input não estiver classificado ou tiver mudado desde a preparação.
16. Emitir decisão final: aprovado, aprovado com ressalvas, mudanças solicitadas ou reprovado.
17. Registrar com `pose review attest <bundle-id> ... --plan-digest <sha256> --apply`; envelopes externos assinados usam `pose review attest --envelope <path> --apply`.
18. Rodar `pose review verify <escopo>` e `pose review-check <escopo>`; rejeitar estado obsoleto, incompleto, conflitante ou reutilização transitivamente inválida.
19. Fechar somente quando a verificação reportar `ready-to-close`; atualizações de lifecycle, estado e relatórios não podem alterar o bundle selado.
20. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Seleção obrigatória de `rules` por PR/tarefa

Antes de concluir o review, preencha e anexe a seção abaixo no parecer:

```md
## Rules aplicadas no review
- Tipo de mudança: <feature|bugfix|refactor|documentation-update|misto>
- Workflow consultado: `.pose/governance/workflows/<arquivo>.md`
- Rules selecionadas:
  - [ ] `.pose/governance/rules/security.md`
  - [ ] `.pose/governance/rules/backend-go.md` (extensão `pose-rule-backend-go`, quando instalada)
  - [ ] `.pose/governance/rules/frontend-react.md` (extensão `pose-rule-frontend-react`, quando instalada)
  - [ ] `.pose/governance/rules/kubernetes.md` (extensão `pose-rule-kubernetes`, quando instalada)
  - [ ] `.pose/governance/rules/documentation-style.md`
  - [ ] `.pose/governance/rules/knowledge-governance.md` (quando houver mudança em conhecimento/processo)
- Justificativa por rule marcada: <1 linha por item>
- Rules não aplicáveis: <listar e justificar>
```

Use a seleção como evidência obrigatória de cobertura por domínio real do monorepo.



## Escalonamento de recorrência para novo workflow

- Acione `.pose/governance/workflows/recurrence-escalation.md` quando houver retrabalho recorrente não coberto pelos workflows atuais e limiar de ativação atendido.
- Exija evidência da métrica `recurrence_rework_uncovered` e do período de 30 dias no parecer de review.
- Exija vínculo explícito entre o workflow especializado criado e as `rules` de domínio aplicáveis.
- Exija revisão pós-piloto (45 dias) com decisão formal: `manter`, `ajustar` ou `descartar`.

## Mapeamento mínimo de cobertura por domínio

- Mudança em UI React: aplique `frontend-react` + `security` + `documentation-style`.
- Mudança em serviços Go: aplique `backend-go` + `security` + `documentation-style`.
- Mudança em deploy/infra de cluster: aplique `kubernetes` + `security` + `documentation-style`.
- Mudança em processo/spec/workflow/rule/report: aplique `documentation-style` + `knowledge-governance` + `security` (quando houver dados sensíveis/segredos).
- Mudança transversal (multi-stack): aplique cumulativamente todas as `rules` dos domínios tocados.

## Checklist de review por domínio

### Segurança

- Confirmar autenticação/autorização e princípio do menor privilégio quando aplicável.
- Verificar ausência de segredos em código, config, manifests, docs e logs.
- Exigir evidência de `check` de vulnerabilidades/segredos aplicável ao escopo.

### Contratos

- Confirmar compatibilidade de contratos públicos (HTTP, eventos, schema, CLI, arquivos).
- Validar estratégia de compatibilidade backward/forward em rollout e rollback.
- Exigir atualização de `spec` quando contrato mudar.

### Observabilidade

- Verificar logs estruturados e métricas sem dados sensíveis.
- Confirmar probes/healthchecks/alertas coerentes com o comportamento real.
- Garantir rastreabilidade mínima para diagnóstico pós-deploy.

### Validação

- Confirmar cobertura de `check` proporcional ao risco: `lint`, `typecheck`, `test`, `build`.
- Exigir evidência de execução de `pose validate` e resultados relevantes.
- Registrar limitações de ambiente e riscos residuais de validação.

## Checklist rápido de aderência editorial

- Validar tom imperativo e instruções acionáveis.
- Confirmar bullets curtos, sem duplicação de seções.
- Checar uso consistente dos termos `check`, `spec` e `workflow`.
- Exigir referência explícita de arquivo/caminho para evitar ambiguidade.

## Saídas obrigatórias

- Parecer de review com decisão final e racional.
- Seção `Rules aplicadas no review` preenchida com justificativas.
- Lista de achados com severidade, evidência e recomendação.
- Seção de recorrência de achados por domínio/causa e ação preventiva associada.
- Confirmação explícita sobre contratos públicos e compatibilidade.
- Riscos residuais e condições para deploy seguro.
- Referência aos `checks` executados e às evidências coletadas.

## Exemplo de review completo (multi-rule)

```md
## Review Summary
- Decisão: aprovado com ressalvas
- Tipo de mudança: feature (API Go + UI React + Helm)
- Workflow: `.pose/governance/workflows/feature.md`

## Rules aplicadas no review
- `.pose/governance/rules/backend-go.md` (extensão `pose-rule-backend-go`): validada aderência de handlers, contexto e erros.
- `.pose/governance/rules/frontend-react.md` (extensão `pose-rule-frontend-react`): validada acessibilidade e tratamento explícito de loading/erro.
- `.pose/governance/rules/kubernetes.md`: validados resources/probes e imagem imutável.
- `.pose/governance/rules/security.md`: validada ausência de segredos e revisão de autorização.
- `.pose/governance/rules/documentation-style.md`: validada consistência editorial em docs/spec.

## Checks e evidências
- `check`: `pose validate` (ok)
- `check`: `go test ./...` no módulo backend (ok)
- `check`: `pnpm lint && pnpm test` no módulo frontend (ok)
- `check`: `helm template` + `kubectl apply --dry-run=client` (ok)

## Contratos e compatibilidade
- Contrato HTTP `POST /v1/storage` preservado.
- Campo novo `retentionDays` adicionado como opcional (backward compatible).

## Achados
- Médio: falta alerta para saturação de fila (ação: incluir métrica e alerta antes de produção).
- Baixo: mensagem de erro frontend sem contexto do request-id (ação: ajustar UX observável).

## Riscos residuais
- Carga real do cluster não simulada em ambiente de review.
- Recomendar monitoramento reforçado nas primeiras 24h.
```

## Interpretação obrigatória de falhas de CI (POSE)

- Considere `POSE check (strict)` bloqueante para merge em branches principais (`main`).
- Considere `POSE validate (strict, required gate)` bloqueante quando houver falha em check `required`.
- Baixe e anexe evidências dos artefatos da pipeline:
  - log de check (`pose-check.log`)
  - log de validação (`pose-validate.latest.log`)
  - relatório gerado por `pose-report.sh`
- Classifique falhas de check `optional` como ressalva de qualidade e registre plano de saneamento.
- Reprove o PR quando a falha impedir compliance com spec, contrato público, segurança ou rollout seguro.

## Rollout faseado para módulos não prontos

- Aplique enforcement imediato apenas ao conjunto atual de checks `required` na matriz.
- Use `moduleOverrides` para modularizar adoção sem relaxar gates globais de `check` e `required`.
- Planeje promoção de checks `optional` para `required` por módulo com janela acordada e owner definido.

### Protocolo de promoção de check (optional -> required)

- Selecione domínio piloto e mapeie checks `optional` candidatos a `required` com owner e risco explícitos.
- Meça taxa de sucesso por 4 semanas e confirme baseline >= 95% antes da promoção.
- Altere classificação do check de `optional` para `required` somente no domínio elegível via `moduleOverrides` da matriz.
- Atualize a matriz de validação e a documentação da política de qualidade no mesmo change set.
- Monitore regressões nas semanas seguintes e ajuste rollout por domínio sem remover gates globais já `required`.
- Exija atualização de spec/rules quando o rollout alterar critérios de aceite de merge.

## Critérios de pronto

- Todos os achados críticos/altos estão resolvidos ou aceitos formalmente.
- Decisão final está clara e acionável para o próximo passo.
- Evidências sustentam conclusões de qualidade e segurança.
- Escopo foi respeitado sem deriva não justificada.

## Execução — modo revisor

**Objetivo:** avaliar qualidade técnica e prontidão de produção com foco em correção, risco e aderência ao escopo.

- **Foco:** correção funcional e consistência com specs; risco de regressão, segurança e operabilidade; qualidade e suficiência das validações executadas; clareza do feedback e decisão acionável.
- **Anti-padrões:** aprovar sem evidência de validação suficiente; focar apenas em estilo e ignorar risco funcional; solicitar mudanças fora do escopo sem justificativa; bloquear progresso por preferências subjetivas.
- **Handoff:** decisão explícita (aprovado / aprovado com ressalvas / reprovado); achados com severidade, evidência e ação esperada; condições para merge/deploy seguro; riscos aceitos e monitoramento recomendado.

## Escolher a próxima ação

Reutilize o escopo existente e os gates adotados. Para mudança trivial
autorizada, execute a verificação local aplicável. Reproduza a regressão
e acrescente um teste localizado. Para mudança de contrato, documente
compatibilidade e consumidores na spec pertinente. Só encaminhe uma
decisão material quando faltar autoridade. Apresente opções e consequências.
A resposta por si só não altera a política.

Use `pose state --attention --actor <role>` para busca literal ou
`pose state --attention --holder <principal>` para papéis configurados.
Confira cobertura, alvo e fase. Agrupe pedidos relacionados para leitura,
preservando IDs e resultados. Na retomada revalide digest, revisão,
objeto, ator, efeitos e política atual. Reutilize autorização suficiente.
Trate a recusa antes de propor substituição material. Exija evidência da
operação externa. Use `pose action fulfil` somente com execução independente
elegível e conclusão registrada. Relate a falta de capacidade ou o fechamento
manual legado como limite. Preserve os gates e não presuma aprovação.
