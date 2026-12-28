---
type: handoff
slug: pose-continuation-11
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-28
last_reviewed_at: 2026-12-28
expires_at: 2027-01-27
source_refs:
  spec: "spec:pose-capability-package-pilot-settings"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose specs --json"
    - "pose check --strict --json"
    - "pose index --no-reuse --json"
    - "pose index --verify --json"
  external_sources: []
---

# Continuidade 11 da modularização

## Context

Sucessor de knowledge:pose-continuation-10. A branch local
dev/pose-continuation-09 parte de 9f71e97dce39ea305e9befc59eba1b9757fdbfcf.
O intervalo e9109c33a..7eaafcdbe cobre quatro specs. A consulta da CLI
confirmou 91 em andamento e dez em rascunho. Nenhuma mudança de estado.

## Current state

- 14.01 e 14.12 em 7cba8e46c e 7eaafcdbe. Settings assume a leitura
  confinada, a captura da visão, a atualização sob trava, o limite de oito
  tentativas, machine.jobs e a consulta dos lotes. O adaptador fornece
  diretórios, publicação condicional e o leitor de specs da mesma operação.
  A contagem AST de métodos de Store e *Store em internal/pose, incluindo
  todas as plataformas e excluindo testes, passou de 842 para 841.
- 14.02 em 1fe65fc51. Os 29 pontos de criação de processos fora de core
  passaram pela interface Processes. A auditoria identifica o programa
  solicitado nos chamadores. Um bundle sintético de backend sem bloqueios
  produziu JSON idêntico de 12.551 bytes antes e depois, inclusive o digest.
  O teste usou a mesma fixture temporária para ambos os binários.
- 14.04 em 02f58b3a8. O pacote index monta o mapa de módulos, codifica
  sete saídas e controla a publicação após captura. Recusa a ampliação
  dos projetos ou das referências e preserva recibo de commit em erro
  posterior. O adaptador ainda retém a trava e o acesso aos repositórios.

### Verificações

Com a base de produção 2e797b7e5 da continuidade anterior, 36 pares
de comandos de configurações e check deram saídas, erros, códigos e
efeitos idênticos. Seis checks em fixtures incompletas retornaram 1.
Outros três checks estritos em instalação nova passaram em ambas as
versões para ausência, full e deferred. Dois clones de fixture com três
módulos produziram os mesmos sete arquivos, descritor e cópias da geração.
A verificação do índice passou em ambos. Em clone de Harne8 1a523ef55,
as duas versões recusaram o módulo ausente graphforge/graphforge-web
com os mesmos diagnósticos. O checkout original permaneceu limpo.

Build Linux, vet e lint estrito das quatro specs passaram. Compilação
cruzada da CLI para Windows e macOS amd64 após a extração de índices,
antes da remoção de três aliases sem consumidores. Os pacotes core,
settings, index, usage e mcpserver passaram em execução integral.
TestToolsCall_ActionFulfil falhou uma vez no encerramento de processos,
depois passou na suíte e em cinco repetições. A seleção com detector
de corrida passou em 208 testes de topo com a coleta local dos testes
de uso habilitada. A primeira execução com POSE_USAGE_SUPPRESS_CLI
suprimia os registros esperados por dois testes.

A avaliação isolada de integração encontrou 69 de 72 contratos ativos.
Permanecem os três avisos anteriores de consumidor não observado para
/admin/refresh, /healthz e /mcp.

## Next checks

1. Retomar 14.06 em ambiente com cadeia de diretórios confiável. Neste
   Cloud a raiz pertence a nobody. Não alterar permissões para qualificar
   uma execução. Extrair coordenação e persistência de delegações.
2. Prosseguir com 14.07–14.13 conforme knowledge:pose-continuation-08.
   Medir novamente os receptores de Store por lote. Retomar a coleta
   de material federado, as operações de disco dos índices e a auditoria
   de relógios e execução dos comandos restantes.
3. Repetir a comparação de índices em históricos íntegros e obter revisão
   independente. Manter os bloqueios das frentes anteriores registrados
   em knowledge:pose-continuation-10.

## Risks

A equivalência positiva foi medida em fixtures. A regeneração integral
de pose-dist segue sem qualificação pela divergência histórica de show/3
em pose-clean-activation-evidence. A origem da intermitência no encerramento
de processos não foi confirmada. Não houve execução nativa em Windows ou
macOS, matriz completa de validação, publicação remota ou fechamento formal.

## Next owner

Mantenedores do POSE.
