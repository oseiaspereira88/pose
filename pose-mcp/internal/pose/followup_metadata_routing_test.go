package pose

import (
	"strings"
	"testing"
)

func TestFollowupMetadataCalendar(t *testing.T) {
	for _, date := range []string{"2026-99-99", "2026-02-29", "2028-2-29", "0000-01-01", "2027-04-31", "1900-02-29"} {
		_, _, _, review, _, err := ParseFollowupMeta("triage (owner:@a crit:low review:" + date + ")")
		if review != "" || !strings.Contains(err, "invalid review") {
			t.Fatal(date, review, err)
		}
	}
	for _, fields := range []string{"owner:@a owner:@a crit:low review:2028-02-29", "owner:@a crit:low review:2028-02-29 review:2028-03-01", "owner:@a crit:low review:2028-02-29 x:1", "owner: crit:low", "owner:! crit:high review:2028-02-29", "crit:low review:2028-02-29", "owner:@a"} {
		text, _, _, review, _, err := ParseFollowupMeta("triage (" + fields + ")")
		if text != "triage" || review != "" || err == "" {
			t.Fatal(fields, review, err)
		}
	}
	_, owner, _, review, _, err := ParseFollowupMeta("triage (owner:@a crit:high review:2028-02-29)")
	if err != "" || owner != "@a" || ReviewOverdue(review, review) || !ReviewOverdue(review, "2028-03-01") || ReviewOverdue("", "2028-03-01") {
		t.Fatal(owner, review, err)
	}
}
