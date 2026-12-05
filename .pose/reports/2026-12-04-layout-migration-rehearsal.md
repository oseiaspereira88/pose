# Ensaio da migração de layout no pose-dist e no Harne8 (2026-12-04)

Evidência da R4 de `pose-instance-layout-migrator`.

## Como reproduzir

Compile o motor com a trava de prontidão liberada:

```sh
cd pose-mcp && go build -ldflags "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=ready" -o pose-ready ./cmd/pose
```

Depois rode, para cada instância, o script [`2026-12-04-layout-migration-rehearsal.sh`](2026-12-04-layout-migration-rehearsal.sh): `bash 2026-12-04-layout-migration-rehearsal.sh <pose-ready> <nome> <repositório> [diretório]`. O script não depende de nada desta máquina. Num clone novo, ele faz:

1. `pose index` e commit, e `pose check --strict` (antes);
2. `pose migrate layout --dry-run --json` e `--apply --plan-digest`;
3. commit da migração, `pose index` e commit;
4. `pose check --strict` (depois);
5. a comparação dos achados, com os caminhos do layout 2 levados de volta ao layout 1 pelo próprio plano e os tempos normalizados.

As saídas brutas (`check-before.txt`, `check-after.txt`, `plan.json`, `apply.txt`, `summary.txt`) ficam em `<diretório>/<nome>-out/`.

## Resultado (2026-12-05)

| Instância | Commit | Movimentos | Antes | Depois | Diferença |
|---|---|---|---|---|---|
| pose-dist | `9b853e36` | 56 | index e check rc 0, 77 avisos | index e check rc 0, 77 avisos | só a contagem de commits atrás do `HEAD` num aviso de capacidades (o ensaio acrescenta commits) |
| Harne8 | `ad47ae80` | 55 | index e check rc 1, 120 achados | index e check rc 1, 120 achados | a mesma |

No Harne8, os achados de antes e de depois são os mesmos, mas não estão verdes. O clone não tem as raízes de projeto nem o submódulo que o wrapper `scripts/pose-cli-local.sh` fornece, então `pose index` e `pose check` falham pelo mesmo motivo nos dois lados. A migração não muda nenhum desses achados. Um ensaio verde do Harne8 precisa rodar pelo wrapper, com a build da revisão fixada; ele fica como limite aceito da spec até a spec `pose-instance-layout-switch`, que migra o Harne8 de fato (R6).

Os ensaios acharam e corrigiram estes defeitos:
- a trava da guarda de escrita mudava a impressão digital de `transfers/` durante a própria migração;
- a ligação de entrada `validation-results` do índice dependia do caminho do arquivo de resultados, que a migração move;
- as regras do `.gitignore` não acompanhavam os movimentos.
