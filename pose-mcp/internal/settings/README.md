# Project settings

This package owns setting definitions, defaults, validation, aliases and
value resolution. It uses the Go standard library and the shared JSON checks
in internal/core/jsoncheck. It performs no direct file access and never
contacts activity sinks.

Use SettingDefinitions for the inventory and LookupSetting with ParseSettingValue
for a proposed change. ProjectSettings.WithValue returns a modified copy.
Resolve reports the effective value and its source. Problems separates unknown
keys from invalid values. WithSource labels the layout-specific settings file.

Load requests bytes from a confined reader, then resolves the source.
Decode checks duplicate keys, strict JSON and the schema version for both
reads and updates. DeferredGates calls its reader only in deferred mode.
It sorts the supplied member slice in place by creation date and slug.
Waiting is sorted by slug and the groups retain accumulation order.
The POSE adapter handles confined file access, coordinated publication and
the repository scan. The CLI renders the results. Compatibility aliases in
internal/pose are temporary.

Origin specs include pose-settings-and-deferred-gates-mode,
pose-flow-policy-settings and pose-capability-package-pilot-settings.

Run `go test ./internal/settings` from the module root. Use
TestSettingsDefaultRoundtrip to check every registered default and
TestSettingsImportBoundary to diagnose a dependency on a transport.
