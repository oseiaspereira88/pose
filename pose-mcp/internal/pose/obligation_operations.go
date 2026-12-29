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
	producer     func(*governanceReadView, string) Store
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

func ObligationsFor(s Store) ObligationReader {
	return ObligationReader{
		root: s.Root, files: s.fsys(), project: s.FederatedProjectID, resolver: s.FederatedResolver, indexPin: s.indexPin,
		begin: func() (ObligationReader, *governanceReadView) {
			base, view := beginGovernanceReadView(s)
			return ObligationsFor(base), view
		},
		projection: func(view *governanceReadView) ObligationReader {
			return ObligationsFor(view.bindProducer(s, "projection").PinIndexes())
		},
		producer: func(view *governanceReadView, name string) Store {
			return view.bindProducer(s, name).withSpecSnapshot()
		},
		currentFiles: func() Files { return withoutGovernanceReadView(s).fsys() },
		readIndex:    IndexReads(s).ReadIndex, discover: SpecDiscoveryFor(s).discoverSpecs, roadmap: Roadmaps(s).Get,
		members: closeoutMembersFor(s), history: reviewHistoryReaderFor(s),
		milestones: Progress(s).MilestonesWithTerminalMembers, closed: s.doctorMemoClosedByReceipt,
		unreviewed: scopeLifecycleFor(s).declaredUnreviewed,
	}
}
