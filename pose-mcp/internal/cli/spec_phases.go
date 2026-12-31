package cli

import (
	"encoding/json"
	"fmt"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"time"
)

func cmdPhaseStats(root string, args []string, stdout, stderr io.Writer) int {
	scope := "project"
	asJSON, selected := false, false
	for _, a := range args {
		if a == "--json" && !asJSON {
			asJSON = true
			continue
		}
		if selected || a == "" || a[0] == '-' {
			return usageError(stderr, "pose stats phases [project|spec:slug|roadmap:slug|milestone:slug/id] [--json]")
		}
		selected = true
		scope = a
	}
	report, err := pose.Phases(pose.Store{Root: root}).SpecPhases(scope)
	if err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	if asJSON {
		if json.NewEncoder(stdout).Encode(report) != nil {
			return 1
		}
		return 0
	}
	writeContractLine(stdout, fmt.Sprintf("scope=%s rounds=%d partial=%d spec_seconds=%v samples=%v", scope, report.Rounds, report.Partial, report.Seconds, report.Samples))
	for _, member := range report.External {
		writeContractLine(stdout, fmt.Sprintf("external=%s revision=%s scope=%s bundle=%s run=%s", member.Member, member.Revision, member.Scope, member.Bundle, member.Run))
	}
	for _, r := range report.Specs {
		writeContractLine(stdout, fmt.Sprintf("spec=%s rounds=%d partial=%t seconds=%v", r.Spec, r.Rounds, r.Partial, r.Seconds))
	}
	return 0
}

func cmdReadyMetric(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		return usageError(stderr, "pose activity mark-ready SLUG RFC3339")
	}
	at, err := time.Parse(time.RFC3339Nano, args[1])
	if err != nil {
		return usageError(stderr, "pose activity mark-ready SLUG RFC3339")
	}
	if err = pose.PhaseWrites(pose.Store{Root: root}).MarkImplementationReady(args[0], at); err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	writeContractLine(stdout, at.UTC().Format(time.RFC3339Nano))
	return 0
}
