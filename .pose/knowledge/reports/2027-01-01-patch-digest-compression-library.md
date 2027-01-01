# Digest de patch binário e biblioteca de compressão

Medição de 2027-01-01 para R1 de `pose-patch-digest-ignores-local-compression`.

O digest publicado de `pose-clean-activation-evidence` foi recalculado com o código do motor e Git 2.51.0, trocando só a `libz.so.1` por `LD_LIBRARY_PATH`. A coluna central é o SHA-256 da saída do commit 77715ed33.

| Biblioteca | Saída do commit | Digest publicado |
|---|---|---|
| zlib 1.2.11, 1.3, 1.3.1 (pacotes Ubuntu) | d2a3b00e | não confere |
| zlib-ng 2.1.5 | 5370b2ac | não confere |
| zlib-ng 2.2.5, 2.3.3 | 72780859 | confere |

A zlib-ng veio dos pacotes-fonte `zlib-ng` 0.5.1, 1.0.0 e 1.1.0 do PyPI, compilada com `./configure --zlib-compat`.

Para reproduzir a linha de cada biblioteca:

```bash
LD_LIBRARY_PATH=<dir da libz> git show --binary --full-index --format= 77715ed33 | sha256sum
```

O digest publicado é o SHA-256 dessa mesma saída para todos os commits do conjunto, na ordem do índice, com os argumentos de `patchShowArgs`.
