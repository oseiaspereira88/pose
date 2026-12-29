package validate

import "strconv"

func DuplicateCheckID[M, D any](matrix Matrix[M, D], modules []Module) string {
	seen := map[string]bool{}
	for _, module := range modules {
		stack, checks, _ := Select(module, matrix, "", "")
		for _, check := range checks {
			if check.Program == "" {
				continue
			}
			id := module.Rel + "/" + stack + "/" + check.Name
			if seen[id] {
				return id
			}
			seen[id] = true
		}
	}
	return ""
}
func CarriedCheckIncomplete(outcome, severity string, check Check) string {
	switch outcome {
	case "pass", "fail", "error":
	default:
		return "has no known outcome"
	}
	want := check.Severity
	if want == "" {
		want = "required"
	}
	if severity != want {
		return "records severity " + strconv.Quote(severity) + " where the matrix declares " + want
	}
	return ""
}
