---
slug: pose-operating-practices-catalog
status: in-progress
created_at: 2026-12-11
completed_at:
supersedes:
depends_on: pose-engine-diagnoses-operating-pitfalls
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-operating-practices-catalog
---

# Spec: Catálogo distribuído de práticas de operação do POSE

## 1. Intent

### Goal

As práticas que tornam o uso do POSE eficiente ganham um catálogo com ID, estado e caminho de promoção, distribuído com o motor e citado pelas skills e workflows.

### Business value

Boa parte do bom uso do POSE está na memória de um agente: operar o lote sem perder aprovações, provar um teste contra o defeito, medir o caminho que a ferramenta usa, pedir ao revisor o inventário completo. Outro agente, noutra sessão ou noutro projeto, recomeça do zero.

### Constraints

O catálogo é a fonte; skills e workflows citam IDs em vez de copiar texto. Cada prática tem um estado: `documented`, `diagnosed` (o motor avisa) ou `enforced` (o motor faz). Uma prática diagnosticada ou aplicada aponta para o diagnóstico ou comportamento do motor que a cobre. Páginas em inglês e pt-BR, com o teste de paridade existente.

### Non-goals

Práticas de um ambiente de agente específico. Substituir o manual.

## 2. Requirements

- R1: Um catálogo distribuído lista cada prática com ID, título, quando se aplica, o que fazer, por quê, o estado e a referência do motor quando o estado não é `documented`. Primeiras entradas: operar o lote (finish e abandon, triagem pelo mérito, fechar aprovadas antes de corrigir, corrigir follow-ups de spec fechada depois do close sem o trailer dela); provar um teste contra o defeito (mutação); não fixar identificadores resolvidos em fixtures; medir o caminho que a ferramenta usa; pedir ao revisor o inventário completo e a classificação na primeira rodada; necessidade de spec; não restaurar `.pose/indexes` por checkout.
- R2: Uma página do docs-site é gerada do catálogo, e um teste reprova quando ela fica para trás ou quando uma prática `diagnosed` ou `enforced` aponta para algo que o motor não tem.
- R3: As skills de feature, bugfix, review e closeout citam as práticas pelo ID, nos passos em que se aplicam.
- R4: A skill `pose-knowledge` registra uma lição nova como candidata a prática, e a skill `pose-recurrence-escalation` diz quando uma prática sobe de estado.

## 3. Technical Plan

Catálogo como arquivo estruturado do pose-dist, gerador junto ao do scaffold, testes no pacote do scaffold.

### Artifacts
- created: .pose/execution/starts/pose-operating-practices-catalog.json
- created: .pose/governance/rules/operating-practices.json
- created: pose-mcp/internal/scaffold/dist/.pose/rules/operating-practices.json
- created: pose-mcp/internal/scaffold/practices/catalog.go
- created: pose-mcp/internal/scaffold/practices_test.go
- created: docs-site/docs/operating-practices.md
- created: docs-site/docs/operating-practices.pt-BR.md
- modified: docs-site/mkdocs.yml
- modified: pose-mcp/internal/scaffold/gen/main.go
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/cli_surface_test.go
- modified: .agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-feature/SKILL.md
- modified: .agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-bugfix/SKILL.md
- modified: .agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-review/SKILL.md
- modified: .agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-spec-closeout/SKILL.md
- modified: .agents/skills/pose-knowledge/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-knowledge/SKILL.md
- modified: .agents/skills/pose-recurrence-escalation/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: .pose/governance/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/feature.md
- modified: .pose/governance/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/bugfix.md
- modified: .pose/governance/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/review.md
- modified: locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-knowledge/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-knowledge/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: locales/pt-BR/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/feature.md
- modified: locales/pt-BR/.pose/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/bugfix.md
- modified: locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/review.md

### Delivery targets

- capability:pose-operating-practices-catalog module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/scaffold/gen/main.go

## 4. Tasks

- [x] Catálogo e primeiras práticas (R1)
- [x] Página gerada e testes (R2)
- [x] Citações nas skills (R3)
- [x] Caminho de promoção (R4)

## 5. Decisions
- D1: IDs estáveis em vez de texto copiado, para que uma prática promovida mude num só lugar.

## 6. Validation

### Strategy
Teste de drift da página, de paridade EN/pt-BR e de referência das práticas promovidas; mutação que remove a referência do motor reprova.

### Requirement trace

- R1 [satisfied] test:TestOperatingPracticesPagesMatchCatalog
- R2 [satisfied] test:TestOperatingPracticesPagesMatchCatalog, test:TestOperatingPracticesRejectMissingReferencesAndTranslation
- R3 [satisfied] test:TestOperatingPracticesSkillReferences, test:TestSkillLocaleParity
- R4 [satisfied] test:TestOperatingPracticesSkillReferences

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, para reaproveitar em outros agentes e projetos as noções de uso do POSE aprendidas nas rodadas de revisão.
- 2026-12-27. As dez práticas em dois idiomas geram duas páginas e seguem na distribuição. Testes rejeitaram ausência de tradução e referências inválidas nos estados promovidos. As seis skills e três workflows usam os mesmos IDs nos dois idiomas.
- A rotina de paridade ainda lia o dispatcher anterior à 08.03. Ajustada em 224930be1. O gerador recuperou 205 linhas da fonte do manual não sincronizadas na base. A tradução voltou a cobrir sete seções ausentes. A instalação em fixture revelou referências a ADRs do projeto não distribuídos. Links agora apontam para os arquivos em b080b4a4.
- Passaram os 15 testes de scaffold, vet, build e skills-check --strict (24 skills). Instalações em dois repositórios temporários com --skip-mcp em en e pt-BR passaram no gate estrito e receberam catálogo idêntico à fonte por cmp.
