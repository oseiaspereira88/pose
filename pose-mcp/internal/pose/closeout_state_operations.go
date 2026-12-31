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

func Closeouts[S readInput](input S) CloseoutReader {
	return closeoutsInWalk(projectRead(input), proofWalk{})
}

func closeoutsInWalk(base ProjectRead, walk proofWalk) CloseoutReader {
	return CloseoutReader{
		audited: func(ref string) (CloseoutState, error) {
			return auditedProof(base, walk, "closeout", closeoutsInWalk, func(reader CloseoutReader) (CloseoutState, error) {
				return reader.getCloseoutState(ref, true)
			}, func(state *CloseoutState, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
				applyCloseoutReadView(state, metadata, ref, audit)
			})
		},
		federated: func(project string, resolver ArtifactResolver) CloseoutReader {
			s := base
			s.Federation.ProjectID, s.Federation.Resolver = project, &resolver
			return closeoutsInWalk(s, walk)
		},
		open: func() closeoutView {
			s, walk := reviewOperation(base, walk)
			return closeoutView{
				root:          s.Root,
				files:         FilesOrNative(s.FS),
				project:       s.Federation.ProjectID,
				resolver:      s.Federation.Resolver,
				check:         reviewChecksInWalk(s, walk).ReviewCheck,
				child:         closeoutsInWalk(s, walk).getCloseoutState,
				spec:          Specs(s).Get,
				roadmap:       Roadmaps(s.Root, s.FS).Get,
				adjudications: verdictsInWalk(s, walk).SpecAdjudications,
				history:       amendmentsInWalk(s, walk).InspectAmendmentHistory,
				target:        aggregateInWalk(s, walk).CloseoutMemberTarget,
				lifecycle:     scopeLifecycleInWalk(s, walk),
				judgments:     func() reviewHistoryReader { return reviewHistoryReaderFor(s) },
				acceptance:    func() AcceptanceReader { return acceptanceInWalk(s, walk) },
				settings:      ReviewSettingsFor(s.Root, s.FS),
				receipts:      receiptsInWalk(s, walk),
				delivery:      DeliveryFor(s),
				restrictions:  effectsInWalk(s, walk).GovernedEffectRestrictions}
		},
	}
}

func (r CloseoutReader) GetCloseoutState(ref string) (CloseoutState, error) { return r.audited(ref) }

// GetCloseoutStateWithFederatedAcceptance binds only the caller-authorized
// resolver, leaving the reader's original project unchanged.
func (r CloseoutReader) GetCloseoutStateWithFederatedAcceptance(ref, project string, resolver ArtifactResolver) (CloseoutState, error) {
	return r.federated(project, resolver).GetCloseoutState(ref)
}
