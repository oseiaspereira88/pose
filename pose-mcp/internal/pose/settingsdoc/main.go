// Command settingsdoc writes the settings reference page from the engine's
// registry (spec pose-settings-reference-page R2).
package main

import (
	"fmt"
	"os"

	"github.com/harne8/pose-mcp/internal/pose"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: settingsdoc <output>")
		os.Exit(2)
	}
	if err := os.WriteFile(os.Args[1], []byte(pose.SettingsReferencePage()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
