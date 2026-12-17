# Ensaio de escala do armazenamento

Em 17/12/2026, duas gerações independentes das quatro cargas geraram os mesmos commits sintéticos. A [medição agregada](scale.json) usa o motor de desenvolvimento em `aa18c75d2`. Os [limites candidatos](../../../../../scripts/pose-storage-budgets.json) foram definidos antes da comparação. A adoção dos orçamentos continua em revisão.

| Specs | Ativas (ms) | Lint individual (ms) | Lint global (ms) | Inventário (ms) | Pack Git (bytes) | Clone (ms) |
|---:|---:|---:|---:|---:|---:|---:|
| 100 | 10.4 | 16.6 | 24.8 | 24.8 | 36686 | 11.7 |
| 1000 | 18.6 | 47.4 | 111.1 | 59.8 | 372823 | 46.0 |
| 10000 | 90.7 | 329.0 | 956.9 | 341.2 | 3736441 | 372.1 |
| 50000 | 436.7 | 1831.5 | 5248.3 | 3188.8 | 18746585 | 1938.9 |

## Como reproduzir

Na raiz da distribuição, compile o CLI e passe o caminho absoluto ao harness em Linux com procfs e inotify.

```sh
go -C pose-mcp build -o /tmp/pose-storage-bench ./cmd/pose
python3 -B scripts/bench_governance.py storage --binary /tmp/pose-storage-bench --qualification
```

Omita `--qualification` para rodar 100 e 1.000 specs. O teste `TestStorageScale` da matriz executa o cenário curto em Linux. Ele injeta uma leitura indevida de transcripts, uma leitura interrompida, uma amostra incompleta e violações de latência e memória. Cada falha deve interromper a medição. Uma qualificação válida exige as quatro linhas e código de saída zero.

## O que foi medido

- A máquina de referência usa Linux x86-64, Ryzen 7 7700X, 32 GiB, Go 1.27 e tmpfs. Outras validações rodavam na mesma máquina. Use a mesma semente e o mesmo relógio de commit do protocolo. A carga mantém dez specs em andamento, varia a proporção ativa e inclui recusas, provas compartilhadas, registros de alteração e releases sintéticos. Esses registros auxiliares simulam custo de armazenamento. A equivalência de revisões reais ainda exige os ensaios de provas.
- Cada comando inicia um novo processo. A tabela usa p95 por posto mais próximo, o maior dos três tempos. O JSON registra a primeira execução, a mediana das demais, p50, desvio padrão, RSS máximo e contadores de leitura do Linux. O cache do sistema operacional permanece ativo. O cronômetro exclui a montagem do corpus.
- `specs --status in-progress` precisa retornar exatamente o conjunto esperado. `lint-spec` individual e `--all` precisam aprovar e conferir a quantidade de specs. O observador recusou acesso aos dados de qualquer transcript na descoberta e no lint individual. `storage status` compara as somas locais e do HEAD com os bytes emitidos pelo gerador.
- A coluna de clone é uma execução local com `--no-local`. O ensaio também verifica revisão, árvore e `git fsck`. O espaço alocado simultaneamente pela fonte e pela cópia é uma observação após a restauração. O pico transitório entre amostras continua sem medição. O pack corresponde a uma árvore sintética com um commit e textos repetitivos. Não extrapole compressão ou transferência para um projeto real.

## Descobertas

A primeira tentativa com 1.000 specs excedeu o teto de 12 segundos no lint global. A consulta de slugs para follow-ups percorria todas as specs para cada arquivo. O lint agora monta esse conjunto apenas quando necessário, uma vez por diretório durante a chamada. A nova medição preservou os vereditos e passou com o mesmo limite.

Ainda existe custo proporcional ao histórico. Com 50.000 specs o lint individual leu até 91843837 bytes pelo contador rchar, mesmo sem ler transcripts. A qualificação do catálogo por identidade continua necessária. Nenhuma medição autoriza remoção, migração ou expiração de artefatos.
