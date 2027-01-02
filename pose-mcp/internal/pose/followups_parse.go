package pose

import (
	"github.com/harne8/pose-mcp/internal/core"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

// The CLI backlog and the obligation projection read follow-ups through the
// same reader in internal/specs (spec pose-obligation-projection).
type (
	SpecFollowup     = specapi.Followup
	SpecFollowupRead = specapi.FollowupRead
)

var (
	followupBulletRE      = specapi.FollowupBulletRE
	followupDispositionRE = specapi.FollowupDispositionRE
	followupHTMLCommentRE = specapi.FollowupHTMLCommentRE
	FollowupMetaGroupRE   = specapi.FollowupMetaGroupRE
)

func ValidReviewDate(value string) bool { return specapi.ValidReviewDate(value) }

func ReviewOverdue(review, today string) bool { return specapi.ReviewOverdue(review, today) }

func ParseFollowupMeta(text string) (string, string, string, string, string, string) {
	return specapi.ParseFollowupMeta(text)
}

var KnownFollowupDispositions = specapi.KnownFollowupDispositions

func FollowupUnresolved(disposition string) bool { return specapi.FollowupUnresolved(disposition) }

// ParseSpecFollowups reads every spec's Final Report follow-ups, flat, folder and
// split layouts alike, in path order. It drops what it cannot read; callers that
// must not mistake that for "nothing is owed" use ReadSpecFollowups.
func ParseSpecFollowups(root string) []SpecFollowup {
	return ReadSpecFollowups(root).Items
}

// ReadSpecFollowups reads every spec's Final Report follow-ups, in the flat, folder and
// legacy split layouts the spec listing reads, in path order, and reports each spec it
// could not read or interpret, attributed to the spec its path names.
func ReadSpecFollowups(root string) SpecFollowupRead {
	return ReadSpecFollowupsIn(NativeFiles(), root)
}

// ReadSpecFollowupsIn reads through the operation Files binding so each
// artifact contributing follow-up coverage belongs to the caller's read view.
func ReadSpecFollowupsIn(fsys Files, root string) SpecFollowupRead {
	return readFollowupDimensions(fsys, root, &specapi.ResidualCatalog{})
}

func readFollowupDimensions(fsys Files, root string, catalog *specapi.ResidualCatalog) SpecFollowupRead {
	fsys = FilesOrNative(fsys)
	return specapi.FollowupSource{
		Files: fsys, Root: root, Dir: InstancePath(root, "specs"), DirName: InstanceRel(root, "specs"),
		Tests: func() (map[string]bool, []core.SourceLoss) { return testNamesRead(root, fsys) },
	}.Read(catalog)
}
