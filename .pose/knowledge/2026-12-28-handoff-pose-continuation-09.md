---
type: handoff
slug: pose-continuation-09
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-28
last_reviewed_at: 2026-12-28
expires_at: 2027-01-27
source_refs:
  spec: "spec:pose-storage-operational-residue"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose specs --json"
    - "pose check --no-reuse --json"
    - "python3 -B scripts/test_bench_pose_storage.py"
    - "pose state --attention --json"
  external_sources: []
---

# Continuidade após o PR #238

## Context

Sucessor de knowledge:pose-continuation-08. Base 9f71e97dce39ea305e9befc59eba1b9757fdbfcf.
Linux amd64, cgroup2 somente leitura, quatro CPUs de quota, 16 GiB, overlay,
Git 2.56.1, Go 1.26.11, GOMAXPROCS=4. Nenhuma mudança nas condições conhecidas
das frentes 08–10. TestMeasureRuntimeResourceLimits pulado. Sem execução
nativa em macOS ou Windows, piloto humano, adoção externa ou aprovação
da decisão de arquivo físico.

## Current state

Inventário da CLI com 91 specs em andamento e dez em rascunho. Nenhuma
revisão independente ou mudança formal de estado.

- 11.04.R2 em 6a55e6912. RSS amostrado da sessão inclui subprocessos
  simultâneos. Sete controles Python e smoke de 100 e 1.000 passaram.
  A execução exploratória do check sem reúso na árvore de trabalho começou
  na base e foi interrompida em 611 s após mudanças em HEAD e nos arquivos.
  VmHWM do processo principal de 3.691.112 KiB. Sem veredito ou qualificação.
  O artifact-check estrito de pose-storage-scale-benchmarks reencontrou
  a recusa histórica show/3 de pose-clean-activation-evidence.
- 11.07.R2 e R4, 12.06.R1–3 em 70bdb81f1. A seleção explícita de checkpoint
  terminal passa pelo plano comum, autorização por digest, verificação
  sob trava e uma vaga de quarentena. A repetição valida o recibo privado.
  Nenhuma limpeza em instância real. O censo real de referências contou
  913 escopos e 3.841 arestas, com perdas de cobertura. Planos incompletos
  ficam bloqueados.
- 12.08.R2 em b9bd0e44c. Listagem superior em lotes, prazo e teto de nomes
  incluindo itens alheios. Acima do teto a ordem completa é desconhecida,
  o cursor fica intacto e a execução automática não coleta.
- 14.12.R1–3 em b5eeafc55. Contagem AST dos métodos de Store e *Store
  nos arquivos Go de produção de internal/pose passou de 845 para 842.
- 13.01.R1 e R3 em 11bbb8cc5. Reconstrução local por filhos com escopo,
  identidade e digest conferidos. Aceita grupos com manifesto federado e
  mantém cobertura parcial para membros externos e isentos.

A seleção Go de armazenamento, manutenção, catálogo, fases, leitura e
limites teve 61 testes de topo aprovados. Os dois ensaios opcionais de
catálogo com 50 mil specs e referências reais passaram em separado.
Testes de limpeza, resíduos e manutenção passaram também com race.
Build da CLI e vet em internal/pose, internal/cli e internal/specs passaram.
Sem execução da matriz integral ou atestado de entrega.

## Attention 07.03.R2

Harne8 em 1a523ef55d76f7aabae4348d81df1539d31a2480 com histórico completo
e árvore limpa antes e depois. Binários pré-compilados da base e do código
de 11bbb8cc5, sem builds concorrentes. TestAttentionHarne8 passou. Cinco
leituras quentes após a primeira, três frias aproximadas por binário em
ordem ABBAAB com POSIX_FADV_DONTNEED consultivo, trace Git em separado.

| Medição | Base | Candidata |
| --- | ---: | ---: |
| Primeira leitura | 2,966 s | 2,606 s |
| Mediana quente | 2,792 s | 2,533 s |
| Mediana fria aproximada | 2,857 s | 2,710 s |
| Processos Git | 787 | 787 |
| Obrigações | 881 | 881 |

Paridade do JSON normalizado entre binários nas séries. Ambos passaram
o limite quente de 3 s neste executor. Uma rodada não demonstra ganho
causal nem qualifica a meta de 1 s.

## Next checks

1. Confirmar as condições de 08–10. Retomar 11.04 em clone imutável
   autorizado com história verificável, teto de tempo e memória adequados.
   Separar os custos de lint, check, verificação histórica e restauração.
2. Testar falhas de persistência da quarentena, troca de dia e restauração
   autorizada antes de ampliar provedores. Conferir rotação dos demais logs.
3. Prosseguir com 11.08, 12.01, 12.06 e 12.08, incluindo espaço físico
   recuperado. Em 13.01 resolver membros externos pela autoridade,
   em 13.02 reconstruir cortes sem previsão e em 13.04 separar posse de start.
4. Continuar a modularização de 14 e as revisões independentes conforme
   knowledge:pose-continuation-08. Preservar as condições de 15.03.

## Risks

O cache local tem uma única vaga. Perda ou adulteração do recibo impede
confirmar a repetição. Não aplicar remoção retrospectiva. Os limites de
tempo da manutenção dependem da volta das chamadas de sistema. A contagem
de memória por sessão pode repetir páginas compartilhadas e omitir filhos
muito breves. A prova histórica recusada não foi alterada.

## Next owner

Mantenedores do POSE.
