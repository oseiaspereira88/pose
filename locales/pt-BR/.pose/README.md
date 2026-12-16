# `.pose/`: onde o POSE guarda os registros deste projeto

`.pose/project.json` declara o layout (`layout_version`). No layout 2, o
padrão, cada registro fica numa família por propósito:

| Família | Guarda | Quem edita |
|---|---|---|
| `project/` | specs, roadmaps, ADRs, capabilities, fragmentos de changelog, assessments | o time, pelos verbos do POSE |
| `governance/` | política, regras, workflows, templates, perfis de revisão, a matriz de validação e os metadados de módulo | o operador |
| `execution/` | trabalho retomável em curso: starts, pedidos de ação, planos de closeout, tentativas de revisão | o POSE |
| `evidence/` | prova append-only: bundles de revisão, atestações, conclusões, execuções, ledgers | o POSE |
| `delivery/` | releases e os resultados de validação que os selos citam | o POSE |
| `knowledge/` | memória entre sessões, relatórios, feedback, contribuições, estado do motor | o time e o POSE |
| `index/` | o conjunto publicado do índice e sua geração corrente | só `pose index` |
| `cache/` | tudo que se reconstrói; não versionado | o POSE |

`project.json`, `schema-version`, `LICENSE`, `NOTICE` e este arquivo ficam na
raiz. Um arquivo com o nome de um diretório do layout 1 (`specs`, `policy`, …)
é uma barreira que detém motores anteriores ao layout 2; deixe-o no lugar.

Uma instância ainda no layout 1 mantém os diretórios anteriores; `pose update`
a migra quando o plano é inequívoco, e `pose migrate layout` mostra o plano.

## Três percursos comuns

- **Começar uma mudança.** Escreva a spec em `project/specs/` (`pose new-spec`),
  siga `governance/workflows/feature.md` e as regras de `governance/rules/`;
  `pose start` registra o início em `execution/`.
- **Revisar e fechar.** O bundle, as atestações e as conclusões da revisão
  ficam em `evidence/`, o plano de closeout em `execution/closeout-plans/` e
  uma release em `delivery/releases/`.
- **Retomar o contexto.** Leia `knowledge/` para memória e relatórios e
  `index/` para os mapas gerados (`pose index` os reescreve; nunca os edite).

Um script pergunta a `pose path <ref>` onde um caminho fica em vez de
escrevê-lo, e assim lê qualquer layout.
