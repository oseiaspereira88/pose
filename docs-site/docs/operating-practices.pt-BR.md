# Práticas de operação

<!-- Generated from operating-practices.json by go generate ./internal/scaffold -->

**Doc type:** Reference · **Applies to:** POSE development branch

## Concluir ou abandonar um lote

`batch-finish` · `documented`

**Quando**

Há um lote de revisão aberto.

**Ação**

Consulte `pose review batch status`. Use `finish` após integrar o lote. Use `finish --abandon` apenas ao decidir descartá-lo, depois de preservar o trabalho necessário.

**Motivo**

O abandono pode perder trabalho ainda não integrado.

## Avaliar cada achado

`batch-triage` · `documented`

**Quando**

Um revisor levanta uma dúvida.

**Ação**

Reproduza o caso, compare a evidência com o requisito e registre por que corrigir ou adiar.

**Motivo**

Repetir uma opinião não acrescenta evidência.

## Preservar aprovações

`batch-order` · `documented`

**Quando**

Parte do lote foi aprovada e parte precisa de correção.

**Ação**

Quando houver autorização de fechamento, feche os membros aprovados e elegíveis antes de editar insumos compartilhados dos demais.

**Motivo**

Uma mudança de insumo pode invalidar a aprovação selada.

## Atribuir correções posteriores

`closed-followup` · `documented`

**Quando**

Resta trabalho após fechar uma spec.

**Ação**

Registre a pendência separadamente. Use o novo escopo no trailer POSE-Spec quando exigido e omita o slug fechado.

**Motivo**

Mudanças posteriores precisam de histórico próprio.

## Provar o teste de regressão

`mutation-witness` · `documented`

**Quando**

O teste passa com a correção.

**Ação**

Em checkout descartável, reintroduza o defeito e confirme a falha da asserção esperada. Reponha a correção e execute novamente.

**Motivo**

Um erro de compilação diz pouco sobre a asserção.

## Resolver identidades na fixture

`fixture-identity` · `documented`

**Quando**

O teste depende de commit, digest ou ID gerado.

**Ação**

Resolva o identificador após criar a fixture e confira o objeto correspondente.

**Motivo**

Uma constante de outro checkout pode identificar um objeto diferente.

## Medir o caminho utilizado

`measure-path` · `documented`

**Quando**

Ao comparar latência ou custo.

**Ação**

Use a mesma entrada, opções e corpus. Registre o roteamento do runtime, amostras frias e quentes e a equivalência das saídas.

**Motivo**

Medir só uma função pode omitir a etapa cara.

## Pedir inventário completo

`first-inventory` · `documented`

**Quando**

Na preparação da primeira rodada autorizada de revisão.

**Ação**

Peça todos os achados na primeira rodada, classificados por gravidade, escopo e evidência.

**Motivo**

A classificação inicial permite tratar correções relacionadas em conjunto.

## Conferir a necessidade de spec

`spec-need` · `diagnosed` · `internal/cli/suggest.go#cmdSuggestChanges`

**Quando**

Ao planejar ou alterar o escopo.

**Ação**

Rode `pose suggest --changes` e confira as perguntas sobre requisito, contrato público e segurança antes do commit.

**Motivo**

O diagnóstico aponta superfícies contratuais e ainda exige julgamento.

## Preservar índices gerados

`keep-indexes` · `documented`

**Quando**

Um comando pode atualizar o índice.

**Ação**

Meça em checkout descartável. Examine o diff e nunca restaure `.pose/indexes` com checkout.

**Motivo**

Restaurar o diretório pode descartar alterações de outra pessoa.
