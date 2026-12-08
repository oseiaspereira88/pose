package pose

import (
	"errors"
	"testing"
)

// Batch round 15, continuation DraftCheckerSetupLoss: a draft check that
// cannot be set up is an error, never a reviewer started without it.
func TestADraftCheckThatCannotBeSetUpIsAnError(t *testing.T) {
	ok := func() (string, error) { return "/x", nil }
	broken := func() (string, error) { return "", errors.New("unavailable") }
	for name, c := range map[string][2]func() (string, error){"context": {broken, ok}, "executable": {ok, broken}} {
		if env, err := reviewDraftCheckEnv(c[0], c[1]); err == nil {
			t.Errorf("%s failure gave env %v and no error", name, env)
		}
	}
	if env, err := reviewDraftCheckEnv(ok, ok); err != nil || len(env) != 2 {
		t.Fatalf("a working setup: %v %v", env, err)
	}
}
