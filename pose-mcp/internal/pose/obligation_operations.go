package pose

// ObligationReader starts a separate audited view for each projection attempt.
// Producers inherit the pinned generation with independent spec snapshots.
type ObligationReader struct {
	root         string
	files        Files
	project      string
	resolver     *ArtifactResolver
	indexPin     *IndexGenerationView
	begin        func() (ObligationReader, *governanceReadView)
	projection   func(*governanceReadView) ObligationReader
	inputs       readContinuation
	currentFiles func() Files
	readIndex    indexFileReader
	discover     func(*SourceCoverage) ([]Spec, error)
	roadmap      func(string) (*Roadmap, error)
	members      closeoutMembers
	milestones   func(string, string) ([]string, error)
	history      reviewHistoryReader
	closed       func(string) (bool, error)
	unreviewed   func(ScopeRef) string
}

func ObligationsFor[S readInput](input S) ObligationReader {
	return obligationsInWalk(projectRead(input), proofWalk{})
}

func obligationsInWalk(s ProjectRead, walk proofWalk) ObligationReader {
	return ObligationReader{
		root: s.Root, files: FilesOrNative(s.FS), project: s.Federation.ProjectID, resolver: s.Federation.Resolver, indexPin: s.capture.snapshots.index,
		begin: func() (ObligationReader, *governanceReadView) {
			base, view := beginGovernanceReadView(s)
			return ObligationsFor(base), view
		},
		projection: func(view *governanceReadView) ObligationReader {
			return ObligationsFor(PinIndexes(view.bindProducer(s, "projection")))
		},
		inputs:       continuationFor(s),
		currentFiles: func() Files { return FilesOrNative(withoutGovernanceReadView(s).FS) },
		readIndex:    IndexReads(s).ReadIndex, discover: SpecDiscoveryFor(s).discoverSpecs, roadmap: Roadmaps(s.Root, s.FS).Get,
		members: closeoutMembersInWalk(s, walk), history: reviewHistoryReaderFor(s),
		milestones: progressInWalk(s, walk).MilestonesWithTerminalMembers, closed: receiptLookupInWalk(s, walk).closed,
		unreviewed: scopeLifecycleInWalk(s, walk).declaredUnreviewed,
	}
}

// Bind resolver roots before fan-out. Each worker opens its own spec cache
// while retaining the generation pinned by the projection.
type obligationProducerInputs struct {
	files   Files
	binding ProjectBinding
}

func (s ObligationReader) producerInputs(view *governanceReadView, name string) obligationProducerInputs {
	files := view.filesFor(name)
	binding := ProjectBinding{ProjectID: s.project, Resolver: s.resolver}
	return obligationProducerInputs{files: files, binding: binding.forProducer(files, view.operation, name).withSpecSnapshots()}
}

func (s ObligationReader) openProducer(inputs obligationProducerInputs) ProjectRead {
	continuation := s.inputs
	continuation.files = inputs.files
	store := continuation.store(s.root, inputs.binding)
	store.capture.snapshots.index = s.indexPin
	return withSpecSnapshot(store)
}
