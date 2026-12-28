package delegation

import (
	"fmt"
	"strings"
	"time"
)

const (
	StartBound  = 150 * time.Second
	StatusBound = 30 * time.Second
	WaitMax     = 300 * time.Second
	WaitDefault = 30 * time.Second
)

type Request struct {
	Purpose        string `json:"purpose"`
	Target         string `json:"target"`
	Agent          string `json:"agent"`
	Reason         string `json:"reason"`
	Label          string `json:"label"`
	Lead           string `json:"lead"`
	Run            string `json:"run"`
	To             string `json:"to"`
	TimeoutSeconds *int   `json:"timeout_seconds"`
	Apply          bool   `json:"apply"`
}

func (a Request) Bounds(name string) (time.Duration, time.Duration, error) {
	if a.TimeoutSeconds != nil && (*a.TimeoutSeconds < 1 || *a.TimeoutSeconds > int(WaitMax/time.Second)) {
		return 0, 0, fmt.Errorf("%s: timeout_seconds must be from 1 to %d", name, int(WaitMax/time.Second))
	}
	wait := WaitDefault
	if a.TimeoutSeconds != nil {
		wait = time.Duration(*a.TimeoutSeconds) * time.Second
	}
	// One deadline per call, shared by every subprocess it runs, chosen by
	// the operation: an argument it does not take changes nothing (review
	// rounds 1 and 2, B05).
	bound := StatusBound
	switch name {
	case "pose_delegate_wait":
		bound = wait + StatusBound
	case "pose_delegate_start", "pose_delegate_resume", "pose_delegate_handoff":
		if a.Apply {
			bound = StartBound
		}
	}
	return wait, bound, nil
}
func (a Request) ValidateValues(name string) error {
	for field, value := range map[string]string{"purpose": a.Purpose, "target": a.Target, "agent": a.Agent, "reason": a.Reason, "label": a.Label, "lead": a.Lead, "run": a.Run, "to": a.To} {
		if strings.HasPrefix(value, "-") || strings.ContainsAny(value, "\x00\n") {
			return fmt.Errorf("%s: %s is not a value the CLI takes", name, field)
		}
	}
	return nil
}
func (a Request) Mode() string {
	mode := "--dry-run"
	if a.Apply {
		mode = "--detach"
	}
	return mode
}
func (a Request) AppendFlags(cli []string) []string {
	for flag, value := range map[string]string{"--agent": a.Agent, "--label": a.Label, "--lead": a.Lead, "--reason": a.Reason} {
		if value != "" {
			cli = append(cli, flag, value)
		}
	}
	return cli
}
