package cli

import (
	"io"
	"testing"
)

func TestNextWorkFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"review", "--claim"}, {"spec:work", "--claim", "--agent", "one"}, {"implementation", "--claim"}, {"implementation", "--unexpected"}} {
		if cmdNextWork(t.TempDir(), args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
}

func TestNextWorkDispatchFlags(t *testing.T) {
	t.Parallel()
	f, problem := parseDelegateFlags([]string{"spec:work", "--queue-claim=ref"}, "--queue-claim")
	if problem != "" || f.reviewClaim != "ref" {
		t.Fatal(f, problem)
	}
	for _, args := range [][]string{{"--queue-claim="}, {"--queue-claim", "a", "--queue-claim=b"}} {
		if _, problem := parseDelegateFlags(args, "--queue-claim"); problem == "" {
			t.Fatal(args)
		}
	}
	if processInvocation().cmdDelegatePurpose(t.TempDir(), "smoke", []string{"spec:work", "--queue-claim=ref"}, io.Discard, io.Discard) != 2 {
		t.Fatal("smoke accepted review claim")
	}
}
