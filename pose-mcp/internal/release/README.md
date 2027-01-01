# Release and changelog

ReadFragment and WriteFragment translate changelog fields and titles.
ChangelogPolicy selects categories and order. RenderReleaseNotes renders the
selected contracts and fragments. CompareReleasePrecedence orders versions.
ParseChecksums, HomebrewFormula and WinGetManifests render package metadata.

GetChangelog accepts a resolved directory, a frontmatter parser and a read-only
interface for files and directory listings. It needs no project store.

Record checks the projected journal even for a replay. A new event requires
a fresh tag, evidence and manifest check before conditional publication.
The rendering functions do no I/O and cannot publish a release. The caller supplies
policy, contract declarations, checksums and verified source data. The CLI
owns flag handling and writes generated files. The store checks repository
state, tag bindings and publication evidence.

The model holds the policy, the manifest, the events and the projection.
ValidateReleaseManifestBytes checks a manifest against the fields it repeats.
Keys.Replay projects the events under the policy of the cut; the caller gives
the signature operations. Candidate.Gaps judges a cut with no tag and
Archive.Gaps the files it froze. Audit.Findings judges every governed cut and
tag in a fixed order, and Adoption.Witness tells a lost policy from one that
never was. CutState decides whether a cut can be withdrawn, NextCycle whether
the next one can open, and Backfill lists what is left of each tag.

Fragments reports the pending fragments, lists the done specs that owe one and
writes it. PreviewNotes renders the queue before any cut.

ReleaseChecks in internal/pose binds these rules to Git and the governed files.
Selection of cut members stays there: it reads specs, roadmaps and federation.

See pose-release-package and pose-package-manager-distribution. From the module
root run `go test ./internal/release` for TestReleaseRendering.

InspectInventory verifies the pending and archived copies of each fragment.
Inventory.Commit archives pending files, rechecks inputs and publishes the
receipt last. Inspect again after any interruption. Check.Gaps selects current
or historical inputs and reports conflicts with the queue and the event log.
The adapter owns protected reads, exclusive renames, relocation evidence and
the binding to Git. TestCutResume exercises recovery in a temporary directory.
