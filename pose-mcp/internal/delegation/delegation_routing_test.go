package delegation

import (
	"strings"
	"testing"
)

func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// R2, R3, D2: the vendor is detected from the session's markers, the model
// comes from --lead or routing.lead_models, and what nobody declared stays
// unknown; markers of two vendors leave the vendor unknown.
func TestSessionIdentityDetectsDeclaresAndNeverGuesses(t *testing.T) {
	cases := []struct {
		name       string
		env        map[string]string
		lead       string
		leadModels map[string]string
		vendor     string
		model      string
		source     string
		execution  bool
		warns      bool
	}{
		{"claude session", map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-1"}, "", nil, "anthropic", "unknown", ImplementationDetected, true, false},
		{"codex session with lead model", map[string]string{"CODEX_THREAD_ID": "t-1"}, "", map[string]string{"openai": "gpt-6.1-sol"}, "openai", "gpt-6.1-sol", ImplementationDetected, true, false},
		{"no session", nil, "", map[string]string{"openai": "gpt-6.1-sol"}, "unknown", "unknown", ImplementationDetected, false, false},
		{"two vendors", map[string]string{"CLAUDECODE": "1", "CODEX_THREAD_ID": "t-1"}, "", nil, "unknown", "unknown", ImplementationDetected, false, true},
		{"declared over detection", map[string]string{"CLAUDECODE": "1", "CODEX_THREAD_ID": "t-1"}, "OpenAI/GPT-X", nil, "openai", "gpt-x", ImplementationDeclared, true, false},
		{"declared vendor only", nil, "anthropic", map[string]string{"anthropic": "claude-opus-5-5"}, "anthropic", "claude-opus-5-5", ImplementationDeclared, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			id, warning, err := SessionIdentity(envOf(c.env), c.lead, c.leadModels)
			if err != nil {
				t.Fatal(err)
			}
			if id.Vendor != c.vendor || id.Model != c.model || id.Source != c.source || (id.ExecutionDigest != "") != c.execution || (warning != "") != c.warns {
				t.Fatalf("%+v warning=%q", id, warning)
			}
			if strings.Contains(id.ExecutionDigest, "t-1") || strings.Contains(id.ExecutionDigest, "s-1") {
				t.Fatal("the session reference is stored, not bound")
			}
			if err := ValidateBundleImplementation(id); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, bad := range []string{"", "unknown", "openai/unknown", "a/b/c", "Open AI"} {
		if _, _, err := SessionIdentity(envOf(nil), bad, nil); bad != "" && err == nil {
			t.Fatalf("--lead %q accepted", bad)
		}
	}
}
