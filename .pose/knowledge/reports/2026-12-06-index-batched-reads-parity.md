# Paridade de publicação das leituras em lote do índice

Evidência para a spec `pose-index-batches-trailer-commit-reads` (revisão em lote, rodada 6, publication-parity-evidence).

## O que se compara

O mesmo motor, no commit `790105e411a43de3182edb090ac43330da251483`, em duas builds: a publicada, com as leituras em lote, e um controle em que as duas funções de lote retornam vazio (`readBatchedPatches` não lê nada e `batchedCommitNameStatus` devolve um mapa vazio). Assim todo commit é lido sozinho, o caminho de antes da spec. A única diferença entre as builds é essa. Cada uma roda `pose index --no-reuse` num clone próprio do mesmo commit `790105e4`.

Uma primeira comparação, contra o motor anterior à spec (`e52c651e`), não isolava a mudança: entre os dois commits entraram outras specs (linha de base de histórico, campo `relocations` na geração), e o índice publicado difere por elas.

## Como reproduzir

```sh
out=$(mktemp -d)          # fora de qualquer clone
git clone -q --no-checkout <pose-dist> "$out/eng" && git -C "$out/eng" checkout -q 790105e4
(cd "$out/eng/pose-mcp" && go build -o "$out/pose-batched" ./cmd/pose)
# controle: no início de readBatchedPatches, `return`; no início de
# batchedCommitNameStatus, `return map[string][]byte{}`
(cd "$out/eng/pose-mcp" && go build -o "$out/pose-per-commit" ./cmd/pose)
for x in batched per-commit; do
  git clone -q <pose-dist> "$out/in-$x" && git -C "$out/in-$x" checkout -q 790105e4
  (cd "$out/in-$x" && "$out/pose-$x" index --no-reuse)
done
diff -r -q "$out/in-batched/.pose/indexes" "$out/in-per-commit/.pose/indexes"
```

Go 1.26.11, `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)` nem `POSE_DEFAULT_PROJECT_ID`, máquina de 16 núcleos.

## Resultado

| Build | `pose index --no-reuse` | Saída |
|---|---|---|
| leituras em lote | 197 s | rc 0 |
| leituras por commit (controle) | 457 s | rc 0 |

`diff -r -q` dos dois `.pose/indexes`: nenhum arquivo difere, incluindo `generation.json` (mesmo `generation_id`) e `delivery-integrity.json`.
