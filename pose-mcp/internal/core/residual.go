package core

// FollowupRoute describes the recorded destination without changing it.
type FollowupRoute struct {
	Disposition  string   `json:"disposition"`
	Target       string   `json:"target"`
	Chain        []string `json:"chain,omitempty"`
	Reason       string   `json:"reason"`
	DecisionRefs []string `json:"decision_refs,omitempty"`
	Incomplete   bool     `json:"incomplete,omitempty"`
	Candidate    bool     `json:"candidate"`
}

// ResidualDimensions describes a source declaration. Phase restrictions remain
// exclusively on the obligation that supplied them.
type ResidualDimensions struct {
	Version     int               `json:"version"`
	Subject     string            `json:"subject"`
	Nature      string            `json:"nature"`
	Source      string            `json:"source,omitempty"`
	DeclaredFor string            `json:"declared_for,omitempty"`
	Basis       map[string]string `json:"basis,omitempty"`
	Requirement string            `json:"requirement,omitempty"`
	Portion     string            `json:"portion,omitempty"`
	TriageOwner string            `json:"triage_owner,omitempty"`
	Review      string            `json:"review,omitempty"`
	Severity    string            `json:"severity,omitempty"`
	Criticality string            `json:"criticality,omitempty"`
	Urgency     string            `json:"urgency,omitempty"`
	Implementer string            `json:"implementer,omitempty"`
	Release     string            `json:"release,omitempty"`
	Consumer    string            `json:"consumer,omitempty"`
	Route       *FollowupRoute    `json:"route,omitempty"`
	Limit       string            `json:"limit,omitempty"`
}

func (d ResidualDimensions) Description() string {
	line := "nature=" + d.Nature
	if d.Requirement != "" {
		line += " requirement=" + d.Requirement + " (" + d.Portion + ")"
	}
	if d.Release != "" {
		line += " release=" + d.Release + " consumer=" + d.Consumer
	}
	if d.Limit != "" {
		line += " — " + d.Limit
	}
	return line
}
