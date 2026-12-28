package pose

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 30, N1: an enum's Values line names exactly the values the
// setting accepts.
func TestTheValuesLineNamesTheAcceptedValues(t *testing.T) {
	word := regexp.MustCompile("`([^`]+)`")
	for _, def := range settingapi.SettingDefinitions() {
		if def.Kind != settingapi.SettingKindEnum {
			continue
		}
		first, _, _ := strings.Cut(def.Reference, "\n")
		named := map[string]bool{}
		for _, m := range word.FindAllStringSubmatch(first, -1) {
			named[m[1]] = true
		}
		for _, v := range def.Allowed {
			if !named[v] {
				t.Fatalf("N1: %s's Values line does not name %q: %s", def.Key, v, first)
			}
			delete(named, v)
		}
		if len(named) > 0 {
			t.Fatalf("N1: %s's Values line names values it does not accept: %v", def.Key, named)
		}
	}
}

// Batch round 30, N2, N3, N4, N5 and N6: the reference states the
// validators and bounds the code applies, and the one-line description
// pose settings list prints keeps its earlier text.
func TestTheReferenceStatesTheValidators(t *testing.T) {
	want := map[string][]string{
		settingapi.SettingActivityActor:                     {"1 to 64 ASCII", "fail"},
		settingapi.SettingActivitySinks:                     {"at most 8 sinks", "at most 32", "1 to 48", "loopback", "housekeeping.leftover.collected"},
		settingapi.SettingWorkContractSurfaces:              {"At most 256 globs", "256 bytes"},
		settingapi.SettingMachineJobs:                       {"1.5 GiB", "--verbose", "16 CPUs"},
		settingapi.SettingReviewBatchGrouping:               {"always forms its groups"},
		settingapi.SettingHousekeepingUnownedRetentionHours: {"2,562,047", "newest modification"},
	}
	for key, phrases := range want {
		def, _ := settingapi.LookupSetting(key)
		for _, p := range phrases {
			if !strings.Contains(def.Reference, p) {
				t.Fatalf("%s's reference does not say %q", key, p)
			}
		}
	}
	def, _ := settingapi.LookupSetting(settingapi.SettingReviewBatchGroupMaxMembers)
	if def.DescriptionEN != "the most specs one review group holds, in pose review groups and in both kinds of review.batch_grouping; a group's members are reviewed one after another in one session, so the largest group sets how long a batch round takes" {
		t.Fatalf("N6: the listed description changed: %s", def.DescriptionEN)
	}
}

// Batch round 30, N7: a retention past what a duration holds does not wrap
// and collect a fresh directory.
func TestAHugeRetentionKeepsAFreshDirectory(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, "pose-fresh")
	if err := os.Mkdir(fresh, 0o755); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(fresh)
	if decision, _, _ := leftoverDecision(fresh, info, 2562048, time.Now()); decision == "collect" {
		t.Fatal("N7: a retention of 2,562,048 hours collected a fresh directory")
	}
}
