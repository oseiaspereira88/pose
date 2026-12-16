# Medição: identidades dos change sets sob a renderização show/3

Evidência da R4 da spec `pose-patch-rendering-full-index`.

## Como reproduzir

Um clone novo do pose-dist no commit `2ab209fe3518126785b0cf94060b6e51c34e038a`, com o motor compilado da árvore de trabalho que implementa a spec (Go 1.26.11, `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)`):

```sh
out=$(mktemp -d)   # fora do clone
git clone <pose-dist> "$out/repo" && cd "$out/repo"
git checkout --detach 2ab209fe3518126785b0cf94060b6e51c34e038a
cp .pose/indexes/delivery-integrity.json "$out/publicado.json"
pose index             # reuso normal
cp .pose/indexes/delivery-integrity.json "$out/reuso.json"
git restore --source=HEAD -- .pose/indexes   # volta ao publicado
pose index --no-reuse  # tudo renderizado de novo
cp .pose/indexes/delivery-integrity.json "$out/sem-reuso.json"
```

Cada execução parte do índice publicado no commit medido (a segunda não consome a saída da primeira). Os pares `id` e `diff_rendering` de `change_sets` em `reuso.json` e em `sem-reuso.json` são comparados com os de `publicado.json` (rodada 26, Patch10MeasureRecipe).

## Resultado

| Passo | Change sets | Identidades que mudaram | Avisos de deriva show/2 |
|---|---|---|---|
| publicado | 677 | — | — |
| `pose index` | 677 | 1 | — |
| `pose index --no-reuse` | 677 | 1 | 545 |

A única identidade que mudou é a de `pose-batch-review-checks-out-the-batch-head`: o change set ganhou um commit depois da publicação (o commit de índice, que leva o trailer dela), e por isso foi calculado de novo, já como `show/3` (regra 4 da ADR).

Sob `--no-reuse`, 545 dos change sets `show/2` não reproduzem mais o digest gravado: a abreviação automática do Git cresceu com o repositório. Eles ficam com o digest e a identidade gravados, e cada um gera um aviso. Sem esta mudança, cada um deles teria ganhado identidade nova.

## Adendo de 2026-12-07 (R5)

No HEAD do pose-dist, `pose artifact-check --spec pose-index-streamed-budget-follows-history` dava `cs-897d18ec0d78`, uma identidade calculada em `show/3`, enquanto o índice publicado dava `cs-7a0cd55fdeda` (`show/2`) para os mesmos nove commits. Com o `artifact-check` lendo o change set publicado de commits iguais, ele passa a dar `cs-7a0cd55fdeda`.
