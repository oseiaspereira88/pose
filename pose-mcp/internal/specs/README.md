# Specs and roadmaps

Parse and ParseRoadmap turn supplied text into lifecycle metadata and
milestones. BuildIndex sorts a private slice and marks conflicting slugs
with a negative position. Clone isolates mutable fields on reads.
ParseRequirementTrace binds tests and optional mutations to requirements.
ParseFollowupMeta and FollowupUnresolved interpret remaining work.

FollowupSource reads the follow-ups of every spec layout through the caller's
files and reports what it lost as core.SourceCoverage. ResidualCatalog holds
the declared nature and identity of residual work, and the routing index
follows a disposition to the spec that took it. FollowupCandidates names the
open items with a reconciliation reason. NearDuplicates groups similar text
of different specs; similarity is not equivalence.

RoadmapCatalogue reads through the operation's directory and file interfaces.
TransitionStart compares the captured bytes with both planned digests and
calls the conditional writer only for the original version.
Adapters still confine paths, resolve split files,
limit discovery, audit captured inputs and authorize lifecycle changes.
The lifecycle lock also stays with them: its owner is the process identity
that delegated runs and index generations use.
See pose-specs-and-roadmaps-package and pose-spec-catalogue-indexed-by-identity.

Run `go test ./internal/specs` from the module root. TestCatalogueProjection
checks conflicts, incomplete headers and copy isolation. TestRoadmapGateProjection
checks milestone boundaries and multiline gates.
TestFollowupSourceReadsEveryLayoutThroughItsPorts checks layouts and losses.

Catalogue opens the operation view for each Get, List and Visit. A saved
method must recheck the binding. A fallback scan must reproduce the captured
digest. Visit checks the full set and body digests after callbacks finish.
Progress combines roadmap membership with the caller's approval, receipt
and federation queries.

StartPlan evaluates readiness and binds the preview, excluding advisory
warnings. StartJournal applies, resumes and cancels under the caller's root
guard and lifecycle lock. A recorded baseline alone cannot authorize a
later write. A published transition can finish without publishing again.
