package delegation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ReadHistory retains unreadable places as losses and keeps the deterministic
// (started, ID) order across private, project and legacy locations.
func ReadHistory[R any](dirs []func() (string, error), read func(string) ([]byte, error), valid func(R, string) bool, bind func(*R, string, string), key func(R) (string, string)) ([]R, []string) {
	var runs []R
	var lost []string
	for _, place := range dirs {
		dir, err := place()
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				lost = append(lost, "task runs: "+err.Error())
			}
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			lost = append(lost, "task runs: "+err.Error())
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".json") || !e.Type().IsRegular() {
				continue
			}
			raw, err := read(filepath.Join(dir, name))
			if err != nil {
				lost = append(lost, name+" ("+err.Error()+")")
				continue
			}
			var run R
			if json.Unmarshal(raw, &run) != nil || !valid(run, name) {
				lost = append(lost, name+" (not a task run)")
				continue
			}
			bind(&run, filepath.Join(dir, name), dir)
			runs = append(runs, run)
		}
	}
	sort.Slice(runs, func(i, j int) bool {
		ti, idI := key(runs[i])
		tj, idJ := key(runs[j])
		if ti != tj {
			return ti < tj
		}
		return idI < idJ
	})
	return runs, lost
}

// FindContinuation returns the last matching predecessor and the first
// recorded successor. A replay must reuse that successor before budgeting.
func FindContinuation[R any](runs []R, id string, identity, continues func(R) string) (prior, existing *R) {
	for i := range runs {
		if identity(runs[i]) == id {
			prior = &runs[i]
		}
	}
	if prior == nil {
		return nil, nil
	}
	for i := range runs {
		if continues(runs[i]) == id {
			return prior, &runs[i]
		}
	}
	return prior, nil
}
