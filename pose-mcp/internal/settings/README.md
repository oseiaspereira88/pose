# Project settings

This package owns setting definitions, defaults, validation, aliases and
value resolution. It uses the Go standard library and the shared JSON checks
in internal/core/jsoncheck. It never contacts activity sinks.

Use SettingDefinitions for the inventory and LookupSetting with ParseSettingValue
for a proposed change. ProjectSettings.WithValue returns a modified copy.
Resolve reports the effective value and its source. Problems separates unknown
keys from invalid values. WithSource labels the layout-specific settings file.

Reader.Load requests bytes from a confined reader, then resolves the source.
Decode checks duplicate keys, strict JSON and the schema version for both
reads and updates. DeferredGates calls its reader only in deferred mode.
It sorts the supplied member slice in place by creation date and slug.
Waiting is sorted by slug and the groups retain accumulation order.
Reader.MachineJobs uses the same operation view as the settings check.
Reader.ReviewGroupLimit returns the configured cap or the fallback with its diagnostic.
Disk.Replace uses the guarded update path for a complete document.
Disk.ReadRaw reads at most 1 MiB of settings through an instance directory
or a bounded virtual view. A native snapshot captures the checked bytes.
Disk.Update checks existing ancestors before taking the settings lock.
It rereads the file on conflicts, up to eight attempts, preserving the
permissions of an existing file. Its change function may run repeatedly.
The POSE adapter supplies layout resolution, directory handles, the lock,
conditional publication and the repository scan. The CLI renders the
results. Consumers import definitions, types and parsers directly from
internal/settings.

Origin specs include pose-settings-and-deferred-gates-mode,
pose-flow-policy-settings and pose-capability-package-pilot-settings.

Run `go test ./internal/settings` from the module root. Use
TestSettingsDefaultRoundtrip to check every registered default and
TestSettingsImportBoundary to diagnose a dependency on a transport.
TestSettingsAdapterSurface guards against reintroducing wrapper functions.
