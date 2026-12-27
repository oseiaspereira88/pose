package pose

import relcap "github.com/harne8/pose-mcp/internal/release"

type ChangelogFragment = relcap.ChangelogFragment
type Changelog = relcap.Changelog

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func stripHTMLComments(s string) string { return relcap.StripHTMLComments(s) }
