---
slug: pose-patch-digest-ignores-local-compression
status: in-progress
created_at: 2026-12-31
completed_at:
supersedes:
depends_on:
remediates:
priority:
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:patch-digest-ignores-local-compression
---

# Spec: O digest de um patch não depende da compressão da máquina

## 1. Intent

### Goal

Permitir que `pose index` e `pose artifact-check` verifiquem em qualquer máquina os conjuntos de mudanças que contêm arquivos binários.

### Business value

Em 2026-12-31, um clone completo deste repositório em contêiner Linux não conseguiu indexar. O motor recusou o conjunto de `pose-clean-activation-evidence`, e a recusa interrompe o comando inteiro. Sem índice, nenhuma spec nova é atribuída, selada ou fechada nessa máquina.

O que foi observado:

- O índice tem 569 conjuntos `show/3`. O recusado é o único cujos commits com trailer tocam binários: `docs-site/docs/assets/demo.gif`, em 83279b6cd e 77715ed33.
- O digest publicado não foi reproduzido com Git 2.43 nem 2.51. Também falhou com as zlibs 1.2.11, 1.3 e 1.3.1, que geram a mesma saída entre si. O cálculo de controle, em um conjunto só com texto, confere.
- `git show --binary` grava o conteúdo comprimido do arquivo. O pino `core.loosecompression=1` fixa o nível, não a biblioteca que comprime.

### Constraints

- As identidades publicadas não mudam. Selos, atestações e specs encerradas as citam (ADR `2026-12-06-patch-rendering-full-index`).
- Uma nova forma de renderizar recebe uma nova versão. `show/2` e `show/3` continuam legíveis.
- A mudança altera uma decisão de ADR e tem ADR própria, `2026-12-31-binary-patches-named-by-blob`.

### Non-goals

- Migrar digests publicados.
- Conjuntos por intervalo explícito (`git diff --binary`), que a ADR atual trata como consulta histórica.
- Diferenças do algoritmo de diff de texto entre versões do Git.
- Remover o GIF ou reescrever o histórico.

## 2. Requirements

### Functional

- R1: Antes de escolher a solução, a causa é confirmada reproduzindo o digest publicado. A spec registra a versão do Git, a biblioteca de compressão e o trecho da saída que difere.
- R2: Todo digest novo identifica um binário pelos nomes completos dos blobs de origem e destino, sem o conteúdo comprimido. O mesmo commit gera o mesmo digest com bibliotecas de compressão diferentes.
- R3: Um conjunto publicado em `show/3` sem binários continua verificado como hoje, com a mesma identidade.
- R4: Um conjunto `show/3` com binários cujo digest não se reproduz não interrompe a indexação. O digest e a identidade publicados ficam, e o comando avisa que o conjunto não foi verificado, com a spec e os arquivos binários envolvidos.
- R5: R4 vale somente quando a lista ordenada de commits e os extremos conferem com o histórico e algum desses commits altera um binário. Nos demais casos, a divergência continua recusada.

### Non-functional

- R6: A indexação não ganha leitura de Git por spec no caminho normal. A busca por binários ocorre só depois de uma divergência.

### Security

- R7: Um digest adulterado em um conjunto só de texto continua recusado. Em um conjunto com binários, o aviso aparece também com `--quiet`, e nenhuma saída o apresenta como verificado.

### Compatibility

- R8: Índices publicados por versões anteriores continuam válidos. Um motor anterior recusa a nova versão de renderização com uma mensagem que a nomeia, ou a spec registra o que ele faz.

## 3. Technical Plan

### Affected areas

Renderização e verificação de patches na CLI, ADR e manual.

### Artifacts

- created: .pose/project/specs/2026-12-31-pose-patch-digest-ignores-local-compression.md
- created: .pose/project/adr/2026-12-31-binary-patches-named-by-blob.md
- created: .pose/knowledge/reports/2027-01-01-patch-digest-compression-library.md
- created: .pose/project/changelogs/unreleased/pose-patch-digest-ignores-local-compression.md
- created: pose-mcp/internal/cli/patch_binary_sets.go
- created: pose-mcp/internal/cli/patch_digest_compression_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: .pose/project/adr/2026-12-06-patch-rendering-full-index.md
- modified: pose-mcp/internal/cli/artifact_check_show3_round34_test.go
- modified: pose-mcp/internal/cli/change_set_streamed_digest_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/index_batched_reads_test.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- modified: pose-mcp/internal/cli/patch_compression_round31_test.go
- modified: pose-mcp/internal/cli/patch_inputs_test.go
- modified: pose-mcp/internal/cli/patch_origin_round33_test.go

### Delivery targets
- capability:patch-digest-ignores-local-compression module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

### API/contract changes

Novo valor de `diff_rendering`, `show/4`, no índice de integridade. Novo aviso para o conjunto não verificado.

### Data/storage changes

Nenhuma migração. Conjuntos novos usam `show/4` e os publicados mantêm sua versão.

### Technical risks

- **Verificação mais fraca:** R4 aceita sem verificar um digest que hoje é recusado. R5 e R7 limitam o alcance.
- **Outra dependência da máquina:** o texto do diff ainda depende do Git instalado.

## 4. Tasks

### Planning
- [x] Reproduzir o digest publicado e registrar R1
- [x] Decidir D2 e escrever a ADR

### Implementation
- [x] Criar a renderização `show/4` (R2, R8)
- [x] Tratar a divergência em conjuntos com binários (R4, R5, R7)

### Validation
- [x] Testar R2 com duas saídas de compressão diferentes para o mesmo commit
- [x] Indexar este repositório no contêiner em que a falha foi observada

## 5. Decisions

### Assumption A1
- Claim: o digest publicado diverge por causa da compressão do patch binário
- Status: verified
- Evidence: report:2027-01-01-patch-digest-compression-library
- Scope: conjuntos show/3 com binários
- Affects: R2, R4

### Decision D1
- Basis: R2, A1
- Minimal option: fixar mais uma opção de compressão no Git
- Selected option: renderizar sem `--binary`, mantendo `--full-index`
- Rationale: o Git grava os nomes completos dos blobs e a linha "Binary files differ"; os nomes já identificam o conteúdo e nenhuma opção fixa a biblioteca
- Consequences: nova versão `show/4`; em commits só de texto, a saída não deve mudar
- Falsifier: a causa medida em R1 não é a compressão

### Decision D2
- Basis: R4, R5, R7
- Minimal option: manter a recusa e exigir a indexação na máquina que publicou
- Selected option: manter o digest publicado com aviso de não verificado
- Rationale: decisão do mantenedor em 2026-12-31; os nomes dos commits já fixam o conteúdo, e a ADR atual faz o mesmo com `show/2`
- Consequences: muda a decisão 5 da ADR atual para um caso delimitado
- Falsifier: um conjunto adulterado que passe com aviso e chegue a um selo ou fechamento

## 6. Validation

### Strategy

Teste com um Git substituto que comprime de outra forma o mesmo blob. Testes negativos para R5 e R7 com digest e lista de commits adulterados. Indexação real em contêiner.

### Deterministic checks

#### Test
- Command: `pose validate --strict --module pose-mcp --report`
- Scope: pose-mcp
- Expected: nenhum check obrigatório falha

#### Security / Contract
- Command: `pose index --no-reuse`
- Scope: este repositório, em duas máquinas
- Expected: mesmas identidades, com aviso apenas para `pose-clean-activation-evidence`

### Execution log

2027-01-01 · R1. Calculei o digest de `pose-clean-activation-evidence` com o código do motor e Git 2.51, trocando só a biblioteca `libz.so.1`. A coluna central é o SHA-256 de `git show --binary --full-index --format= 77715ed33`, que contém apenas o patch desse commit.

| Biblioteca | Saída do commit | Digest publicado |
|---|---|---|
| zlib 1.2.11, 1.3, 1.3.1 | d2a3b00e | não confere |
| zlib-ng 2.1.5 | 5370b2ac | não confere |
| zlib-ng 2.2.5, 2.3.3 | 72780859 | confere |

A diferença está no bloco comprimido do GIF. As evidências do repositório trazem `go1.27.3-X:nodwarf5`, sufixo do Go empacotado pelo Fedora, que usa a zlib-ng no lugar da zlib. Versões diferentes da própria zlib-ng também divergem, então uma atualização da distribuição pode causar a mesma recusa na máquina de origem.

2027-01-01 · Implementação. Testes em `patch_digest_compression_test.go`: R2 compara dois níveis de compressão do mesmo blob, que mudam `show/3` e não mudam `show/4`; R3 e R6 verificam um conjunto de texto `show/3` sem leitura extra; R5 e R7 recusam digest adulterado em texto, em texto disfarçado por atributo local e em `show/4`; R4 passa pelos comandos `index`, `check`, `artifact-check` e `surface-check`, e pela leitura do grafo no `close`.

2027-01-01 · R4 neste repositório, em 107b02f81, com a zlib clássica do contêiner: `pose index --no-reuse` terminou com sucesso. Dos 777 conjuntos, nenhum foi removido, e só mudaram os das duas specs em andamento. Houve um aviso, para `pose-clean-activation-evidence` e `docs-site/docs/assets/demo.gif`.

2027-01-01 · R8. Um motor compilado de 9e3106e61 indexou com `--no-reuse` um repositório publicado em `show/4`. Ele calculou tudo de novo em `show/3`, sem mensagem: o conjunto de texto manteve a identidade, e o conjunto com binário recebeu outra. O motor novo, em seguida, manteve as identidades que encontrou.

2027-01-01 · `pose validate --strict --module pose-mcp --report` em 288da1aee, com a zlib clássica: 252 checks, 252 aprovados.

- self-review: at=2027-01-01T05:13:28Z session=same passes=3 findings=4 fixed=4 stop=clean

### Known gaps

- `pose roadmap-check` e a atualização do índice dentro de `pose validate` leem o mesmo grafo e não repetem o aviso. Nenhum deles apresenta o conjunto como verificado.
- Texto marcado como binário por atributo versionado (`-diff`, `binary`) também é comprimido em `show/3`. Um conjunto publicado assim ainda é recusado onde não se reproduz.
- Uma versão anterior do motor não conhece `show/4` (R8): as máquinas que publicam o índice precisam ser atualizadas juntas.
- A verificação em duas máquinas foi simulada em uma só, trocando a biblioteca de compressão.
- A versão exata da biblioteca na máquina que publicou não foi lida, só inferida da reprodução do digest.

## 7. Final Report

### Delivered scope

Renderização `show/4` para digests novos e conjuntos `show/3` com binários mantidos com aviso quando não se reproduzem. Falta a revisão separada.

### Follow-ups
