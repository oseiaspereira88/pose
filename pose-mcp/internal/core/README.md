# Engine core

Core owns artifact identities and grammar, digest computation, the file
interface, preview journal entries and governed read metadata. Concrete
preview storage, publication checks and audits remain in the POSE adapter.
The file interface uses type parameters for previews and publication
expectations so it does not depend on the adapter.

Clock, Git and Processes expose separate effects. Native prepares raw-history
Git commands with repository redirects removed, lazy fetch and optional
locks disabled, and the C locale. NewProcess and
NewProcessContext retain the caller's environment and arguments for
non-history commands. Callers configure the command before Run, Output,
CombinedOutput or Start. The caller of Start owns Wait or explicit release.
SystemClock and SystemProcesses expose native defaults through the narrow
interfaces. TestCoreWallClockBoundary checks direct wall clock reads as
well as method values, including files for other platforms.
TestCoreProcessConstruction checks adapters and capabilities on every
platform. The launch audit in internal/pose checks the program and arguments
at the point where the caller requests the command.

OperationResult is the one shape in which an interrupted operation says what it
did, what is pending and what it cannot know. StartLockOwner identifies the
process that holds a start.

CanonicalJSON is the one encoding digests are taken over. SpecFileSlug reads a
slug from a spec file name. SameRoot and PathWithin compare resolved paths.

ResidualDimensions and FollowupRoute describe a residual declaration that
more than one capability records.

SourceCoverage says what a read could not see and for which scope, so a
consumer asks whether the part it depends on was read instead of taking an
empty list as an answer.

AuditBudget tracks the remaining record, metadata and input limits across
roots during one serial verification. A refused charge preserves the budget.

TestCoreDirection checks production imports across internal packages.
TestCoreEffects covers cancellation and inherited Git configuration.
See pose-engine-core-package-and-import-rule and
pose-capability-package-pilot-settings.
