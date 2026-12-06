# Tempo do `pose index` antes e depois das leituras em lote (2026-12-04)

Evidência da R3 de `pose-index-batches-trailer-commit-reads`.

## Como reproduzir

A receita abaixo não fixa a revisão nem a build do motor novo. A medição de 2026-12-06 em `.pose/reports/2026-12-06-index-batched-reads-parity.md` fixa as duas (commit `790105e4`, com e sem as leituras em lote).

Três cópias do mesmo clone do pose-dist (o lote de revisão de 2026-12-04, HEAD `ed1fda75`, já indexado), na mesma máquina de 16 núcleos, uma depois da outra:

```sh
git -C <pose-dist> worktree add --detach <antes> e52c651e   # o commit anterior à spec
go build -o pose-before ./cmd/pose                           # em <antes>/pose-mcp
git clone <clone do lote> idx-before && cd idx-before && pose-before index
git clone <clone do lote> idx-new    && cd idx-new    && pose index --no-reuse && pose index
```

## Resultado

| Motor | Comando | Relógio | Saída |
|---|---|---|---|
| anterior à spec (`e52c651e`) | `pose index` | 313 s | rc 0 |
| desta spec e das seguintes | `pose index --no-reuse` (lê todo patch, em lotes) | 198 s | rc 0 |
| desta spec e das seguintes | `pose index` (mantém os digests publicados) | 59 s | rc 0 |

Os dois índices têm os mesmos 671 change sets com os mesmos `diff_digest`: as leituras em lote dão a cada commit os bytes da leitura avulsa.
