package delivery

// The internals the tests in delivery_test read: those tests compose the
// package with internal/pose, which this package cannot import.

type RevisionBatch = indexRevisionBatch

func (b *indexRevisionBatch) Resolved(rev string) string { return b.resolved[rev] }

type DigestCache = trailerPatchDigestCache

const (
	CommitMarker             = batchedCommitMarker
	DigestCacheSchema        = trailerPatchDigestCacheSchema
	DigestCacheMaxBytes      = trailerPatchDigestCacheMaxBytes
	PatchRenderingVersionNow = patchRenderingVersion
)

var (
	TrailerPathListLimit    = &trailerPathListLimit
	TrailerPatchesRequested = &trailerPatchesRequested

	BatchedCommitNameStatus = batchedCommitNameStatus
	BatchedCommitPatches    = batchedCommitPatches
	GitEnvTrue              = gitEnvTrue
	MaterialGraphTree       = materialGraphTree
	PatchShowArgs           = patchShowArgs
	ReadBatchedPatches      = readBatchedPatches
	ReadIndexRevisions      = readIndexRevisions
	RenamedAwayPaths        = renamedAwayPaths
	RenderingGitEnv         = renderingGitEnv
	RepositoryIsShallow     = repositoryIsShallow
	TrailerPatchDigestKey   = trailerPatchDigestKey

	CommitHasNoParent           = Repository.commitHasNoParent
	DescriptorTrackedAtHead     = Repository.descriptorTrackedAtHead
	LoadTrailerPatchDigestCache = Repository.loadTrailerPatchDigestCache
	MaterialGraphReader         = Repository.materialGraphReader
	MaterialSetDigestAt         = Repository.materialSetDigestAt
	MaterialSetDigestFromBatch  = Repository.materialSetDigestFromBatch
	PatchReuseIsSafe            = Repository.patchReuseIsSafe
	PatchReuseState             = Repository.patchReuseState
	PathListViable              = Repository.pathListViable
	PreBaselinePaths            = Repository.preBaselinePaths
	PublishedChangeSets         = Repository.publishedChangeSets
	ResolveChangeSetFrom        = Repository.resolveChangeSet
	SaveTrailerPatchDigestCache = Repository.saveTrailerPatchDigestCache
	StreamGit                   = Repository.stream
	StreamGitBatch              = Repository.streamBatch
	TrailerPatchDigests         = Repository.trailerPatchDigests
	BatchOutput                 = Repository.batchOutput

	WriteTestFile        = writeArtifactTestFile
	TestGit              = artifactGit
	TestGitFixture       = artifactGitFixture
	TestBatchedFixture   = batchedFixture
	TestGroupGit         = groupGit
	LocalPatchAttributes = localPatchAttributes
)
