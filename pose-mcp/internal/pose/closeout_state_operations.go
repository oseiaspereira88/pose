package pose

type CloseoutReader struct {
	audited   func(string) (CloseoutState, error)
	federated func(string, ArtifactResolver) CloseoutReader
	open      func() closeoutView
}

type closeoutView struct {
	root          string
	files         Files
	project       string
	resolver      *ArtifactResolver
	check         func(string) (ReviewEvaluation, error)
	child         func(string, bool) (CloseoutState, error)
	spec          func(string) (*Spec, error)
	roadmap       func(string) (*Roadmap, error)
	adjudications func(string) ([]VerifiedAdjudication, error)
	history       func(Spec) ([]Amendment, []string, error)
	target        func(string) (string, bool, string)
	lifecycle     scopeLifecycle
	judgments     func() reviewHistoryReader
	acceptance    func() AcceptanceReader
	settings      ReviewSettings
	receipts      CloseoutReceipts
	delivery      DeliveryReader
	restrictions  func(string, []string) ([]Obligation, error)
}

func Closeouts(base Store) CloseoutReader {
	return CloseoutReader{
		audited: func(ref string) (CloseoutState, error) {
			return withGovernanceReviewReadView(base, "closeout", Closeouts, func(reader CloseoutReader) (CloseoutState, error) {
				return reader.getCloseoutState(ref, true)
			}, func(state *CloseoutState, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
				applyCloseoutReadView(state, metadata, ref, audit)
			})
		},
		federated: func(project string, resolver ArtifactResolver) CloseoutReader {
			s := base
			s.Federation.ProjectID, s.Federation.Resolver = project, &resolver
			return Closeouts(s)
		},
		open: func() closeoutView {
			s := reviewOperation(base)
			return closeoutView{
				root:          s.Root,
				files:         FilesOrNative(s.FS),
				project:       s.Federation.ProjectID,
				resolver:      s.Federation.Resolver,
				check:         ReviewChecks(s).ReviewCheck,
				child:         Closeouts(s).getCloseoutState,
				spec:          Specs(s).Get,
				roadmap:       Roadmaps(s.Root, s.FS).Get,
				adjudications: Verdicts(s).SpecAdjudications,
				history:       Amendments(s).InspectAmendmentHistory,
				target:        AggregateFor(s).CloseoutMemberTarget,
				lifecycle:     scopeLifecycleFor(s),
				judgments:     func() reviewHistoryReader { return reviewHistoryReaderFor(s) },
				acceptance:    func() AcceptanceReader { return AcceptanceFor(s) },
				settings:      ReviewSettingsFor(s.Root, s.FS),
				receipts:      Receipts(s),
				delivery:      DeliveryFor(s),
				restrictions:  EffectsFor(s).GovernedEffectRestrictions}
		},
	}
}

func (r CloseoutReader) GetCloseoutState(ref string) (CloseoutState, error) { return r.audited(ref) }

// GetCloseoutStateWithFederatedAcceptance binds only the caller-authorized
// resolver, leaving the reader's original project unchanged.
func (r CloseoutReader) GetCloseoutStateWithFederatedAcceptance(ref, project string, resolver ArtifactResolver) (CloseoutState, error) {
	return r.federated(project, resolver).GetCloseoutState(ref)
}
