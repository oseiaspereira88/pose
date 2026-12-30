package pose

type acceptanceCatalogue struct {
	root    string
	roadmap func(string) (*Roadmap, error)
	spec    func(string) (*Spec, error)
}

func acceptanceCatalogueFor(s Store) acceptanceCatalogue {
	return acceptanceCatalogue{root: s.Root, roadmap: Roadmaps(s.Root, s.FS).Get, spec: Specs(s).Get}
}

type AcceptanceReader struct {
	acceptanceCatalogue
	files         Files
	indexMaterial bool
	closed        func(string) bool
}

func AcceptanceFor(s Store) AcceptanceReader {
	return AcceptanceReader{
		acceptanceCatalogue: acceptanceCatalogueFor(s),
		files:               FilesOrNative(s.FS),
		closed:              closeoutDependenciesFor(s).localScopeClosed,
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
	redirect         func(ArtifactRef) (specTransferRedirect, bool, error)
	spec             func(string) (*Spec, error)
	receipt          func(string) (*CloseoutReceipt, error)
	subject          func(string) ([]string, string, []string, error)
	historical       func(ScopeRef) bool
	approved         func(string) bool
	getCloseoutState func(string, bool) (CloseoutState, error)
}

// AggregateFor rebinds all dependency reads together when a branch extends
// the cycle detector or selects a different resolver.
func AggregateFor(s Store) AggregateReader {
	return AggregateReader{
		root: s.Root, files: FilesOrNative(s.FS), project: s.Federation.ProjectID, resolver: s.Federation.Resolver,
		closeoutTrace: s.closeout.diagnostic.trace, closeoutChain: s.closeout.ancestors,
		dependencies: closeoutDependenciesFor(s),
		bind: func(project string, resolver *ArtifactResolver, chain []string) AggregateReader {
			v := s
			v.Federation.ProjectID, v.Federation.Resolver, v.closeout.ancestors = project, resolver, chain
			return AggregateFor(v)
		},
		projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		redirect: func(ref ArtifactRef) (specTransferRedirect, bool, error) {
			return readSpecTransferRedirect(FilesOrNative(s.FS), ReviewSettingsFor(s.Root, s.FS), ref)
		},
		spec:    Specs(s).Get,
		receipt: func(ref string) (*CloseoutReceipt, error) { return Receipts(s).ReadCloseoutReceipt(ref) },
		subject: func(ref string) ([]string, string, []string, error) {
			return closeoutEvaluationFor(s).closeoutSubject(ref)
		},
		historical:       func(ref ScopeRef) bool { return CloseoutPolicyFor(s).closeoutScopeHistorical(ref) },
		approved:         reviewHistoryReaderFor(s).approvedBeforeAdoption,
		getCloseoutState: Closeouts(s).getCloseoutState,
	}
}
