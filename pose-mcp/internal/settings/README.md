# Project settings

This package owns setting definitions, defaults, validation, aliases and
value resolution. It uses the Go standard library and the shared JSON checks
in internal/core/jsoncheck. It never reads files or contacts activity sinks.

Use SettingDefinitions for the inventory and LookupSetting with ParseSettingValue
for a proposed change. ProjectSettings.WithValue returns a modified copy.
Resolve reports the effective value and its source. Problems separates unknown
keys from invalid values. WithSource labels the layout-specific settings file.

The caller supplies the settings document. The POSE adapter still handles
confined file access, coordinated publication, repository observations and
batch membership. The CLI renders the results. Compatibility aliases in
internal/pose are temporary.

Origin specs include pose-settings-and-deferred-gates-mode,
pose-flow-policy-settings and pose-capability-package-pilot-settings.

Run `go test ./internal/settings` from the module root. Use
TestSettingsDefaultRoundtrip to check every registered default and
TestSettingsImportBoundary to diagnose a dependency on a transport.
