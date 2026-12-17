# Custo de publicação dos índices

## Decisão

Manter o descritor e as sete projeções versionadas. Nas quatro atualizações ensaiadas, só duas projeções mudaram por vez. Regravar essas duas e o descritor reduziu de 32 para 12 as substituições no checkout. Os bytes regravados caíram de 472.337 para 462.072 (2,2%). As árvores, os commits sintéticos e os pacotes Git permaneceram idênticos. A economia é de escrita local. O espaço ocupado pelo histórico continua igual.

A [spec do ensaio](../../../../project/specs/2026-12-17-pose-storage-index-publication-cost.md) preserva o formato, as cópias imutáveis e o contrato de leitura. A mudança não exige migração. Para revertê-la basta voltar ao publicador anterior.

## Base real

Entre `363843b4c^` (exclusivo) e `ab868ffb3` (inclusivo), 25 de 80 commits tinham trailer `POSE-Index:`, todos com assunto `chore(pose): index`. A soma do numstat foi de 94 alterações de arquivos, 61.644 linhas adicionadas e 38.507 removidas. Essa amostra começa na primeira ocorrência do trailer. O assunto identifica o tipo de commit, sem distinguir execução manual da automação.

Na revisão final da amostra, o descritor e as sete projeções somavam 24.182.077 bytes. Só `delivery-integrity.json` ocupava 20.975.380. O arquivo separado `task-map.json` tinha 7.226 bytes. Ele fica fora da geração e do cálculo. O grafo continha 9.166 declarações de artefatos, 21.684 arestas e 748 conjuntos de mudanças.

### Repetição depois de um commit de índice

Em um clone local de `ab868ffb3`, a primeira tentativa de otimizar apenas a escrita reproduziu uma causa adicional de crescimento. Só a revisão local mudou em 709 resoluções de dependências. Cada referência passava de `6aa14960c` para o commit que publicara o próprio índice. Mesmo com as mesmas entradas, o hash da projeção mudava e gerava outro descritor.

O motor agora conserva a revisão de origem quando o commit observado tem um só pai, o trailer confere, os caminhos pertencem ao índice e a reconstrução com a revisão do pai reproduz o descritor publicado inteiro. A comparação inclui os hashes de todos os arquivos e os vínculos de entrada. A resolução continua usando a revisão capturada. Referências externas e redirecionadas ficam fora da substituição.

Após a correção os nove SHA-256 do clone real conferiram, incluindo o de `task-map.json`. O leitor anterior confirmou `gen-ac08f772d296988b`. Os testes cobrem edição posterior, trailer ausente, incorreto ou misto e commit com caminho alheio. A amostra sintética abaixo isola as escritas parciais, sem dependências locais que produzam esse efeito.

## Cenários controlados

Em Linux, Git 2.56.0 e Go 1.27.3, comparei o motor de `ab868ffb3` ao publicador desta spec. A sequência é cumulativa. Cada medição Git começa depois do commit dos insumos e termina no commit exclusivo do índice. A coluna de escrita conta substituições pelo inode e pelo tempo de modificação, incluindo o descritor. O total de checkout inclui também arquivos inalterados.

| Cenário | Checkout (B) | Arquivos antes → depois | Escrita antes → depois (B) | Objetos novos | Objetos brutos (B) | Pack (B) | Linhas + / − |
|---|---:|---:|---:|---:|---:|---:|---:|
| Inicial | 6.758 | 8 → 8 | 6.758 → 6.758 | 11 | 7.643 | 3.111 | 263 / 0 |
| Entradas idênticas | 6.758 | 0 → 0 | 0 → 0 | 0 | 0 | 0 | 0 / 0 |
| Uma spec | 9.064 | 8 → 3 | 9.064 → 8.492 | 7 | 9.418 | 3.047 | 99 / 9 |
| Release publicada | 12.933 | 8 → 3 | 12.933 → 11.990 | 7 | 12.951 | 3.869 | 122 / 17 |
| Lote de 25 specs | 222.886 | 8 → 3 | 222.886 → 218.511 | 7 | 220.472 | 8.499 | 8.317 / 67 |
| Merge de duas branches | 227.454 | 8 → 3 | 227.454 → 223.079 | 7 | 225.114 | 9.907 | 189 / 9 |

O pack é autocontido, calculado duas vezes com uma thread, sem reutilizar deltas nem objetos compactados. Ele mede a representação desse conjunto de objetos. Um push real depende da negociação com o servidor. As medições excluem temporários, travas, I/O de leitura, blocos físicos e gerações ignoradas. Cada geração nova continua publicando a cópia imutável completa. Para evitar uma escrita, o motor verifica tipo, proprietário, permissões, número de links, tamanho e SHA-256, repetindo a conferência antes de trocar o descritor. Essa leitura adicional tem custo. O ensaio não mede ganho de latência.

## Alternativas e recuperação

Valores em bytes de conteúdo alterado antes da compressão. A última coluna soma blocos inéditos em relação ao passo anterior e um manifesto completo. Cada linha com primeiro byte do SHA-256 menor que 16 encerra um bloco. A reconstrução preserva até os espaços e quebras de linha.

| Cenário | Atual | Só descritor | Descritor e grafo de entrega | Blocos e manifesto |
|---|---:|---:|---:|---:|
| Inicial | 6.758 | 2.022 | 5.834 | 8.589 |
| Repetição | 0 | 0 | 0 | 0 |
| Uma spec | 8.492 | 2.022 | 7.848 | 8.934 |
| Release | 11.990 | 2.088 | 7.914 | 11.743 |
| Lote | 218.511 | 2.091 | 210.417 | 140.274 |
| Merge | 223.079 | 2.091 | 214.407 | 42.973 |

- **Só descritor falhou.** Em clone e worktree sem cache, os dois leitores recusaram a ausência do grafo de entrega. Sem as sete projeções o gerador também recusou perder a identidade dos conjuntos de mudanças. A falha preserva obrigações.
- **Descritor e grafo permitiram reconstrução no ensaio.** Depois de restaurar pelo Git somente o grafo, o motor regenerou as outras seis projeções byte a byte, inclusive a release com tag, manifesto e eventos. O leitor anterior validou o resultado. Em uma instalação real, restaure o conjunto completo da revisão correta em checkout limpo antes de executar `pose index --verify`. Preserve edições locais.
- **Particionamento varia com a carga.** Reduziu os bytes brutos do merge e ampliou o custo de uma spec. Faltam medições de objetos, pack, custo de leitura e compatibilidade para um formato desse tipo. Os números são simulações. Nenhuma alternativa recebeu autorização de adoção.

## Reprodução

Na raiz do POSE, use uma pasta temporária e o histórico completo. O script cria somente repositórios sintéticos, limita Git ao transporte local e usa evidência fictícia de publicação. O clone de referência serve para compilar o leitor anterior.

```sh
d=$(mktemp -d)
git clone --local . "$d/base"
git -C "$d/base" switch --detach ab868ffb3
go -C "$d/base/pose-mcp" build -o "$d/old" ./cmd/pose
go -C pose-mcp build -o "$d/new" ./cmd/pose
python3 -B scripts/bench_index_publication.py --binary "$d/old" > "$d/before.json"
python3 -B scripts/bench_index_publication.py --binary "$d/new" --reader "$d/old" --require-reuse > "$d/after.json"
jq 'map(del(.written,.files_written))' "$d/before.json" > "$d/reference.json"
jq 'map(del(.written,.files_written))' "$d/after.json" | diff - "$d/reference.json"
git log --format='%h %s' --grep='^POSE-Index:' 363843b4c^..ab868ffb3
```

O diff deve ficar vazio. O teste `TestStorageScale` inclui o cenário de publicação com o motor corrente na matriz Linux. O teste real de compatibilidade exige a execução adicional com `--reader`.
