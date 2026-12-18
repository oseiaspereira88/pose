package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/pose"
)

func cmdStorageRetention(root string, args []string, stdout, stderr io.Writer) int {
	out := render(stdout, stderr)
	locale := cliLocaleValue()
	text := func(en, pt string) string { return cliText(locale, en, pt) }
	bad := func() int {
		out.Failure(text("Use pose storage retention [--profile essential|balanced|audit] [--scope spec:slug] [--json]", "Use pose storage retention [--profile essential|balanced|audit] [--scope spec:slug] [--json]"))
		return 2
	}
	var opt pose.RetentionOptions
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if seen[flag] {
			return bad()
		}
		seen[flag] = true
		switch flag {
		case "--json":
		case "--profile", "--scope":
			if i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return bad()
			}
			i++
			if flag == "--profile" {
				opt.Profile = args[i]
			} else {
				opt.Scope = args[i]
			}
		default:
			return bad()
		}
	}
	r, err := pose.StorageRetention(context.Background(), root, opt)
	if err != nil {
		out.Failure(err.Error())
		if errors.Is(err, pose.ErrRetentionProfile) {
			return 2
		}
		return 1
	}
	if seen["--json"] {
		if json.NewEncoder(stdout).Encode(r) != nil {
			return 1
		}
	} else {
		out.Section(text("Retention preview", "Simulação de retenção"))
		out.ContractLine(text("Read only. No profile adopted. All files stay protected.", "Somente leitura. Nenhum perfil adotado. Todos os arquivos permanecem protegidos."))
		out.Field("UTC", r.AsOf.Format(time.RFC3339))
		out.Field("policy", r.Source)
		out.Field("revision", r.Revision)
		out.Field("complete", strconv.FormatBool(r.Complete))
		if r.Scope != "" {
			out.Field("scope", r.Scope)
			if r.ScopeClosed != nil {
				out.Field("completed_at", r.ScopeClosed.Format(time.DateOnly))
			}
		}
		out.Field("references", r.ReferenceDigest)
		out.ContractLine(text("Minimum age from closure or verified run end. A later obligation can extend protection.", "Idade mínima a partir do fechamento ou do término verificado da execução. Uma obrigação posterior pode estender a proteção."))
		table := cliout.Table{Header: []string{text("Profile", "Perfil"), text("Evidence days", "Dias de provas"), text("Specs at minimum", "Specs no mínimo"), text("Log days", "Dias de logs"), text("Logs at minimum", "Logs no mínimo")}}
		for _, f := range r.Profiles {
			if f.Evidence.Days == nil {
				none := text("no expiry", "sem expiração")
				table.Rows = append(table.Rows, []string{f.Profile, none, "—", none, "—"})
			} else {
				table.Rows = append(table.Rows, []string{f.Profile, strconv.Itoa(*f.Evidence.Days), strconv.Itoa(f.Evidence.Reached), strconv.Itoa(*f.Logs.Days), strconv.Itoa(f.Logs.Reached)})
			}
		}
		out.Table(table)
		out.Field("suspended_specs", strconv.Itoa(r.Suspended))
		out.Field("unknown_clocks", strconv.Itoa(r.Unknown))
		out.Field("eligible_files", strconv.Itoa(r.Eligible))
		for _, reason := range r.Reasons {
			out.ContractLine(fmt.Sprintf("  %s · %s × %d  %s", reason.Kind, reason.Source, reason.Count, strings.Join(reason.Chain, " → ")))
		}
		var codes []string
		for code := range r.Losses {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			out.Field("loss."+code, strconv.Itoa(r.Losses[code]))
		}
		if !r.Complete {
			out.Hint(text("Partial counts. Check the reported sources and authorized project roots, then retry.", "Contagens parciais. Confira as fontes indicadas e as raízes autorizadas dos projetos antes de repetir."))
		}
		if opt.Scope == "" {
			out.ContractLine(text("For the reasons protecting one spec, add --scope spec:slug.", "Para ver o que protege uma spec, acrescente --scope spec:slug."))
		}
	}
	if !r.Complete {
		return 1
	}
	return 0
}
