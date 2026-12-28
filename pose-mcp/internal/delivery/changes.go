package delivery

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

func ParseGitNameStatusNUL(raw []byte) ([]ObservedPath, error) {
	paths := []ObservedPath{}
	if len(raw) == 0 {
		return paths, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, fmt.Errorf("malformed Git NUL name-status output")
	}
	parts := bytes.Split(raw[:len(raw)-1], []byte{0})
	for i := 0; i < len(parts); {
		status := string(parts[i])
		i++
		if status == "" || i >= len(parts) || len(parts[i]) == 0 {
			return nil, fmt.Errorf("malformed Git NUL name-status record")
		}
		if !utf8.Valid(parts[i]) {
			return nil, fmt.Errorf("Git path cannot be represented as UTF-8: %q", parts[i])
		}
		path := filepath.ToSlash(string(parts[i]))
		i++
		var observed ObservedPath
		switch status {
		case "A":
			observed = ObservedPath{Action: "created", Path: path}
		case "M", "T":
			observed = ObservedPath{Action: "modified", Path: path}
		case "D":
			observed = ObservedPath{Action: "removed", Path: path}
		default:
			if !strings.HasPrefix(status, "R") {
				return nil, fmt.Errorf("unsupported Git change status %q", status)
			}
			rawScore := strings.TrimPrefix(status, "R")
			validScore := len(rawScore) > 0 && len(rawScore) <= 3
			for _, digit := range rawScore {
				if digit < '0' || digit > '9' {
					validScore = false
				}
			}
			score, err := strconv.Atoi(rawScore)
			if !validScore || err != nil || score < 0 || score > 100 || i >= len(parts) || len(parts[i]) == 0 {
				return nil, fmt.Errorf("malformed Git NUL rename record")
			}
			if !utf8.Valid(parts[i]) {
				return nil, fmt.Errorf("Git path cannot be represented as UTF-8: %q", parts[i])
			}
			observed = ObservedPath{Action: "renamed", OldPath: path, NewPath: filepath.ToSlash(string(parts[i]))}
			i++
		}
		paths = append(paths, observed)
	}
	sort.Slice(paths, func(i, j int) bool { return ObservedSortKey(paths[i]) < ObservedSortKey(paths[j]) })
	return paths, nil
}
func ObservedSortKey(path ObservedPath) string {
	return path.Action + "\x00" + path.Path + "\x00" + path.OldPath + "\x00" + path.NewPath
}
func ParseGitTrackedPaths(trackedRaw []byte) ([]string, error) {
	if len(trackedRaw) > 0 && trackedRaw[len(trackedRaw)-1] != 0 {
		return nil, fmt.Errorf("malformed Git tracked-path NUL framing")
	}
	tracked := []string{}
	if len(trackedRaw) == 0 {
		return tracked, nil
	}
	for _, item := range bytes.Split(trackedRaw[:len(trackedRaw)-1], []byte{0}) {
		if len(item) == 0 {
			return nil, fmt.Errorf("malformed Git tracked-path empty record")
		}
		if len(item) > 0 {
			if !utf8.Valid(item) {
				return nil, fmt.Errorf("Git path cannot be represented as UTF-8: %q", item)
			}
			tracked = append(tracked, filepath.ToSlash(string(item)))
		}
	}
	return tracked, nil
}
