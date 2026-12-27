# Release and changelog

ReadFragment and WriteFragment translate changelog fields and titles.
ChangelogPolicy selects categories and order. RenderReleaseNotes renders the
selected contracts and fragments. CompareReleasePrecedence orders versions.
ParseChecksums, HomebrewFormula and WinGetManifests render package metadata.

These functions do no I/O and cannot publish a release. The caller supplies
policy, contract declarations, checksums and verified source data. The CLI
owns flag handling and writes generated files. The store checks repository
state, tag bindings and publication evidence.

See pose-release-package and pose-package-manager-distribution. From the module
root run `go test ./internal/release` for TestReleaseRendering.
