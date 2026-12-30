package cli

import (
	"bytes"
	"context"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"strings"
	"testing"
	"time"
)

func TestSkillsGateInProcessParity(t *testing.T) {
	t.Setenv("POSE_EXECUTABLE", "")
	for _, fm := range []string{validFrontmatter, "name: sample-skill"} {
		root := t.TempDir()
		writeSkill(t, root, "sample-skill", fm, "body")
		store := posemodel.Store{Root: root}
		var want bytes.Buffer
		code := cmdSkillsCheck(root, []string{"--strict"}, &want, &want)
		before := posemodel.CLISpawnAttempts()
		got, err := (posemodel.CommandAdapter{Root: store.Root}).SkillsCheck(context.Background(), true)
		if err != nil || got.ExitCode != code || got.Output != strings.TrimSpace(want.String()) || posemodel.CLISpawnAttempts() != before {
			t.Fatalf("%+v %v want %d %q", got, err, code, want.String())
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if result, err := (posemodel.CommandAdapter{Root: store.Root}).SkillsCheck(ctx, true); result != nil || err == nil {
			t.Fatal("cancelled check returned a verdict")
		}
	}
}
func TestSkillsGateRepositoryTiming(t *testing.T) {
	t.Setenv("POSE_EXECUTABLE", "")
	store := posemodel.Store{Root: "../../.."}
	before := posemodel.CLISpawnAttempts()
	started := time.Now()
	result, err := (posemodel.CommandAdapter{Root: store.Root}).SkillsCheck(context.Background(), true)
	if err != nil || result == nil || posemodel.CLISpawnAttempts() != before {
		t.Fatal(err)
	}
	t.Log("skills-check", time.Since(started), "exit", result.ExitCode, "spawns", posemodel.CLISpawnAttempts()-before)
}
