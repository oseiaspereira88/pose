package specs

import (
	"regexp"
	"strings"
	"time"
)

var (
	FollowupMetaGroupRE   = regexp.MustCompile(`\(([^()]*\b(?:owner|crit|review|by):[^()]*)\)\s*$`)
	FollowupReviewDateRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	FollowupOwner         = regexp.MustCompile(`^@[A-Za-z0-9][A-Za-z0-9._-]*$`)
	followupCriticalities = map[string]bool{"low": true, "medium": true, "high": true}
)

// ValidReviewDate accepts a UTC calendar day in years 0001 through 9999.
func ValidReviewDate(value string) bool {
	day, err := time.Parse(time.DateOnly, value)
	return err == nil && day.Year() > 0 && FollowupReviewDateRE.MatchString(value)
}

// ReviewOverdue compares triage dates only. The review day itself is inclusive.
func ReviewOverdue(review, today string) bool {
	return ValidReviewDate(review) && ValidReviewDate(today) && review < today
}

// ParseFollowupMeta extracts the trailing ownership group. metaErr describes
// a malformed group ("" when valid or absent); an absent group reads as
// unowned.
func ParseFollowupMeta(text string) (stripped, owner, crit, review, by, metaErr string) {
	m := FollowupMetaGroupRE.FindStringSubmatchIndex(text)
	if m == nil {
		if i := strings.LastIndex(text, "("); i >= 0 && !strings.Contains(text[i:], ")") && FollowupMetaGroupRE.MatchString(text[i:]+")") {
			return strings.TrimSpace(text), "unowned", "", "", "", "unterminated ownership group"
		}
		return strings.TrimSpace(text), "unowned", "", "", "", ""
	}
	if FollowupMetaGroupRE.MatchString(text[:m[0]]) {
		return strings.TrimSpace(text), "unowned", "", "", "", "duplicate ownership group"
	}
	group := text[m[2]:m[3]]
	stripped = strings.TrimSpace(text[:m[0]])
	owner = "unowned"
	seen := map[string]bool{}
	defer func() {
		if metaErr != "" {
			review = ""
			crit = ""
			by = ""
		}
	}()
	for _, field := range strings.Fields(group) {
		key, value, ok := strings.Cut(field, ":")
		if !ok || value == "" {
			return stripped, owner, crit, review, by, "malformed ownership field '" + field + "' (use key:value)"
		}
		if seen[key] {
			if key == "owner" {
				owner = "unowned"
			}
			return stripped, owner, crit, review, by, "duplicate ownership field '" + key + "'"
		}
		seen[key] = true
		switch key {
		case "owner":
			if value != "unowned" && !FollowupOwner.MatchString(value) {
				return stripped, owner, crit, review, by, "invalid owner (use @alias or unowned)"
			}
			owner = value
		case "crit":
			if !followupCriticalities[value] {
				return stripped, owner, crit, review, by, "invalid crit '" + value + "' (use low|medium|high)"
			}
			crit = value
		case "review":
			if !ValidReviewDate(value) {
				return stripped, owner, crit, review, by, "invalid review date '" + value + "' (use YYYY-MM-DD)"
			}
			review = value
		case "by":
			by = value
		default:
			return stripped, owner, crit, review, by, "unknown ownership field '" + key + "' (use owner|crit|review|by)"
		}
	}
	if !seen["owner"] || crit == "" || review == "" {
		return stripped, owner, crit, review, by, "incomplete ownership group (declare owner, crit and review together)"
	}
	return stripped, owner, crit, review, by, ""
}

// KnownFollowupDispositions are the dispositions a follow-up can carry. One that is not
// here is not a resolution: it is a typo, and the follow-up still owes one.
var KnownFollowupDispositions = map[string]bool{"open": true, "spawned": true, "covered": true, "duplicate": true, "done": true, "wont-do": true}

// FollowupUnresolved is the one definition of "still owes a disposition": none at all (the
// legacy format), an explicit open, or one this engine does not know.
func FollowupUnresolved(disposition string) bool {
	return disposition == "" || disposition == "open" || !KnownFollowupDispositions[disposition]
}
