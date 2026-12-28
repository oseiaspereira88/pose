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

See pose-release-package and pose-package-manager-distribution. From the module
root run `go test ./internal/release` for TestReleaseRendering.

InspectInventory verifies the pending and archived copies of each fragment.
Inventory.Commit archives pending files, rechecks inputs and publishes the
receipt last. Inspect again after any interruption. Check.Gaps selects current
or historical inputs and reports conflicts with the queue and the event log.
The adapter owns protected reads, exclusive renames, relocation evidence and
the binding to Git. TestCutResume exercises recovery in a temporary directory.
