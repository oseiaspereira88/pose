---
slug: <feature-slug>
status: draft        # draft | in-progress | done | superseded | abandoned. blocked indica espera operacional
created_at: <created_at>
completed_at:        # carimbado na transição para status: done
supersedes:          # slug da spec substituída (quando aplicável)
depends_on:          # pré-requisitos, lista inline: outra-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # opcional, vínculos explícitos: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert
priority:            # inteiro >= 0 (menor = mais prioritário); preferência de ordem, não pré-requisito
components:          # opcional, lista inline separada por vírgula: módulos/componentes afetados (ex: mcp-server, cli) — usado pelo filtro `components` do `pose_list_specs`
task_type:           # opcional: feature | bugfix | refactor — chave de taskTypes em .pose/governance/policy/dor.json; escolhe as seções que a Definition of Ready exige (padrão: defaultTaskType)
surface:             # opcional: minimal | standard | full (padrão) — minimal remove Tasks e as seções derivadas do relatório; `pose specs facts <slug>` as deriva
delivers:            # refs tipadas opcionais: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: <feature-slug>

> Template único de spec POSE. Preencha as seções relevantes; remova as que não
> se aplicam. Mantenha a ordem: Intent → Requirements → Technical Plan →
> Tasks → Decisions → Validation → Final Report.
>
> **Ciclo de vida:** atualize `status` conforme avança (`draft` → `in-progress`
> → `done`). Ao concluir, rode o fluxo de fechamento (skill `pose-spec-closeout`):
> defina `status: done`, preencha `completed_at` e dê disposição a cada follow-up.

---

## 1. Intent

### Objetivo
<!-- O que esta feature entrega, em uma frase. -->

### Valor de negócio
<!-- Por que vale a pena agora. -->

### Restrições
<!-- Limites técnicos, prazo, compliance. -->

### Não-objetivos
<!-- O que explicitamente está fora de escopo. -->

---

## 2. Requirements

> Definition of Ready (gate de entrada): antes de `status: in-progress`, os
> requisitos funcionais devem ter **acceptance criteria com IDs estáveis**
> (`- R<N>: ...`). IDs publicados não são renumerados; critério removido é
> marcado como retirado. Verifique com `pose lint-spec <slug> --ready-check`.
>
> Forma EARS opcional: `- R1: When <gatilho>, the <sistema> shall <comportamento>.`
> Valide specs com opt-in EARS via `pose lint-spec <slug> --ears`.

### Funcionais
- R1: 

### Não-funcionais
- 

### Segurança
- 

### Compatibilidade
- 

---

## 3. Technical Plan

### Áreas afetadas
- 

### Artifacts
<!-- Declare paths exatos relativos ao projeto: created, modified, renamed
     (antigo -> novo), removed, ou uma entrada `none: <motivo>`. -->
- modified: caminho/do/arquivo

### Delivery targets
<!-- Quando `delivers` estiver preenchido, declare exatamente as mesmas refs.
     Profiles e evidenceClass vêm de validation-matrix.json. Deixe a seção
     vazia quando a spec não entrega nada tipado. Uma linha por alvo, por
     exemplo: surface:exemplo module:caminho/do/modulo profile:web-ui
     entrypoint:caminho/do/entrypoint-de-producao (como item "- " de lista). -->

### Mudanças de API/contrato
- 

### Mudanças de dados/armazenamento
- 

### Riscos técnicos
- 

---

## 4. Tasks

### Planejamento
- [ ] Confirmar intent
- [ ] Identificar módulos afetados

### Implementação
- [ ] Implementar incrementalmente

### Validação
- [ ] Executar checks obrigatórios

---

## 5. Decisions

> Seção opcional. Use quando a implementação envolver trade-offs ou alternativas.
> Para uma base material, mantenha nós estruturados `Premissa A<N>` e
> `Decisão D<N>` nesta seção e execute `pose lint-spec <slug> --design-check`
> (advisory).
> Só para uma premissa material, `Escopo de validade:` nomeia o contexto em que
> ela vale e `Gatilho de obsolescência: doc:<path>@<pin>` fixa o conteúdo contra o
> qual foi julgada; uma mudança nesse conteúdo projeta uma obrigação de julgamento
> `premise-stale`. Não há expiração por calendário, e premissas triviais não
> precisam de nenhum dos dois campos.
> Da mesma forma, uma decisão material pode acrescentar `Efeito esperado:` e
> `Verificação do falsificador: check:<module>/<check>`; um resultado indexado com
> falha nesse check projeta um candidato a reconsideração, nunca um veredito.
> Correções pequenas não precisam de nenhum dos dois.

```markdown
### Premissa A1
- Afirmação: uma premissa material
- Estado: unverified
- Evidência: contract:example
- Escopo: versão ou contexto delimitado
- Afeta: R1

### Decisão D1
- Base: R1, A1
- Opção mínima: manter o fluxo atual
- Opção selecionada: manter o fluxo atual
- Racional: motivo concreto
- Consequências: efeito durável
- Falsificador: condição que invalidaria a escolha
```

### Decisão <N>
- Data:
- Contexto:
- Opções consideradas:
- Decisão:
- Racional:
- Consequências:

---

## 6. Validation

### Estratégia
<!-- Como a feature será validada de ponta a ponta. -->

### Checks determinísticos

#### Test
- Comando:
- Escopo:
- Esperado:

#### Lint
- Comando:
- Escopo:
- Esperado:

#### Typecheck
- Comando:
- Escopo:
- Esperado:

#### Build
- Comando:
- Escopo:
- Esperado:

#### Segurança / Contrato
- Comando:
- Escopo:
- Esperado:

### Log de execução
- Data:
- Ambiente:
- Notas:

### Resumo de resultados
- Sucessos:
- Falhas:
- Avisos:

### Requirement trace
<!-- No closeout, um bullet por R-ID declarado (spec pose-requirement-evidence-traceability):
- R<N> [satisfied] <caso de verificação; refs estruturadas: check:<nome> test:<id> report:<arquivo> commit:<sha>>
- R<N> [satisfied] surface:<id> evidence:integration check:<reachability-check>
- R<N> [deferred-integration: spec:<slug-nao-terminal>] surface:<id>
- R<N> [waived: <motivo>]
- R<N> [withdrawn: <motivo>]
IDs ausentes ou órfãos falham `pose lint-spec --strict` em specs done. -->

### Gaps conhecidos
<!-- Limitações temporárias, checks bloqueados, validações postergadas. -->

---

## 7. Final Report

### Escopo entregue
<!-- O que foi implementado e o que ficou de fora intencionalmente. -->

### Arquivos e módulos alterados
- 

### Validação executada
- Comando:
- Resultado:

### Riscos residuais
- 

### Follow-ups

<!--
Um formato, um bullet por follow-up:

  - [<disposição>] <o que falta e por quê> (owner:@alias crit:low|medium|high review:YYYY-MM-DD)

O grupo de ownership é obrigatório em itens [open] e precisa ser a ÚLTIMA coisa
do bullet, entre parênteses. O bullet pode quebrar em linhas indentadas.
Ownership escrito de qualquer outro jeito — depois de um travessão, no meio da
frase, sem parênteses — é ignorado: o item fica sem dono, sem criticidade e sem
data de revisão, e nunca vence. `pose lint-spec` avisa quando encontra isso.

Disposições válidas:
  [open]                  backlog vivo sem spec dedicada (exige o grupo de ownership)
  [spawned: <slug>]       virou/alimentou uma nova spec
  [covered: <slug>]       já coberto por outra spec existente
  [duplicate: <slug>]     mesmo follow-up já triado em outra spec
  [done]                  resolvido direto, sem spec separada
  [wont-do: <motivo>]     descartado conscientemente

Quando a spec é marcada `status: done`, todo follow-up DEVE ter disposição —
`pose followups --open` agrega os abertos.
-->

- [open] 
