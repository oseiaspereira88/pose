package release

import (
	"errors"
	"sort"
)

// NextCycle refuses next unless the latest release is verified and older.
func NextCycle(next, latest string, verified bool) error {
	if !verified {
		return errors.New("latest release is not verified")
	}
	if CompareReleasePrecedence(latest, next) >= 0 {
		return errors.New("next version must be greater than latest verified release")
	}
	return nil
}

// Backfilled is what the working tree still holds of a tagged release.
type Backfilled struct {
	Version    string   `json:"version"`
	Archive    bool     `json:"archive"`
	Manifest   bool     `json:"manifest"`
	Confidence string   `json:"confidence"`
	Gaps       []string `json:"gaps"`
}

// Backfill inventories tags by precedence, importing no fact about them.
func Backfill(tags []string, archive, manifest func(version string) bool) []Backfilled {
	sort.Slice(tags, func(i, j int) bool { return CompareReleasePrecedence(tags[i], tags[j]) < 0 })
	rows := []Backfilled{}
	for _, tag := range tags {
		row := Backfilled{Version: tag, Confidence: "low", Gaps: []string{}}
		if row.Archive = archive(tag); row.Archive {
			row.Confidence = "medium"
		} else {
			row.Gaps = append(row.Gaps, "missing local fragment archive")
		}
		if row.Manifest = manifest(tag); row.Manifest {
			row.Confidence = "high"
		} else {
			row.Gaps = append(row.Gaps, "missing manifest; publication evidence not imported")
		}
		rows = append(rows, row)
	}
	return rows
}
