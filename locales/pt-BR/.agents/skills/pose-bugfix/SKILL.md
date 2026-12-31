---
name: pose-bugfix
description: Use ao corrigir um bug/defeito sob POSE — reproduzir falha, isolar causa raiz, aplicar fix mínimo coeso, cobrir regressão e registrar decision-log se houver dívida sistêmica. Trigger keywords - bugfix, bug, defeito, regression, hotfix, correção, root cause, causa raiz, fix.
when_to_use: A tarefa atual é corrigir um defeito observável (não introduzir feature). Use ANTES de tocar código para garantir reprodução, isolamento de causa raiz e cobertura de regressão.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write, validate
---

# Skill: pose-bugfix

Fluxo POSE para correção cirúrgica de defeito.

## Required reading (na ordem)

1. [AGENTS.md](../../../AGENTS.md) — precedência e obrigatoriedade de spec/ADR/checks.
2. [`.pose/governance/workflows/bugfix.md`](../../../.pose/governance/workflows/bugfix.md) — checklist completo.
3. `AGENTS.md` específico do módulo afetado (quando existir).
4. `.pose/governance/rules/` das rules cumulativas (use `pose suggest bugfix --path <dir-afetado>` para inferir).

## Steps

Consulte `operating-practices.json` nas regras da instância. Use `spec-need` para o escopo, `measure-path` e `keep-indexes` ao reproduzir o defeito e `fixture-identity` e `mutation-witness` no teste de regressão.

1. Reproduzir o defeito e registrar modo de falha observável (comando + saída esperada vs. obtida).
2. Consultar `.pose/knowledge/` por incidents/handoffs anteriores no mesmo módulo ou padrão, citando cada um usado como `knowledge:<slug>` na spec — a forma que `pose knowledge-usage` conta:
   ```bash
   find .pose/knowledge -name "*<modulo>*.md" -type f
   ```
3. Isolar causa raiz; mapear impacto colateral.
4. Implementar fix mínimo coeso (sem refactor paralelo).
5. Adicionar/ajustar teste de regressão.
6. Quando a correção for governada por uma spec, comitar as alterações no Git com o trailer `POSE-Spec: <slug>` na mensagem do commit antes de rodar `pose artifact-check` e `pose close`. Antes de abrir uma spec nova, rode `pose suggest --changes` e siga o nível: `reuse:<slug>` usa o trailer dessa spec e um registro no execution log, `closed:<slug>` dispensa spec nova e o trailer dela, `spec` ou qualquer pergunta de julgamento respondida com sim abre uma.
7. Rodar validação determinística do módulo:
   ```bash
   pose validate --tolerant --module <path-afetado> --report
   ```
8. Revisar o próprio trabalho antes do selo, ou antes de deixar a spec à espera do lote, e de novo após cada correção pedida por uma revisão separada, salvo se `pose settings get review.self_review` disser `off`. Commitar, rodar `pose index` e `pose review self spec:<slug>`, responder cada item com evidência, corrigir o que vale corrigir agora, validar e repetir até uma passada pela spec inteira não encontrar nada. Parar e mostrar o impasse à pessoa quando um achado voltar depois da correção ou quando duas passadas seguidas deixarem a mesma quantidade de achados abertos. Acrescentar a linha de registro ao Execution log da spec, com `session=same` se esta sessão implementou a mudança, `new` se foi outra, ou `unknown`. Isso prepara a revisão separada e nunca a substitui. Sem spec que governe a mudança, fazer a mesma passada sobre o diff e não registrar.
9. Se a causa raiz revelar dívida sistêmica ou trade-off relevante, produzir decision-log:
   ```bash
   pose new-knowledge decision-log <slug-do-tema> --owner @<squad>
   ```
10. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type bug --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Output requirements

- Descrição da causa raiz e abordagem.
- Diff cirúrgico, sem mudanças não relacionadas.
- Evidência de regressão coberta (teste novo/ajustado).
- Saída do `pose validate` com `Resultado: SUCESSO`.
- Decision-log opcional em `.pose/knowledge/` quando aplicável.
