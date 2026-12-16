# ADR: Closeout verdicts are reused by their read closure

## Status
Proposed — 2026-12-02. O mantenedor aprovou o reaproveitamento por digest dos
insumos em 2026-12-02; esta ADR fixa como, para a spec
`pose-closeout-verdict-reused-by-input-digest`.

## Context

O `pose check --strict` do pose-dist reverifica o fechamento de ~500 specs e
roadmaps `done` a cada execução. Com `--timings`, a fase `checkReviewCloseout`
leva ~150 s dos ~220 s do check (2026-12-02). Os insumos desses vereditos
quase nunca mudam entre duas execuções. Cada operação de escopo abre uma visão
de leitura governada, lê os ledgers, decide e audita: a regra atual é "cada
operação relê tudo".

A visão de leitura (`governanceReadView`) já registra o fecho exato do que
uma operação leu: arquivos com seus bytes, listagens de diretório, stats e
leituras de Git com sua saída. Esse fecho é o que a auditoria de frescor
confere no fim da operação.

## Decision

1. **A chave do veredito é o fecho de leitura, não uma lista escolhida à mão.**
   Ao terminar a verificação de fechamento de um escopo, o motor grava um
   registro com:
   - a referência do escopo;
   - a versão do motor;
   - o veredito, só quando é terminal (decisão 4), com o relógio em que foi
     julgado e o instante a partir do qual um julgamento feito contra o
     relógio pode mudar;
   - o fecho de leitura da operação: cada arquivo (caminho e digest dos
     bytes), cada listagem (caminho e digest dos nomes), cada stat relevante
     (caminho, tipo, existência) e cada leitura de Git (argumentos e digest
     da saída).
   Nada que a operação não leu entra na chave. Nada que ela leu fica de fora.
2. **O reaproveitamento repete as leituras, não a decisão.** Para reaproveitar,
   o `check` refaz cada leitura do fecho e compara digests. Dentro de cada
   passada de replay do `check`, uma mesma leitura (mesmo arquivo, mesmos
   argumentos de Git) é feita uma vez e servida a todos os escopos que a
   pedem. Isso transforma ~500 × (todos os ledgers) em uma leitura de cada
   ledger por passada. Um digest diferente, uma leitura que falha ou um
   item do fecho que não pode ser repetido levam à verificação completa
   daquele escopo. Um veredito reaproveitado é repetido uma segunda vez no
   fim do gate, como a auditoria do coordenador confirma o que leu; uma
   leitura que mudou durante o gate leva à verificação completa.
3. **O registro é local, não versionado e não é autoridade.** Fica num caminho
   ignorado pelo Git: um único arquivo JSON no diretório de cache da
   instância (`.pose/cache/closeout-verdicts.json` no layout padrão),
   autenticado por uma chave privada por usuário. Ele não concede aprovação. Só evita
   recalcular um veredito que os mesmos bytes já produziram nesta máquina.
   Um registro ausente, ilegível, de outro motor ou com formato desconhecido
   é ignorado.
4. **Só vereditos terminais são reaproveitados.** Um escopo cuja verificação
   deu erro, perda de cobertura ou próxima ação é sempre reverificado. O
   reaproveitamento não esconde trabalho pendente.
5. **Saída idêntica.** O `check` com reaproveitamento imprime os mesmos
   achados que sem ele. `pose check --no-reuse` força a verificação completa
   e serve de oráculo nos testes.

## Consequences

- Muda a regra "cada operação relê tudo" para "cada operação relê seu fecho".
  O frescor continua provado por bytes, e cada leitura é refeita a cada
  execução; o ganho vem de não repetir a decisão nem a mesma leitura para
  cada escopo.
- O custo restante do `check` é ler cada ledger uma vez e refazer as leituras
  de Git distintas: dezenas de segundos em vez de minutos, a confirmar na
  medição da spec.
- O layout por escopo (`pose-evidence-ledgers-keyed-by-scope`) e a divisão da
  revisão em seleção, decisão e auditoria
  (`pose-review-package-selection-decision-audit`) reduzem ainda mais o fecho
  de cada escopo, mas não são pré-requisitos.

## Falsifiers

- Um veredito reaproveitado que diverge da verificação completa sobre os
  mesmos bytes (o teste compara os dois modos em fixtures que alteram cada
  classe de insumo).
- Uma mudança de byte num insumo lido que não invalida o veredito.
- Um `check` com reaproveitamento sem ganho mensurável no pose-dist.
