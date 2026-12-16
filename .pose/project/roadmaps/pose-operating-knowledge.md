---
slug: pose-operating-knowledge
status: draft
created_at: 2026-12-11
depends_on:
---

# Roadmap: Conhecimento de operação do POSE reaproveitável

**Outcome:** o que um agente experiente aprende operando o POSE passa a valer para qualquer agente, em qualquer projeto, desde o primeiro contato. O mais valioso vira comportamento ou diagnóstico do motor, porque aí ninguém precisa saber; o resto vira prática distribuída com ID; os scripts recorrentes viram verbos.

As lições vêm de rodadas reais de 2026-11 e 2026-12, em que perdas de horas (uma preparação de lote inteira sem evidência, selos recusados por ambiente, aprovações perdidas) vieram de detalhes que só um agente com muito contexto do motor conhecia.

## Milestone: engine-knows-it
- after:
- target_start: 2026-12-11
- target_due: 2027-01-15
- specs: pose-engine-diagnoses-operating-pitfalls

**Exit gate:** cada armadilha que custou uma rodada é diagnosticada pelo motor antes do custo, com a ação a tomar.

## Milestone: practices-distributed
- after: engine-knows-it
- target_start: 2027-01-04
- target_due: 2027-02-05
- specs: pose-operating-practices-catalog

**Exit gate:** as práticas têm ID, estado (documentada, diagnosticada, aplicada) e caminho de promoção; skills e workflows as citam pelo ID; um projeto recém-instalado as recebe pela distribuição.

## Milestone: scripts-become-verbs
- after: engine-knows-it
- target_start: 2027-01-04
- target_due: 2027-02-26
- specs: pose-operator-scripts-become-verbs

**Exit gate:** publicar, commitar sob uma spec e triar um lote a partir de arquivo são verbos do motor, sem scripts da sessão.

## Risk controls

- Um diagnóstico novo nunca bloqueia o que hoje passa sem antes ter um período advisory medido.
- Nenhuma prática específica de um ambiente de agente (shell, sandbox, CI de um projeto) entra no catálogo distribuído.
- Um verbo novo não esconde passos com efeito externo (push, publicação): ele os nomeia e pede o mesmo consentimento que os passos manuais pediam.
