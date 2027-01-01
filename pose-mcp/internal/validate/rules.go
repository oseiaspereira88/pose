package validate

import (
	"fmt"
)

func CheckPaths[M, D any](matrix Matrix[M, D]) error {
	validate := func(scope string, checks []Check) error {
		for index, check := range checks {
			for field, path := range map[string]string{"fileExists": check.When.FileExists, "fileNotExists": check.When.FileNotExists} {
				if !ConfinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.%s must remain inside its module", scope, index, field)
				}
			}
			for i, path := range check.When.FileNotExistsAny {
				if !ConfinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.fileNotExistsAny[%d] must remain inside its module", scope, index, i)
				}
			}
		}
		return nil
	}
	for name, stack := range matrix.Stacks {
		if err := validate("stacks."+name, stack.Checks); err != nil {
			return err
		}
	}
	for name, override := range matrix.ModuleOverrides {
		if err := validate("moduleOverrides."+name, override.Checks); err != nil {
			return err
		}
	}
	return nil
}

func HasLegacyChecks[M, D any](matrix Matrix[M, D]) bool {
	for _, stack := range matrix.Stacks {
		for _, check := range stack.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	for _, override := range matrix.ModuleOverrides {
		for _, check := range override.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	return false
}
