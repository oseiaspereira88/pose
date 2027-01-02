package pose

import fedcap "github.com/harne8/pose-mcp/internal/federation"

type acceptanceCatalogue struct {
	root    string
	roadmap func(string) (*Roadmap, error)
	spec    func(string) (*Spec, error)
}

func acceptanceCatalogueFor(s ProjectRead) acceptanceCatalogue {
	return acceptanceCatalogue{root: s.Root, roadmap: Roadmaps(s.Root, s.FS).Get, spec: Specs(s).Get}
}

type AcceptanceReader struct {
	acceptanceCatalogue
	files         Files
	indexMaterial bool
	closed        func(string) bool
}

func AcceptanceFor[S readInput](input S) AcceptanceReader {
	return acceptanceInWalk(projectRead(input), proofWalk{})
}

func acceptanceInWalk(s ProjectRead, walk proofWalk) AcceptanceReader {
	return AcceptanceReader{
		acceptanceCatalogue: acceptanceCatalogueFor(s),
		files:               FilesOrNative(s.FS),
		closed:              closeoutDependenciesFor(s, walk).localScopeClosed,
	}
}

type AggregateReader struct {
	root             string
	files            Files
	project          string
	resolver         *ArtifactResolver
	closeoutTrace    *doctorCloseoutTrace
	closeoutChain    []string
	dependencies     closeoutDependencies
	bind             func(string, *ArtifactResolver, []string) AggregateReader
	projectID        func() (string, error)
	redirect         func(ArtifactRef) (fedcap.SpecTransferRedirect, bool, error)
	spec             func(string) (*Spec, error)
	receipt          func(string) (*CloseoutReceipt, error)
	subject          func(string) ([]string, string, []string, error)
	historical       func(ScopeRef) bool
	approved         func(string) bool
	getCloseoutState func(string, bool) (CloseoutState, error)
}

// AggregateFor rebinds all dependency reads together when a branch extends
// the cycle detector or selects a different resolver.
func AggregateFor[S readInput](input S) AggregateReader {
	return aggregateInWalk(projectRead(input), proofWalk{})
}

func aggregateInWalk(s ProjectRead, walk proofWalk) AggregateReader {
	return AggregateReader{
		root: s.Root, files: FilesOrNative(s.FS), project: s.Federation.ProjectID, resolver: s.Federation.Resolver,
		closeoutTrace: walk.diagnostic.trace, closeoutChain: s.capture.policy.ancestors,
		dependencies: closeoutDependenciesFor(s, walk),
		bind: func(project string, resolver *ArtifactResolver, chain []string) AggregateReader {
			v := s
			v.Federation.ProjectID, v.Federation.Resolver, v.capture.policy.ancestors = project, resolver, chain
			return aggregateInWalk(v, walk)
		},
		projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		redirect: func(ref ArtifactRef) (fedcap.SpecTransferRedirect, bool, error) {
			return readSpecTransferRedirect(FilesOrNative(s.FS), ReviewSettingsFor(s.Root, s.FS), ref)
		},
		spec:    Specs(s).Get,
		receipt: func(ref string) (*CloseoutReceipt, error) { return receiptsInWalk(s, walk).ReadCloseoutReceipt(ref) },
		subject: func(ref string) ([]string, string, []string, error) {
			return closeoutEvaluationFor(s, walk).closeoutSubject(ref)
		},
		historical:       func(ref ScopeRef) bool { return closeoutPolicyInWalk(s, walk).closeoutScopeHistorical(ref) },
		approved:         reviewHistoryReaderFor(s).approvedBeforeAdoption,
		getCloseoutState: closeoutsInWalk(s, walk).getCloseoutState,
	}
}
