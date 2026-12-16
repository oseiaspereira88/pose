# ADR: O motor recolhe as próprias sobras dentro do fluxo

## Status
Accepted — 2026-12-12. O operador escolheu a opção 2. Vem do R3 da spec
`pose-reclaims-its-own-leftovers`, implementado em seguida.

## Context

Num uso real, o TMPDIR desta máquina chegou a cerca de 21 mil entradas e
100 GiB deixadas pelo motor e pelos testes. A spec já entregou três partes:

- os testes usam um TMPDIR próprio e o removem no fim (R6);
- `pose cleanup` lista as sobras e só remove com `--apply` (R1, R2, R5);
- `pose doctor` avisa quando elas passam de um limite (R4).

Nenhuma dessas partes remove nada sem um comando explícito. A pergunta que
sobra é se o motor deve recolher sozinho, nos pontos do fluxo em que já sabe
que um trabalho terminou. O usuário observou que, sem isso, quem adota o POSE
em outro projeto vê o disco encher e atribui o problema ao POSE.

## Options

1. **Só explícito.** O usuário roda `pose cleanup --apply`, e o doctor
   avisa. Nada é apagado sem o usuário pedir. O acúmulo continua para quem
   não roda o doctor.
2. **Automático e restrito, nos fechamentos do lote.** Ao terminar,
   `pose review batch finish` (e o `prepare` que encontra um lote anterior
   terminado) roda a mesma varredura e remove só as entradas com prova de dono
   morto. Isso exclui entradas sem dono, mesmo depois da retenção. O resultado
   informa quanto foi recolhido. A setting `housekeeping.auto_cleanup`
   (padrão `proven`) desliga com `off` ou estende com `retention`.
3. **Automático em todo comando.** Qualquer comando do motor recolhe
   oportunisticamente. É o mais simples para o usuário, mas o custo e o
   efeito colateral aparecem em comandos que nada têm a ver com revisão.

## Decision

**Opção 2**, escolhida pelo operador em 2026-12-12. Ela age só quando o motor sabe que o trabalho de
um lote acabou e só sobre o que tem prova. Quem roda revisões em lote, o fluxo
que gera quase todo o volume, nunca acumula. O controle fica numa setting
explícita.

## Consequences

- O `finish` passa a remover diretórios fora do repositório. O resultado e o
  journal de atividade registram cada remoção.
- Uma entrada sem dono (de um motor anterior) nunca é removida
  automaticamente com o padrão.
- Os testes do `finish` cobrem um runtime vivo, um morto e um sem dono.
