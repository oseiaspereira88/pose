---
type: handoff
slug: pose-continuation-10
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

# Continuidade 10 antes da modularização

## Context

Sucessor de knowledge:pose-continuation-09, na mesma branch local
dev/pose-continuation-09. Base 9f71e97dce39ea305e9befc59eba1b9757fdbfcf.
O intervalo ed6916c77..4f9bd2ea5 trata nove specs das frentes 11–13.
A frente 14 ficou para outra etapa. Inventário da CLI com 91 specs em
andamento e dez em rascunho. Nenhum fechamento formal.

## Current state

- 11.04. Em clone destacado de ed6916c77, limpo antes e depois, uma
  execução de check --no-reuse --json levou 952,030 s, com ru_maxrss
  de 3.790.816 KiB. Foram 575 erros de insumos do índice no fechamento
  de revisões, 14 de releases e um de entrega, 590 ao todo. Observação
  exploratória com outras cargas no Cloud. Para outra medição usar
  python3 -B scripts/bench_governance.py storage --binary CAMINHO
  --history CLONE --expect-head SHA --timeout 3600. A nova opção exige
  três sucessos por padrão. Oito controles Python e smoke de 100 e 1.000
  passaram. Os orçamentos continuam candidatos.
- 11.07 e 12.06. Recuperação de checkpoint terminal com quarentena
  privada e restauração sob autorização distinta. A retomada após
  publicação e antes da retirada do recibo exige uma nova prévia
  finish-restore. Não houve limpeza de dados reais. Os logs privados
  da validação são segmentados em arquivos de até 1 MiB.
- 11.08. Releitura da publicação de selos, tentativas e recuperação
  de releases. A análise de retenção liga declarações de resultados
  presentes a specs e manifestos. O censo de 913 escopos e 3.841 arestas
  encontrou 129 vínculos históricos e 22 com releases por escopo e
  caminho, com possível sobreposição. Perdas de cobertura em follow-ups,
  identidades, ciclos, projetos remotos e produtores desconhecidos.
- 12.01. Inventário portátil de selos locais com verificação dos filhos
  e restauração em destino independente. Manifestos externos e objetos
  excedentes ficam de fora do contrato aceito.
- 12.08. Compactação de reservas vencidas da fila e nova verificação
  de prazo antes da remoção. O doctor informa a variação de espaço livre
  no volume em separado do total lógico.
- 13.01. Participantes externos por manifesto federado, com projeto,
  revisão, escopo e digest. Os eventos locais continuam separados.
- 13.02. A opção --previous-checkout recompõe a estimativa em uma
  revisão ancestral limpa do mesmo projeto. Datas ausentes permanecem
  desconhecidas.
- 13.04. Reserva local de dez minutos para tarefas e grupos pela CLI
  e por pose_next_claim no MCP, com prévia por padrão. Teste de grupo
  concorrente e duas rodadas de quatro processos da CLI em clone
  descartável. Um vencedor por rodada, sem repetir a spec.

### Validação local

Build da CLI e go vet dos pacotes pose, cli e mcpserver passaram.
A seleção com detector de corrida teve 90 testes de topo aprovados.
O censo real opcional passou separadamente. O lint estrito com verificação
de prontidão passou nas nove specs. A primeira rodada integral de
mcpserver encontrou contagem antiga no catálogo e uma falha de encerramento
de processo em TestRunProvenanceMCPReadsCurrentMachineProof. Após a correção
do catálogo, o pacote passou, assim como cinco repetições de cada teste
e a seleção adicional com detector de corrida do catálogo. Nenhuma mudança
no controle de processos. A causa da falha intermitente ficou sem confirmação.
A matriz integral de validação do projeto não foi executada.
O comando pose index --verify detectou a geração desatualizada. Em clone
de 1a7aaf30e, pose index recusou a regeneração pela divergência histórica
show/3 de pose-clean-activation-evidence. O clone permaneceu limpo.

### Attention

Harne8 em 1a523ef55d76f7aabae4348d81df1539d31a2480, com o protocolo de
knowledge:pose-continuation-09. Base e candidata de b1cce44cb preservaram
as mesmas 881 obrigações e 787 processos Git. Medianas quentes de 2,825 s
e 2,594 s. Medianas frias aproximadas de 2,785 s e 2,955 s. Uma leitura
fria da candidata chegou a 3,005 s. Sem qualificação do teto ou da meta
de 1 s. As mudanças posteriores são de recuperação e de retenção.

## Next checks

1. Reconciliar os insumos do índice e obter a reprodução autorizada
   da prova show/3 de pose-clean-activation-evidence. A verificação
   independente com Git 2.56.1 e 2.47.3 divergiu do digest publicado.
   Conferir as políticas históricas das releases antes da qualificação.
2. Completar cobertura de produtores, caches, provedores e formatos
   quando houver contrato de retenção, autoridade e provas verificáveis.
   Preservar a cobertura parcial de lotes sem composição autenticada.
3. Qualificar a calibração em uma série histórica e integrar a reserva
   ao despacho de tentativas. Conferir a paridade multiprojeto.
4. Prosseguir com a frente 14 em etapa separada e obter revisões
   independentes antes de mudar o estado das specs.

## Risks

A reserva é local ao checkout. O agente declarado não representa uma
identidade autenticada. A reserva não despacha nem cancela uma tentativa.
A variação de espaço livre inclui escritas concorrentes. O prazo não
interrompe chamadas bloqueadas no sistema operacional. A divisão dos
logs mantém os diagnósticos de falha e não limita o histórico acumulado.
O reconhecimento de caminhos não comprova identidade de bytes antigos.
Não alterar provas seladas nem aplicar limpeza com cobertura incompleta.

## Next owner

Mantenedores do POSE.
