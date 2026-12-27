# Engine core

Core owns artifact identities and grammar, digest computation, the file
interface, preview journal entries and governed read metadata. Concrete
preview storage, publication checks and audits remain in the POSE adapter.
The file interface uses type parameters for previews and publication
expectations so it does not depend on the adapter.

Clock, Git and Processes expose separate effects. Native prepares raw-history
Git commands with repository redirects removed, lazy fetch and optional
locks disabled, and the C locale. Execution occurs only on Run or Output.

TestCoreDirection checks production imports across internal packages.
TestCoreEffects covers cancellation and inherited Git configuration.
See pose-engine-core-package-and-import-rule and
pose-capability-package-pilot-settings.
