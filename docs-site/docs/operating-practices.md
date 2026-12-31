# Operating practices

<!-- Generated from operating-practices.json by go generate ./internal/scaffold -->

**Doc type:** Reference · **Applies to:** POSE development branch

## Finish or abandon a batch

`batch-finish` · `documented`

**When**

A review batch is open.

**Action**

Read `pose review batch status`. Use `finish` after integrating the batch. Use `finish --abandon` only after deciding to discard the batch and preserving work you need.

**Why**

An abandoned batch can lose unmerged work.

## Judge each finding

`batch-triage` · `documented`

**When**

A reviewer raises a concern.

**Action**

Reproduce it, compare the evidence with the requirement and record the reason for fixing or deferring it.

**Why**

A repeated opinion adds no evidence.

## Preserve approvals

`batch-order` · `documented`

**When**

Some members are approved and others need fixes.

**Action**

When closure is authorized, close eligible approved members before editing shared inputs for the others.

**Why**

A new input can invalidate a sealed approval.

## Attribute later fixes

`closed-followup` · `documented`

**When**

Work remains after a spec closes.

**Action**

Track the follow-up separately. Use the new scope for any required POSE-Spec trailer and omit the closed slug.

**Why**

Later changes need their own history.

## Prove a regression test

`mutation-witness` · `documented`

**When**

A test passes on the fix.

**Action**

In a disposable checkout, restore the specific defect and confirm the named assertion fails. Restore the fix and rerun.

**Why**

A build failure alone says nothing about the assertion.

## Resolve fixture identities

`fixture-identity` · `documented`

**When**

A test relies on a commit, digest or generated ID.

**Action**

Resolve it from the fixture after creation. Check that it names the intended object.

**Why**

A constant copied from another checkout may name a different object.

## Measure the path in use

`measure-path` · `documented`

**When**

Comparing latency or cost.

**Action**

Run the same entry point, flags and corpus. Record runtime routing, cold and warm samples and output equivalence.

**Why**

A helper benchmark may bypass the expensive step.

## Ask for a full inventory

`first-inventory` · `documented`

**When**

Preparing the first authorized review round.

**Action**

Request all findings in the first round, classified by severity, scope and evidence.

**Why**

Early classification exposes related fixes together.

## Check the need for a spec

`spec-need` · `diagnosed` · `internal/cli/suggest.go#cmdSuggestChanges`

**When**

Planning or changing scope.

**Action**

Run `pose suggest --changes` and check the requirement, public contract and security questions before committing.

**Why**

The path diagnostic identifies contract surfaces but still needs judgment.

## Protect generated indexes

`keep-indexes` · `documented`

**When**

A command can refresh the index.

**Action**

Use a disposable checkout for measurements. Inspect the diff and never restore `.pose/indexes` with checkout.

**Why**

Restoring a directory can discard someone else’s changes.
