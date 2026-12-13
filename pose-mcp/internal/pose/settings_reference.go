package pose

import (
	"fmt"
	"strings"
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
	b.WriteString("**Doc type:** Reference &nbsp;·&nbsp; **Applies to:** POSE 7.x (current stable)\n\n")
	b.WriteString("Project settings live in `.pose/policy/settings.json` (`.pose/governance/policy/settings.json` in layout 2) and are validated against the engine's registry. Read and change them with `pose settings`:\n\n")
	b.WriteString("```bash\npose settings                          # every key, its value and where it comes from\npose settings get <key>\npose settings set <key> <value>        # preview\npose settings set <key> <value> --apply\npose settings unset <key> --apply      # back to the default\n```\n\n")
	b.WriteString("An unknown key or an invalid value is reported by `pose check`. `pose settings` and `pose settings get` fail on an invalid value; most commands that read one fall back to the default, and each key below says whether its readers report it, or, for the keys whose readers stop on it instead, which commands fail.\n\n")
	b.WriteString("| Key | Default | Summary |\n|---|---|---|\n")
	defs := SettingDefinitions()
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

func settingKindText(def SettingDefinition) string {
	quoted := func(values []string) string {
		out := make([]string, len(values))
		for i, v := range values {
			out[i] = "`" + v + "`"
		}
		return strings.Join(out, ", ")
	}
	switch def.Kind {
	case SettingKindEnum:
		return "one of " + quoted(def.Allowed)
	case SettingKindInt:
		return "integer"
	case SettingKindEnumOrInt:
		return quoted(def.Allowed) + " or an integer"
	case SettingKindEnumOrPrefixed:
		return quoted(def.Allowed) + " or `" + def.Prefix + "<id>`"
	case SettingKindGlobs:
		return "JSON array of path globs"
	case SettingKindActivitySinks:
		return "JSON array of sinks"
	}
	return def.Kind
}

// settingAnchor is the heading anchor MkDocs gives "## `key`".
func settingAnchor(key string) string {
	return strings.ReplaceAll(key, ".", "")
}
