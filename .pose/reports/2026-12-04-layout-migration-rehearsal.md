# Ensaio da migração de layout no pose-dist e no Harne8 (2026-12-04)

Evidência da R4 de `pose-instance-layout-migrator`.

## Como reproduzir

Com um motor compilado com a trava de prontidão liberada (`-ldflags "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=ready"`, instalado como `pose-ready`), o script [`2026-12-04-layout-migration-rehearsal.sh`](2026-12-04-layout-migration-rehearsal.sh) faz, num clone novo de cada instância:

1. `pose index` e commit, e `pose check --strict` (antes);
2. `pose migrate layout --dry-run --json` e `--apply --plan-digest`;
3. commit da migração, `pose index` e commit;
4. `pose check --strict` (depois);
5. a comparação dos achados, com os caminhos do layout 2 mapeados para o layout 1 e os tempos normalizados.

## Resultado

| Instância | Movimentos | Antes | Depois | Diferença |
|---|---|---|---|---|
| pose-dist | 47 | rc 0, 0 erros, 77 avisos | rc 0, 0 erros, 77 avisos | só a contagem de commits atrás do `HEAD` num aviso de capacidades (o ensaio acrescenta commits) |
| Harne8 | 45 | rc 1, 117 erros, 3 avisos | rc 1, 117 erros, 3 avisos | a mesma |

Os 117 erros do Harne8 existem antes e depois: o clone não tem as raízes e o submódulo que o wrapper `scripts/pose-cli-local.sh` fornece, e o `pose index` dele falha nos dois lados pelo mesmo motivo. A verificação histórica de cada escopo dá o mesmo resultado antes e depois da migração.

Dois defeitos foram achados e corrigidos pelo ensaio: a trava da guarda de escrita mudava a impressão digital de `transfers/` durante a própria migração; e a ligação de entrada `validation-results` do índice dependia do caminho do arquivo de resultados, que a migração move.
