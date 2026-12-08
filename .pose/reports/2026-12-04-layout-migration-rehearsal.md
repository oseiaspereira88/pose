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

## Resultado (2026-12-08, script endurecido)

Desde a rodada 16 (N7), o script falha num apply que falha (saída 3) ou que não publica `layout_version: 2` (4), numa regressão da verificação histórica (5) ou em achados diferentes (6). A verificação histórica é o `pose review verify` de cada spec `done`, antes e depois.

| Instância | Commit | Movimentos | Verificação histórica (antes → depois) | Achados do `check` | Resultado |
|---|---|---|---|---|---|
| pose-dist | `b1080cb4` | 56 | 444 de 530 → 444 de 530, 0 regressões | 79 → 79, iguais; index e check rc 0 | REHEARSAL PASSED |
| Harne8 | `1ff5f4eb` | 55 | 44 de 58 → 44 de 58, 0 regressões | 120 → 120, iguais; index e check rc 1 dos dois lados | REHEARSAL PASSED |

As specs `done` que não verificam já falhavam antes da migração (evidência anterior ao motor atual), e nenhuma passou a falhar depois. No Harne8, `index` e `check` seguem com rc 1 pelo limite abaixo, igual antes e depois. As passadas desta data acharam e corrigiram mais dois defeitos: a recusa de padrões do `.gitignore` pegava `.pose/starts/.*.lock` e `.pose/**/.*.[0-9]*.tmp`, cujo efeito os movimentos não mudam; e a comparação contava como diferença o número de commits do aviso de baseline, que os commits do próprio ensaio alteram.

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
