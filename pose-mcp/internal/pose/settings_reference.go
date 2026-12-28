package pose

import (
	"fmt"
	"strings"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

//go:generate go run ./settingsdoc ../../../docs-site/docs/settings.md

// SettingsReferencePage is docs-site/docs/settings.md as the registry
// renders it: one section per key, in key order, with the kind, the accepted
// values, the minimum, the default and the reference text (spec
// pose-settings-reference-page R2).
func SettingsReferencePage() string {
	var b strings.Builder
	b.WriteString("<!-- Generated from the engine's settings registry by `go generate ./internal/pose`; edit pose-mcp/internal/pose/settings.go, not this page. -->\n\n")
	b.WriteString("# Settings\n\n")
	b.WriteString("**Doc type:** Reference &nbsp;·&nbsp; **Applies to:** POSE development · unavailable in v7.4.1\n\n")
	b.WriteString("Project settings live in `.pose/governance/policy/settings.json` (`.pose/policy/settings.json` in layout 1) and are validated against the engine's registry. Read and change them with `pose settings`:\n\n")
	b.WriteString("Inspect the source of the current value and preview the change.\n\n```bash\npose settings get machine.jobs\npose settings set machine.jobs 2\n```\n\nOnly after reviewing the preview, run `pose settings set machine.jobs 2 --apply`. Restore any previous override or use `pose settings unset machine.jobs --apply` to return to the default. An unknown key such as `machine.example` fails validation.\n\nSee [operations](operate.md) for adoption and [the CLI](cli.md) for overrides.\n\n")
	b.WriteString("An unknown key or an invalid value is reported by `pose check`. `pose settings` and `pose settings get` fail on an invalid value; most commands that read one fall back to the default, and each key below says whether its readers report it, or, for the keys whose readers stop on it instead, which commands fail.\n\n")
	b.WriteString("| Key | Default | Summary |\n|---|---|---|\n")
	defs := settingapi.SettingDefinitions()
	for _, def := range defs {
		// The page may say more than the one line `pose settings` lists
		// (batch round 32, N42).
		summary := def.DescriptionEN
		if def.PageSummaryEN != "" {
			summary = def.PageSummaryEN
		}
		fmt.Fprintf(&b, "| [`%s`](#%s) | `%s` | %s |\n", def.Key, settingAnchor(def.Key), def.Default, strings.NewReplacer("|", "\\|", "<", "&lt;", ">", "&gt;").Replace(summary))
	}
	for _, def := range defs {
		fmt.Fprintf(&b, "\n## `%s`\n\n", def.Key)
		fmt.Fprintf(&b, "- Kind: %s\n", settingKindText(def))
		fmt.Fprintf(&b, "- Default: `%s`\n", def.Default)
		if def.Min > 0 && strings.Contains(def.Kind, "int") {
			fmt.Fprintf(&b, "- Minimum: %d\n", def.Min)
		}
		b.WriteString("\n" + strings.TrimSpace(def.Reference) + "\n")
	}
	return b.String()
}

func settingKindText(def settingapi.SettingDefinition) string {
	quoted := func(values []string) string {
		out := make([]string, len(values))
		for i, v := range values {
			out[i] = "`" + v + "`"
		}
		return strings.Join(out, ", ")
	}
	switch def.Kind {
	case settingapi.SettingKindEnum:
		return "one of " + quoted(def.Allowed)
	case settingapi.SettingKindInt:
		return "integer"
	case settingapi.SettingKindEnumOrInt:
		return quoted(def.Allowed) + " or an integer"
	case settingapi.SettingKindEnumOrPrefixed:
		return quoted(def.Allowed) + " or `" + def.Prefix + "<id>`"
	case settingapi.SettingKindGlobs:
		return "JSON array of path globs"
	case settingapi.SettingKindActivitySinks:
		return "JSON array of sinks"
	}
	return def.Kind
}

// settingAnchor is the heading anchor MkDocs gives "## `key`".
func settingAnchor(key string) string {
	return strings.ReplaceAll(key, ".", "")
}
