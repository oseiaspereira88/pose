package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/harne8/pose-mcp/internal/core"
	pose "github.com/harne8/pose-mcp/internal/pose"
)

func cmdStorageCleanup(root string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cleanup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	restore := fs.Bool("restore", false, "")
	dry := fs.Bool("dry-run", false, "")
	apply := fs.Bool("apply", false, "")
	selected := fs.String("select", "", "")
	expected := fs.String("expect-plan", "", "")
	asJSON := fs.Bool("json", false, "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *dry && *apply || *apply != (*expected != "") || (*apply || *restore) && *selected == "" {
		return usageError(stderr, "pose storage cleanup [--select PATH] [--restore] [--dry-run | --apply --expect-plan DIGEST] [--json]")
	}
	preview := func() (pose.CleanupPlan, error) {
		if *restore {
			return pose.PlanCheckpointRestore(context.Background(), root, *selected, core.SystemClock().Now())
		}
		return pose.PlanStorageCleanup(context.Background(), root, *selected, core.SystemClock().Now())
	}
	p, err := preview()
	if err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	if *apply {
		// A replay after removal must verify the original receipt. It cannot
		// overwrite the diagnostic with caller-supplied, unverified data.
		replay := !*restore && p.Class == pose.StorageOperational && p.Reason == "checkpoint-absent"
		if !replay && (p.Digest != *expected || !p.Complete || p.Action != "archive" && p.Action != "quarantine" && p.Action != "restore") {
			writeContractLine(stderr, tr("Plan changed or blocked. Preview again.", "Plano alterado ou bloqueado. Gere nova prévia."))
			return 1
		}
		log := func(string) error { return nil }
		if !replay {
			_, cache, err := pose.OpenInstanceCache(root)
			if err != nil {
				writeContractLine(stderr, "storage cleanup: local log unavailable")
				return 1
			}
			defer cache.Close()
			log = cleanupDiagnostic(cache, p)
			if err := log("started"); err != nil {
				writeContractLine(stderr, "storage cleanup: local log unavailable")
				return 1
			}
		}
		store := pose.ProjectRead{Root: root}
		var failure string
		switch {
		case *restore:
			err = pose.RestoreStorageCheckpoint(context.Background(), store, *selected, *expected)
			failure = tr("Restore unconfirmed. Inspect the source and quarantine.", "Restauração não confirmada. Confira a origem e a quarentena.")
			p.Action = "restored"
		case replay || p.Action == "quarantine":
			err = pose.RecoverStorageCheckpoint(context.Background(), store, *selected, *expected)
			failure = tr("Checkpoint recovery not confirmed. Check the plan and quarantine.", "Recuperação não confirmada. Confira o plano e a quarentena.")
			p.Action = "quarantined"
			p.Digest = *expected
		default:
			to := path.Join(path.Dir(*selected), "archive", path.Base(*selected))
			operation := "reports-archive"
			if path.Dir(*selected) == pose.InstanceRel(root, "knowledge") {
				operation = "knowledge-archive"
			}
			check := func() error {
				current, err := preview()
				if err != nil || current != p {
					return errors.New("cleanup inputs changed under lock")
				}
				return nil
			}
			err = archiveRecordedChecked(root, filepath.Join(root, filepath.FromSlash(*selected)), filepath.Join(root, filepath.FromSlash(to)), operation, p.Object, check)
			failure = tr("Archive not confirmed. Inspect the relocation journal and retry the preview.", "Arquivo não confirmado. Consulte o journal de realocação e gere nova prévia.")
			p.Action = "archived"
		}
		if err != nil {
			if err := log("unconfirmed"); err != nil {
				writeContractLine(stderr, tr("Local diagnostic not updated.", "Diagnóstico local não atualizado."))
			}
			writeContractLine(stderr, failure)
			return 1
		}
		if err := log(p.Action); err != nil {
			writeContractLine(stderr, tr("Local diagnostic not updated.", "Diagnóstico local não atualizado."))
		}
	}
	if *asJSON {
		if json.NewEncoder(stdout).Encode(p) != nil {
			return 1
		}
	} else {
		out := render(stdout, stderr)
		out.Field("storage.cleanup.action", p.Action)
		out.Field("storage.cleanup.reason", p.Reason)
		out.Field("storage.cleanup.class", string(p.Class))
		out.Field("storage.cleanup.complete", fmt.Sprint(p.Complete))
		out.Field("storage.cleanup.logical_bytes", fmt.Sprint(p.Bytes))
		out.Field("storage.cleanup.net_recovered_bytes", "0")
		out.Field("storage.cleanup.plan_digest", p.Digest)
	}
	if p.Action == "block" {
		return 1
	}
	return 0
}

func cleanupDiagnostic(cache *os.Root, p pose.CleanupPlan) func(string) error {
	started := core.SystemClock().Now().UTC()
	var startedRecord []byte
	log := func(state string) error {
		// A single rotating diagnostic, never used for replay. The relocation
		// journal and its guard are authoritative and retained separately.
		item := map[string]string{"object": p.Object, "result": state}
		if state == "unconfirmed" {
			item["error"] = p.Action + "-unconfirmed"
		}
		data, err := json.Marshal(map[string]any{
			"schema_version": 1, "plan": p.Digest, "policy": p.Policy,
			"reason": p.Reason, "action": p.Action, "items": 1, "item": item,
			"started_at": started, "observed_at": core.SystemClock().Now().UTC(), "result": state,
		})
		if err != nil {
			return err
		}
		data = append(data, '\n')
		if err := pose.PublishCleanupDiagnostic(cache, data, startedRecord); err != nil {
			return err
		}
		startedRecord = data
		return nil
	}
	return log
}
