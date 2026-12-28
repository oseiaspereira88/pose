# Workflow: Bugfix

## Objetivo

Corrigir a causa raiz com o menor impacto possível, cobertura de regressão e segurança operacional.

## Precondições

- Falha reproduzida (ou evidência objetiva do defeito) está registrada.
- Escopo do bug e componentes impactados estão identificados.
- Existe hipótese de causa raiz validável.
- Existe plano de validação para prevenir regressão.

## Checklist de execução

Consulte `operating-practices.json` nas regras da instância. Use `spec-need` para o escopo, `measure-path` e `keep-indexes` ao reproduzir o defeito e `fixture-identity` e `mutation-witness` no teste de regressão.

1. Reproduzir o problema e definir modo de falha observável.
2. **Consultar `.pose/knowledge/`** por incidents/handoffs anteriores no mesmo módulo ou padrão de falha; reaproveitar diagnóstico já registrado e citá-lo na spec como `knowledge:<slug>` — `pose knowledge-usage` conta exatamente essa forma, então um artefato não citado aparece como não usado e expira no TTL.
3. Isolar causa raiz e mapear impacto colateral.
4. Definir correção mínima segura e plano de rollback.
5. Implementar fix com alteração coesa e sem refactor paralelo.
6. Adicionar/ajustar teste de regressão quando aplicável.
7. Rodar checks determinísticos relevantes (`test`, `lint`, `typecheck`, `build`).
8. Validar que o defeito foi removido e comportamento adjacente preservado.
9. Quando a correção for governada por uma spec, comitar as alterações no Git com o trailer `POSE-Spec: <slug>` na mensagem do commit antes de rodar `pose artifact-check` e `pose close`. Antes de abrir uma spec nova, rode `pose suggest --changes` e siga o nível: `reuse:<slug>` usa o trailer dessa spec e um registro no execution log, `closed:<slug>` dispensa spec nova e o trailer dela, `spec` ou qualquer pergunta de julgamento respondida com sim abre uma.
10. **Produzir decision-log** em `.pose/knowledge/` quando a causa raiz revelar dívida sistêmica ou trade-off com impacto futuro (`pose new-knowledge decision-log <slug>`).
11. Registrar riscos residuais e monitoramento pós-correção.
12. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type bug --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Saídas obrigatórias

- Descrição do defeito, causa raiz e abordagem de correção.
- Evidência de regressão coberta por teste ou validação equivalente.
- Resultado dos checks executados.
- Riscos residuais, plano de monitoramento e rollback (quando necessário).

## Critérios de pronto

- Defeito não reproduz mais no cenário-alvo.
- Regressão coberta por teste/validação determinística adequada.
- Não houve alteração indevida de comportamento fora do escopo.
- Checks relevantes concluídos com sucesso.

## Execução — modo implementador

**Objetivo:** corrigir a causa raiz com mudanças mínimas, sem expandir escopo.

- **Foco:** isolamento da causa raiz antes de qualquer fix; alteração coesa sem refactor paralelo; cobertura de regressão antes do merge; comunicação clara do trade-off entre correção mínima e prevenção sistêmica.
- **Anti-padrões:** corrigir sintoma sem investigar causa; misturar bugfix com refactor não solicitado; alterar contrato público para esconder o defeito; acumular mudanças sem checkpoint de validação.
- **Handoff:** diff cirúrgico com rationale; teste de regressão executado; risco residual e monitoramento; pontos de atenção no review (especialmente trechos próximos ao fix).
