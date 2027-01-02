package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	pose "github.com/harne8/pose-mcp/internal/pose"
)

// cleanupItemResult is an item of the plan and, after --apply, what it reached:
// pending means that no effect was attempted.
type cleanupItemResult struct {
	pose.CleanupItem
	Result string `json:"result,omitempty"`
}

type cleanupBatchJSON struct {
	pose.CleanupPlan
	Gaps    map[string]int           `json:"coverage_gaps,omitempty"`
	Classes []pose.StorageClassTotal `json:"classes"`
	Items   []cleanupItemResult      `json:"items"`
	Partial bool                     `json:"leftovers_partial,omitempty"`
	Result  string                   `json:"result,omitempty"`
}

// betweenCleanupItems is a test seam run before each item of a batch.
var betweenCleanupItems func(int)

func cmdStorageCleanupBatch(root string, apply bool, expected string, asJSON bool, stdout, stderr io.Writer) int {
	ctx := context.Background()
	batch, err := pose.PlanStorageCleanupBatch(ctx, root, core.SystemClock().Now())
	if err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	view := cleanupBatchJSON{CleanupPlan: batch.CleanupPlan, Gaps: batch.Gaps, Classes: batch.Classes, Partial: batch.LeftoversPartial}
	for _, item := range batch.Items {
		view.Items = append(view.Items, cleanupItemResult{CleanupItem: item})
	}
	code := 0
	if batch.Action == "block" {
		code = 1
	}
	if apply {
		if batch.Digest != expected || batch.Action != "batch" {
			writeContractLine(stderr, tr("Plan changed, blocked or empty. Preview again.", "Plano alterado, bloqueado ou vazio. Gere nova prévia."))
			return 1
		}
		if code = applyCleanupBatch(ctx, root, batch, &view, stderr); view.Result == "" {
			return code
		}
	}
	if asJSON {
		if json.NewEncoder(stdout).Encode(view) != nil {
			return 1
		}
		return code
	}
	out := render(stdout, stderr)
	out.Field("storage.cleanup.action", view.Action)
	out.Field("storage.cleanup.reason", view.Reason)
	out.Field("storage.cleanup.complete", fmt.Sprint(view.Complete))
	for _, gap := range slices.Sorted(maps.Keys(view.Gaps)) {
		out.Field("storage.cleanup.coverage_gap."+gap, fmt.Sprint(view.Gaps[gap]))
	}
	out.Field("storage.cleanup.logical_bytes", fmt.Sprint(view.Bytes))
	out.Field("storage.cleanup.net_recovered_bytes", fmt.Sprint(view.Recovered))
	out.Field("storage.cleanup.plan_digest", view.Digest)
	if view.Result != "" {
		out.Field("storage.cleanup.result", view.Result)
	}
	table := cliout.Table{Header: []string{tr("Candidate", "Candidato"), tr("Action", "Ação"), tr("Reason", "Motivo"), tr("Apply", "Aplicação"), "Bytes", tr("Result", "Resultado")}}
	kept, waiting := 0, 0
	for _, item := range view.Items {
		if item.Action == "keep" {
			kept++
			continue
		}
		if item.Reason == "incomplete-coverage" {
			waiting++
			continue
		}
		table.Rows = append(table.Rows, []string{item.Selection, item.Action, item.Reason, item.Apply, fmt.Sprint(item.Bytes), item.Result})
	}
	if len(table.Rows) > 0 {
		out.Table(table)
	}
	out.Field("storage.cleanup.kept_items", fmt.Sprint(kept))
	out.Field("storage.cleanup.items_waiting_for_coverage", fmt.Sprint(waiting))
	table = cliout.Table{Header: []string{tr("Class", "Classe"), tr("Files", "Arquivos"), "Bytes"}}
	for _, c := range view.Classes {
		table.Rows = append(table.Rows, []string{string(c.Class), fmt.Sprint(c.Logical.Files), fmt.Sprint(c.Logical.Bytes)})
	}
	out.Table(table)
	return code
}

// applyCleanupBatch runs the batch items in the plan's order and stops at the
// first one not confirmed. What was done stays recorded item by item, and a new
// preview offers what is left.
func applyCleanupBatch(ctx context.Context, root string, batch pose.CleanupBatch, view *cleanupBatchJSON, stderr io.Writer) int {
	_, cache, err := pose.OpenInstanceCache(root)
	if err != nil {
		writeContractLine(stderr, "storage cleanup: local log unavailable")
		return 1
	}
	defer cache.Close()
	var at []int
	steps := []cleanupStep{}
	for i, item := range batch.Items {
		if item.Apply == pose.CleanupByBatch {
			at = append(at, i)
			steps = append(steps, cleanupStep{Object: item.Object, Result: "pending"})
			view.Items[i].Result = "pending"
		}
	}
	record := cleanupRecord(cache, batch.CleanupPlan)
	if err := record("started", cleanupStep{}, steps); err != nil {
		writeContractLine(stderr, "storage cleanup: local log unavailable")
		return 1
	}
	view.Result, view.Recovered = "applied", 0
	logged := true
	for n, i := range at {
		if betweenCleanupItems != nil {
			betweenCleanupItems(n)
		}
		item := batch.Items[i]
		check := func() error { return batch.Confirm(ctx, root, item, core.SystemClock().Now()) }
		state, err := applyDocumentCleanup(root, item.Selection, item.Action, item.Object, check)
		if err != nil {
			steps[n].Result, steps[n].Error = "unconfirmed", state+"-unconfirmed"
			view.Items[i].Result, view.Result = "unconfirmed", "partial"
			writeContractLine(stderr, item.Selection+": "+err.Error())
			break
		}
		steps[n].Result, view.Items[i].Result = state, state
		view.Recovered += item.Recovered
		// A process stopped after this line left the item recorded.
		logged = record("started", cleanupStep{}, steps) == nil && logged
	}
	if record(view.Result, cleanupStep{}, steps) != nil || !logged {
		writeContractLine(stderr, tr("Local diagnostic not updated.", "Diagnóstico local não atualizado."))
	}
	if view.Result == "partial" {
		writeContractLine(stderr, tr("Batch stopped. Preview again to plan what is left.", "Lote interrompido. Gere nova prévia para planejar o restante."))
		return 1
	}
	return 0
}
