package release

import (
	"fmt"
	"strings"
	"time"
)

// Withdrawal is the record of a prepared cut that will never be tagged: the
// project's version passed it, and the maintainer withdrew it with a reason
// (spec pose-check-warnings-are-real R5). The cut's manifest, notes and frozen
// fragments stay as they were.
type Withdrawal struct {
	SchemaVersion int    `json:"schema_version"`
	Version       string `json:"version"`
	WithdrawnAt   string `json:"withdrawn_at"`
	Reason        string `json:"reason"`
}

// WithdrawalName is the record's file in the cut's directory.
const WithdrawalName = "withdrawn.json"

func NewWithdrawal(version, reason string, at time.Time) Withdrawal {
	return Withdrawal{SchemaVersion: 1, Version: version, WithdrawnAt: at.UTC().Format(time.RFC3339), Reason: strings.TrimSpace(reason)}
}

// ReadWithdrawal reads the record of version; decode refuses unknown fields
// and trailing data.
func ReadWithdrawal(raw []byte, version string, decode func([]byte, any) error) (Withdrawal, error) {
	var w Withdrawal
	if err := decode(raw, &w); err != nil {
		return Withdrawal{}, fmt.Errorf("%s is not a withdrawal record: %w", WithdrawalName, err)
	}
	if w.SchemaVersion != 1 || w.Version != version || strings.TrimSpace(w.Reason) == "" || w.WithdrawnAt == "" {
		return Withdrawal{}, fmt.Errorf("%s does not withdraw %s with a reason and a date", WithdrawalName, version)
	}
	return w, nil
}

// CutState is what decides whether a cut can still be tagged.
type CutState struct {
	Manifest, Tagged, Events func() bool
	// Passed reports that the project's version is past the cut's.
	Passed func() bool
}

// Untaggable reports a cut never tagged and with no event that the project's
// version has passed.
func (c CutState) Untaggable() bool { return !c.Tagged() && !c.Events() && c.Passed() }

// WithdrawalBar says why a cut cannot be withdrawn, or "": only a prepared cut
// with no tag and no event, which the project's version passed.
func (c CutState) WithdrawalBar() string {
	switch {
	case !c.Manifest():
		return "it has no readable manifest"
	case c.Tagged():
		return "it is tagged"
	case c.Events():
		return "it has release events"
	case !c.Passed():
		return "the project's version has not passed it; it can still be tagged"
	}
	return ""
}
