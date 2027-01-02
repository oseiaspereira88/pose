package delegation

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
)

func ReviewAdapterEnvironment(a ReviewerAdapter, tmp, brief, notes string) ([]string, []string, error) {
	names := []string{"PATH", "LANG", "LC_ALL", "LC_CTYPE", "SYSTEMROOT", "WINDIR"}
	if a.Containment == nil {
		names = append(names, "HOME", "USERPROFILE")
	} else {
		names = append(names, a.Containment.Environment...)
	}
	values := map[string]string{}
	put := func(name, value string) {
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		values[name] = value
	}
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			put(name, value)
		}
	}
	secrets := []string{}
	if a.Containment != nil {
		for _, name := range a.Containment.Credentials {
			if value, ok := os.LookupEnv(name); ok && value != "" {
				if len(value) < 8 || len(value) > 64<<10 {
					return nil, nil, fmt.Errorf("authorized credential value has unsupported length")
				}
				if strings.Contains(brief, value) || strings.Contains(notes, value) {
					return nil, nil, fmt.Errorf("brief/notes contain an authorized credential; refusing execution")
				}
				put(name, value)
				secrets = append(secrets, value)
			}
		}
		values["HOME"] = tmp
		values["USERPROFILE"] = tmp
	}
	values["TMPDIR"] = tmp
	values["TMP"] = tmp
	values["TEMP"] = tmp
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, k := range keys {
		env = append(env, k+"="+values[k])
	}
	// Replace overlapping credentials longest first so no residual suffix leaks.
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	return env, secrets, nil
}
