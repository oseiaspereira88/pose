package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/harne8/pose-mcp/internal/pose"
)

func cmdStorage(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	text := func(en, pt string) string { return cliText(locale, en, pt) }
	invalid := func() int {
		render(stdout, stderr).Failure(text("Invalid storage arguments. Run pose storage --help.", "Argumentos inválidos. Consulte pose storage --help."))
		return 2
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
		fmt.Fprintf(stdout, "storage.revision=%s  UTC=%s  layout=%d  complete=%t\n", r.Revision, r.AsOf, r.Layout, r.Complete)
		fmt.Fprintln(stdout, text("Read only. All artifacts remain protected. Sizes in bytes.", "Somente leitura. Todos os artefatos permanecem protegidos. Tamanhos em bytes."))
		w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		row := func(name string, b pose.StorageBytes) { fmt.Fprintf(w, "%s\t%d\t%d\n", name, b.Files, b.Bytes) }
		fmt.Fprintln(w, text("Source\tFiles\tBytes", "Origem\tArquivos\tBytes"))
		row(text("Local paths", "Caminhos locais"), r.Logical)
		row(text("Directly under instance root", "Diretamente na raiz da instância"), r.Direct)
		if r.Unique != nil {
			row(text("Unique (hardlinks once)", "Únicos (hardlinks uma vez)"), *r.Unique)
		}
		if r.Allocated != nil {
			fmt.Fprintf(w, "%s\t-\t%d\n", text("Allocated", "Alocados"), *r.Allocated)
		}
		if g := r.Git; g != nil {
			row("HEAD "+g.Head.Commit, g.Head.StorageBytes)
			if g.Compare != nil {
				row("Git "+g.Compare.Commit, g.Compare.StorageBytes)
			}
			row(text("Changed or untracked", "Alterados ou não versionados"), g.Changed)
			row(text("Ignored", "Ignorados"), g.Ignored)
			fmt.Fprintf(w, "%s\t%d\t-\n", text("Deleted paths", "Caminhos removidos"), g.Deleted)
		}
		fmt.Fprintf(w, "%s\t%d\t-\n\n", text("Non-regular entries skipped", "Entradas não regulares ignoradas"), r.Skipped)
		fmt.Fprintln(w, text("Family\tPaths\tLogical bytes", "Família\tCaminhos\tBytes lógicos"))
		for _, f := range r.Families {
			row(f.Family, f.Logical)
		}
		if opt.Analyze {
			fmt.Fprintln(w, text("\nFamily\tPaths\tBytes\tType\tProducer\tScope\tDays since closure", "\nFamília\tCaminhos\tBytes\tTipo\tProdutor\tEscopo\tDias desde o fechamento"))
			for _, d := range r.Details {
				fmt.Fprintf(w, "%s\t%d\t%d\t%s\t%s\t%s\t%s\n", d.Family, d.Logical.Files, d.Logical.Bytes, d.Type, d.Producer, d.Scope, d.Cohort)
			}
		}
		if w.Flush() != nil {
			return 1
		}
		if r.Next != "" {
			fmt.Fprintf(stdout, "next_cursor=%s\n", r.Next)
		}
		for _, issue := range r.Issues {
			fmt.Fprintf(stderr, "storage.%s  %s\n", issue.Code, issue.Action)
		}
	}
	if !r.Complete {
		return 1
	}
	return 0
}
