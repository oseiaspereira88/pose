package worktreeruntime

import (
	"strings"
	"testing"
)

func TestPipePolicyIsLocalAndOwnerOnly(t *testing.T) {
	const owner = "S-1-5-21-111-222-333-1001"
	if pipeSecurity(owner) != "O:S-1-5-21-111-222-333-1001D:P(A;;GA;;;S-1-5-21-111-222-333-1001)" {
		t.Fatal("expected protected DACL with exactly one allow ACE")
	}
	name := pipeName(owner, `\\server\other`)
	if !strings.HasPrefix(name, `\\.\pipe\pose-`) || strings.Contains(name, "server") || name == pipeName(owner, "another") || name == pipeName("S-1-5-18", `\\server\other`) {
		t.Fatal(name)
	}
	if !samePipePrincipal(owner, owner) || samePipePrincipal(owner, "") || samePipePrincipal("", "") || samePipePrincipal(owner, "S-1-5-18") {
		t.Fatal("peer must have the owner's SID")
	}
}
