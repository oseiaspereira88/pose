package pose

import (
	"strings"

	specapi "github.com/harne8/pose-mcp/internal/specs"
)

type ResidualIdentity = specapi.ResidualIdentity

// The debt scanner stays free of the module path: its source is also read as a
// project-neutral template.
type residualCatalog = specapi.ResidualCatalog

var (
	debtCommitments   = specapi.DebtCommitments
	occurrenceID      = specapi.OccurrenceID
	unknownDimensions = specapi.UnknownDimensions
)

func mentionsDebt(body string, item TechDebtItem) bool {
	for _, token := range []string{item.ID, item.LegacyID, item.File, item.Component} {
		if token == "" {
			continue
		}
		rest := body
		for {
			before, after, found := strings.Cut(rest, token)
			if !found {
				break
			}
			const separators = " \t\r\n()[]{}<>,;:\"'`"
			left := before == "" && len(rest) == len(body) || len(before) > 0 && strings.IndexByte(separators, before[len(before)-1]) >= 0
			right := after == "" || strings.IndexByte(separators, after[0]) >= 0
			period := strings.HasPrefix(after, ".") && (len(after) == 1 || strings.IndexByte(separators, after[1]) >= 0)
			if left && (right || period) {
				return true
			}
			rest = after
		}
	}
	return false
}
