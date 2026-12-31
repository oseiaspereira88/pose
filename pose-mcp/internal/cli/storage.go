package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/pose"
)

func cmdStorage(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "cleanup" {
		return cmdStorageCleanup(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "retention" {
		return cmdStorageRetention(root, args[1:], stdout, stderr)
	}
	locale := cliLocaleValue()
	text := func(en, pt string) string { return cliText(locale, en, pt) }
	invalid := func() int {
		render(stdout, stderr).Failure(text("Invalid storage arguments. Run pose storage --help.", "Argumentos inválidos. Consulte pose storage --help."))
		return 2
	}
	if len(args) > 0 && args[0] == "disposition" {
		fs := flag.NewFlagSet("disposition", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		choice := fs.String("choice", "", "")
		source := fs.String("findings", "", "")
		dest := fs.String("destination", "", "")
		var expected string
		fs.Func("expect-plan", "", func(value string) error {
			if value == "" || expected != "" {
				return flag.ErrHelp
			}
			expected = value
			return nil
		})
		asJSON := fs.Bool("json", false, "")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
			return invalid()
		}
		plan, err := pose.PlanFindingsDisposition(root, *source, *choice, *dest)
		if err != nil {
			return invalid()
		}
		if expected != "" && expected != plan.PlanDigest {
			render(stdout, stderr).Failure(text("The disposition plan changed. Preview it again.", "O plano de disposição mudou. Gere outra prévia."))
			return 1
		}
		if *asJSON {
			if json.NewEncoder(stdout).Encode(plan) != nil {
				return 1
			}
		} else {
			out := render(stdout, stderr)
			out.Field("storage.disposition", plan.Choice)
			out.Field("storage.findings_digest", plan.FindingsDigest)
			out.Field("storage.plan_digest", plan.PlanDigest)
			if plan.Destination != "" {
				out.Field("storage.destination", plan.Destination)
				out.Field("storage.destination_digest", plan.DestinationDigest)
			}
			out.ContractLine(text("Plan only. Preserve the original findings.", "Somente plano. Preserve os achados originais."))
		}
		return 0
	}
	if len(args) == 0 || (args[0] != "status" && args[0] != "analyze") {
		return invalid()
	}
	opt := pose.StorageOptions{Analyze: args[0] == "analyze"}
	fs := flag.NewFlagSet("storage", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	fs.StringVar(&opt.Compare, "compare", "", "")
	if opt.Analyze {
		fs.IntVar(&opt.Limit, "limit", 50, "")
		fs.StringVar(&opt.Cursor, "cursor", "", "")
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || (opt.Analyze && opt.Limit < 1) {
		return invalid()
	}
	r, err := pose.InventoryStorage(context.Background(), root, opt)
	if err != nil {
		render(stdout, stderr).Failure(text("Check the commit ID and page size. Restart analysis if the cursor expired.", "Confira o commit e o tamanho da página. Reinicie a análise se o cursor expirou."))
		return 2
	}
	if *asJSON {
		if json.NewEncoder(stdout).Encode(r) != nil {
			return 1
		}
	} else {
		out := render(stdout, stderr)
		out.Field("storage.revision", r.Revision)
		out.Field("UTC", r.AsOf)
		out.Field("layout", strconv.Itoa(r.Layout))
		out.Field("complete", strconv.FormatBool(r.Complete))
		out.ContractLine(text("Read only. All artifacts remain protected. Sizes in bytes.", "Somente leitura. Todos os artefatos permanecem protegidos. Tamanhos em bytes."))
		table := cliout.Table{Header: []string{text("Source", "Origem"), text("Files", "Arquivos"), "Bytes"}}
		add := func(cells ...string) { table.Rows = append(table.Rows, cells) }
		row := func(name string, b pose.StorageBytes) {
			add(name, strconv.Itoa(b.Files), strconv.FormatInt(b.Bytes, 10))
		}
		row(text("Local paths", "Caminhos locais"), r.Logical)
		row(text("Directly under instance root", "Diretamente na raiz da instância"), r.Direct)
		if r.Unique != nil {
			row(text("Unique (hardlinks once)", "Únicos (hardlinks uma vez)"), *r.Unique)
		}
		if r.Allocated != nil {
			add(text("Allocated", "Alocados"), "-", strconv.FormatInt(*r.Allocated, 10))
		}
		if g := r.Git; g != nil {
			row("HEAD "+g.Head.Commit, g.Head.StorageBytes)
			if g.Compare != nil {
				row("Git "+g.Compare.Commit, g.Compare.StorageBytes)
			}
			row(text("Changed or untracked", "Alterados ou não versionados"), g.Changed)
			row(text("Ignored", "Ignorados"), g.Ignored)
			add(text("Deleted paths", "Caminhos removidos"), strconv.Itoa(g.Deleted), "-")
		}
		add(text("Non-regular entries skipped", "Entradas não regulares ignoradas"), strconv.Itoa(r.Skipped), "-")
		out.Table(table)
		family, paths := text("Family", "Família"), text("Paths", "Caminhos")
		table = cliout.Table{Header: []string{family, paths, text("Logical bytes", "Bytes lógicos")}}
		for _, f := range r.Families {
			row(f.Family, f.Logical)
		}
		out.Table(table)
		class := text("Initial class", "Classe inicial")
		table = cliout.Table{Header: []string{class, paths, text("Logical bytes", "Bytes lógicos")}}
		for _, c := range r.Classes {
			row(string(c.Class), c.Logical)
		}
		out.Table(table)
		if opt.Analyze {
			table = cliout.Table{Header: []string{family, paths, "Bytes", class, text("Type", "Tipo"), text("Producer", "Produtor"), text("Scope", "Escopo"), text("Days since closure", "Dias desde o fechamento")}}
			for _, d := range r.Details {
				add(d.Family, strconv.Itoa(d.Logical.Files), strconv.FormatInt(d.Logical.Bytes, 10), string(d.Custody.Class), d.Type, d.Producer, d.Scope, d.Cohort)
			}
			out.Table(table)
		}
		if r.Next != "" {
			out.Field("next_cursor", r.Next)
		}
		for _, issue := range r.Issues {
			out.Hint(fmt.Sprintf("storage.%s  %s", issue.Code, issue.Action))
		}
	}
	if !r.Complete {
		return 1
	}
	return 0
}
