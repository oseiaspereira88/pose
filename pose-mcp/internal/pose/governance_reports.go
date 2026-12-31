package pose

// GovernanceReader reports observed policy, outcomes and delays. Historical
// bundle verification opens a fresh view over the original project files.
type GovernanceReader struct {
	root        string
	files       Files
	evidence    EvidenceLedger
	archive     ReviewArchive
	remediation remediationReader
	verifier    func() BundleVerifier
	validate    func(ReviewBundle, ReviewAttestation, bool) []string
	list        func(string, string) ([]Spec, error)
	startStatus func(string) (StartStatus, error)
	actions     func() ([]ActionRequestView, error)
	debt        func() (*TechDebtReportState, error)
}

func GovernanceFor[S readInput](input S) GovernanceReader {
	s := projectRead(input)
	return GovernanceReader{
		root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s), archive: ReviewArchiveFor(s),
		remediation: Remediations(s),
		verifier:    func() BundleVerifier { return Verification(Store{Root: s.Root, FS: s.FS}) },
		validate: func(b ReviewBundle, a ReviewAttestation, skip bool) []string {
			return attestationChecksFor(s).validateBundleAttestationWith(b, a, skip)
		},
		list: Specs(s).List, startStatus: Starts(s).GetStartStatus,
		actions: ActionHistoryFor(s).ListActionRequests, debt: Debt(s).AnalyzeTechDebt,
	}
}
