# Tempo de `checkDeliveryContracts` antes e depois (2026-12-04)

Evidência da R2 de `pose-delivery-contracts-wait-localized`.

## Como reproduzir

Duas cópias do mesmo clone do pose-dist (o lote de revisão de 2026-12-04, HEAD `ed1fda75`, indexado), na mesma máquina, uma depois da outra:

```sh
git -C <pose-dist> worktree add --detach <antes> 24d66ca9^   # o commit anterior à spec
go build -o pose-before ./cmd/pose                           # em <antes>/pose-mcp
git clone <clone do lote> chk-before && cd chk-before && pose-before check --strict --timings
git clone <clone do lote> chk-new    && cd chk-new    && pose check --strict --timings && pose check --strict --timings
```

## Resultado

| Motor | Execução | `checkDeliveryContracts` | Avisos | Erros |
|---|---|---|---|---|
| anterior à spec | única | 88,6 s | 77 | 91 |
| atual | primeira (caches vazios) | 12,9 s | 77 | 0 |
| atual | segunda | 14,1 s | 77 | 0 |

Os 77 avisos são os mesmos, linha a linha. Os 91 erros do motor anterior não são da fase medida: são registros de runs de revisão gravados por motores posteriores ("unreadable witnessed run") e o fechamento de revisão que depende deles, que esse motor não sabe ler. A fase de contratos de entrega dá os mesmos achados nos dois motores.
