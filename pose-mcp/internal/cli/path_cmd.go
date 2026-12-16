package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdPath prints where the instance's layout keeps each .pose/ path, so a
// script or CI step reads through the resolver instead of spelling one
// layout (spec pose-instance-layout-switch R10). A reference is written in
// either layout's vocabulary; one outside .pose/ is printed as given.
func cmdPath(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	text := func(english, portuguese string) string { return cliText(locale, english, portuguese) }
	absolute := false
	refs := []string{}
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help":
			dispatchCommandHelp("path", nil, stdout, locale)
			return 0
		case arg == "--absolute":
			absolute = true
		case strings.HasPrefix(arg, "-"):
			render(stdout, stderr).Failure(fmt.Sprintf(text("pose path: unknown flag %s", "pose path: flag desconhecida %s"), arg))
			return 2
		default:
			refs = append(refs, arg)
		}
	}
	if len(refs) == 0 {
		render(stdout, stderr).Failure(text("pose path: name at least one .pose/ path, e.g. pose path .pose/specs", "pose path: informe ao menos um caminho de .pose/, por exemplo pose path .pose/specs"))
		return 2
	}
	for _, ref := range refs {
		if filepath.IsAbs(ref) {
			render(stdout, stderr).Failure(fmt.Sprintf(text("pose path: %s is absolute; name it relative to the project root", "pose path: %s é absoluto; informe-o relativo à raiz do projeto"), ref))
			return 2
		}
		// Either spelling names the same artifact.
		rel := posemodel.ResolveInstanceRef(root, posemodel.LayoutV1Path(filepath.ToSlash(ref)))
		if absolute {
			rel = filepath.Join(root, filepath.FromSlash(rel))
		}
		render(stdout, stderr).ContractLine(rel)
	}
	return 0
}
