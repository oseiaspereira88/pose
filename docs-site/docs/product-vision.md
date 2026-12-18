# Is POSE a fit for your team?

**Doc type:** Explanation &nbsp;·&nbsp; **Applies to:** POSE development branch · [compare with v7.4.1](command-compatibility.md)

Pick a recent change and close the agent's chat. Can a reviewer find the
decision that shaped the code, repeat the relevant checks and tell who still
needs to act? If the answer depends on finding the original author, try POSE
on the next change of that kind.

POSE is an **open-source engineering governance framework**. People, AI agents
and CI work from the same project rules in Git. The goal is to keep a change
understandable and verifiable as it moves between contributors and tools.

## What a passing test leaves open

In the [CSV export tutorial](quickstart.md), a customer export passes its
test. A maintainer still has to decide whether the audit file should include
inactive customers. Three records help the next reviewer.

| Record | What the reviewer can establish |
|---|---|
| Signed answer | The maintainer chose to include inactive customers. |
| Requirement trace | After POSE flagged the missing link, the author linked requirement `R1` to `TestCustomerExportWritesCSV`. |
| Test code and result | The test checked that the supplied values `a` and `b` became `a,b`. |

The export function receives a list. Who selected the customers? A reviewer
responsible for the whole export could ask for another test that starts with
one active and one inactive customer and checks that both reach the file.
That would extend the tutorial. Linking a test to a requirement makes its
coverage easier to inspect. The reviewer judges whether it is sufficient.

When policy calls for a sealed review, POSE fixes the material under review
and records the reviewer's judgment separately. The team chooses who can
review and how much independence is required. See [review and trust](review-and-trust.md).

## Start with the question you already have

| Question | First step |
|---|---|
| What did the last agent leave open? | [Inspect the effective policy](operate.md#inspect-before-adopting), run `pose state --attention` and follow each [obligation](obligations.md) to its source. Check for missing sources before trusting an empty list. |
| What should this feature do? | Use **Spec-Driven Development (SDD)** to define requirements and acceptance criteria. Check [readiness](concepts.md#spec-lifecycle) before starting. |
| Did CI actually check the affected module? | Compare the [validation matrix](concepts.md#validation-matrix) with the commands and results from the run. |
| Can review wait until the team is available? | On the development branch, compare [immediate and deferred review](review-and-trust.md#delivery-modes). Deferred work still needs a review decision under the applicable policy. |

For work that already has a governing spec, resume it. For a small task,
check the project's rules to see whether a spec is required. Teams moving
from [Spec Kit](migrate/spec-kit.md) or [OpenSpec](migrate/openspec.md) can
preview a one-way import, review the result and use POSE as the authority
for the spec's remaining lifecycle.

## Try one handoff before expanding

1. Choose a recurring review problem in one repository. Use a disposable
   checkout and one check the team already trusts.
2. Ask a second contributor to find the decision, rerun the check and name
   the next action using only the repository. Record where they needed help.
3. Compare the time spent reconstructing context with a similar past change.
   Count the effort to maintain the check, handle exceptions and review the
   evidence as well.

For a short-lived experiment with one author, keeping that policy current
may cost more than the handoff saves. Expand when the team sees a recurring
benefit and knows who will maintain the rules.

## What stays with your tools

Your issue tracker holds priorities. Your editor or agent produces the change.
CI runs checks in the environment you choose. POSE connects the decisions and
results to the work and applies the project's acceptance rules. Maintainers
remain responsible for deciding which risks to accept.

You can run POSE locally under Apache-2.0 without a Harne8 account. Harne8
can orchestrate work that uses POSE. Even [across projects](multiple-projects.md),
each project retains authority over its own work.

For future plans, see [product roadmaps](product-roadmaps.md). For the reasoning
behind this positioning, read the [maintainer analysis in Portuguese](https://github.com/oseiaspereira88/pose/blob/main/POSE-PRODUCT-VISION-AND-POSITIONING.md).
