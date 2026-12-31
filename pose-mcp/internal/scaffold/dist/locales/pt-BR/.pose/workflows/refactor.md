# Workflow: Refactor

## Objetivo

Melhorar estrutura interna e manutenibilidade sem alterar comportamento funcional observado.

## Precondições

- Motivação técnica do refactor está documentada.
- Escopo está delimitado por módulo e risco.
- Critérios de não-regressão funcional foram definidos.
- Baseline de testes/checks está disponível.

## Checklist de execução

1. Definir objetivo técnico (legibilidade, acoplamento, duplicação, etc.).
2. Mapear limites de escopo e contratos que devem permanecer intactos.
3. Quebrar refactor em etapas pequenas, revisáveis e revertíveis.
4. Executar mudanças mecânicas com commits/diffs coesos; quando governado por uma spec, incluir o trailer `POSE-Spec: <slug>` na mensagem do commit antes de rodar `pose artifact-check` e `pose close`. Antes de abrir uma spec nova, rode `pose suggest --changes` e siga o nível: `reuse:<slug>` usa o trailer dessa spec e um registro no execution log, `closed:<slug>` dispensa spec nova e o trailer dela, `spec` ou qualquer pergunta de julgamento respondida com sim abre uma.
5. Garantir equivalência comportamental com testes automatizados.
6. Rodar checks determinísticos relevantes (`test`, `lint`, `typecheck`, `build`).
7. Revisar o próprio trabalho antes do selo, ou antes de deixar a spec à espera do lote, e de novo após cada correção pedida por uma revisão separada, salvo se `pose settings get review.self_review` disser `off`. Commitar, rodar `pose index` e `pose review self spec:<slug>`, responder cada item com evidência, corrigir o que vale corrigir agora, validar e repetir até uma passada pela spec inteira não encontrar nada. Parar e mostrar o impasse à pessoa quando um achado voltar depois da correção ou quando duas passadas seguidas deixarem a mesma quantidade de achados abertos. Acrescentar a linha de registro ao Execution log da spec, com `session=same` se esta sessão implementou a mudança, `new` se foi outra, ou `unknown`. Isso prepara a revisão separada e nunca a substitui. Sem spec que governe a mudança, fazer a mesma passada sobre o diff e não registrar.
8. Medir ganhos práticos (complexidade, clareza, cobertura, manutenção).
9. Registrar riscos residuais e follow-ups não essenciais.
10. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Saídas obrigatórias

- Descrição do problema estrutural e da estratégia aplicada.
- Evidência de preservação de comportamento.
- Resultado de checks determinísticos executados.
- Lista de ganhos obtidos e pendências futuras.

## Critérios de pronto

- Comportamento funcional permaneceu equivalente.
- Refactor reduziu dívida técnica de forma verificável.
- Não houve expansão de escopo para mudanças não relacionadas.
- Checks relevantes aprovados.
