package pose

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
	fedcap "github.com/harne8/pose-mcp/internal/federation"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

// The federation package plans, applies and recovers spec transfers. This
// file gives it the projects, documents and locks of an operation.

const (
	SpecTransferSchemaVersion         = fedcap.SpecTransferSchemaVersion
	SpecReconcileSchemaVersion        = fedcap.SpecReconcileSchemaVersion
	SpecTransferModeReconcileTerminal = fedcap.SpecTransferModeReconcileTerminal
)

type (
	SpecTransferRequirementMapping = fedcap.SpecTransferRequirementMapping
	SpecTransferRequest            = fedcap.SpecTransferRequest
	SpecTransferProjectRevision    = fedcap.SpecTransferProjectRevision
	SpecTransferImpact             = fedcap.SpecTransferImpact
	SpecTransferPlan               = fedcap.SpecTransferPlan
	SpecTransferAction             = fedcap.SpecTransferAction
	SpecTransferStatus             = fedcap.SpecTransferStatus
	SpecTransferFailureHook        = fedcap.SpecTransferFailureHook
)

var transferLayout = fedcap.InstanceLayout{Rel: InstanceRel, Spellings: InstanceSpellings}

func specTransferError(code string) error { return fmt.Errorf("spec-transfer: %s", code) }

func digestHex(raw []byte) string { return core.DigestHex(raw) }

func transferRecords(files Files, root string) fedcap.TransferRecords {
	return transferLayout.RecordsIn(FilesOrNative(files), root)
}

func PreviewSpecTransfer(resolver ArtifactResolver, request SpecTransferRequest, effectiveDate string) (SpecTransferPlan, error) {
	return transfersFor(resolver).Preview(request, effectiveDate)
}

func ApplySpecTransfer(resolver ArtifactResolver, plan SpecTransferPlan, expectedDigest string, authorizedProjects map[string]bool, failAfter SpecTransferFailureHook) (SpecTransferStatus, error) {
	return transfersFor(resolver).Apply(plan, expectedDigest, authorizedProjects, failAfter)
}

func ResumeSpecTransfer(resolver ArtifactResolver, projectID, operationID string, authorizedProjects map[string]bool, failAfter SpecTransferFailureHook) (SpecTransferStatus, error) {
	return transfersFor(resolver).Resume(projectID, operationID, authorizedProjects, failAfter)
}

func ReadSpecTransferStatusIn(files Files, root string, operationID, projectID string) (SpecTransferStatus, error) {
	return transferRecords(files, root).Status(operationID, projectID)
}

// ReadSpecTransferStatus reads the filesystem directly; ReadSpecTransferStatusIn
// takes the operation's files.
func ReadSpecTransferStatus(root string, operationID, projectID string) (SpecTransferStatus, error) {
	return ReadSpecTransferStatusIn(NativeFiles(), root, operationID, projectID)
}

// VerifiedTransferStub reports whether raw is the redirect stub a completed
// transfer left for slug in the project at root, and names the canonical task.
func VerifiedTransferStub(root, slug, raw string) (ArtifactRef, bool) {
	settings := ReviewSettingsFor(root, nil)
	return transferRecords(nil, root).VerifiedStub(slug, raw, func() error { return requireSpecTransferCapability(settings) })
}

func readSpecTransferRedirect(files Files, settings ReviewSettings, identity ArtifactRef) (fedcap.SpecTransferRedirect, bool, error) {
	return transferRecords(files, settings.Root).Redirect(identity, func() error { return requireSpecTransferCapability(settings) })
}

func requireSpecTransferCapability(settings ReviewSettings) error {
	policy, err := settings.GetReviewPolicy()
	if err != nil {
		return specTransferError("unsupported-policy")
	}
	if (policy.SchemaVersion != SpecAuthorityTransferPolicySchemaVersion && policy.SchemaVersion != CloseoutReviewPolicySchemaVersion) || policy.QualifiedArtifactRefsVersion != 1 || policy.SpecAuthorityTransferVersion != 1 {
		return specTransferError("spec-authority-transfer-capability-not-adopted")
	}
	return nil
}

func transferGitRevision(root string) (string, error) {
	top, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--show-toplevel"))
	if err != nil || !sameProjectRoot(NativeFiles(), root, strings.TrimSpace(string(top))) {
		return "", errors.New("not-a-project-root")
	}
	head, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--verify", "HEAD"))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(head)), nil
}

func transfersFor(resolver ArtifactResolver) fedcap.Transfers {
	out := fedcap.Transfers{
		Layout: transferLayout,
		Text:   fedcap.TransferText{SetLifecycle: specapi.SetLifecycle, RewriteReferences: specapi.RewriteTransferReferences, Frontmatter: SplitFrontmatter},
		Now:    func() time.Time { return engineEffects().Now() }, Authorize: resolver.Authorize,
		Guard: func(plan SpecTransferPlan, authorized map[string]bool, operation string, callback func(fedcap.Transfers) error) error {
			return withSpecTransferWriteGuard(resolver, plan, authorized, operation, func(guarded ArtifactResolver) error { return callback(transfersFor(guarded)) })
		},
	}
	if resolver.Roots == nil {
		return out
	}
	// The locks bind the very projects the run opened.
	opened := transferLockRoots{}
	out.Projects = resolver.Roots.Projects
	out.Open = func(id string) (fedcap.TransferProject, error) {
		project, err := resolver.Roots.StoreFor(id)
		if err != nil {
			return fedcap.TransferProject{}, err
		}
		opened[id] = transferLockRootFor(project)
		return transferProject(project), nil
	}
	out.Lock = func(plan SpecTransferPlan) (func(), error) {
		roots := transferLockRoots{}
		for _, id := range plan.AffectedProjects {
			roots[id] = opened[id]
		}
		unlock, err := lockSpecTransferRoots(roots)
		if err != nil {
			return nil, err
		}
		unlockSpecs, err := lockTransferSpecs(roots, plan)
		if err != nil {
			unlock()
			return nil, err
		}
		return func() { unlockSpecs(); unlock() }, nil
	}
	return out
}

func transferProject(s ProjectRead) fedcap.TransferProject {
	specs, settings, history := Specs(s), ReviewSettingsFor(s.Root, s.FS), ActionHistoryFor(s)
	return fedcap.TransferProject{
		Root: s.Root, Files: FilesOrNative(s.FS),
		Capable: func() error { return requireSpecTransferCapability(settings) },
		Spec: func(slug string) (fedcap.TransferSpec, error) {
			spec, err := specs.Get(slug)
			var conflict SpecIdentityConflictError
			switch {
			case err == nil:
				return transferSpec(*spec), nil
			case errors.As(err, &conflict):
				return fedcap.TransferSpec{}, fedcap.ErrSpecConflict
			case strings.HasSuffix(err.Error(), " not found"):
				return fedcap.TransferSpec{}, fedcap.ErrSpecAbsent
			}
			return fedcap.TransferSpec{}, err
		},
		Specs: func() ([]fedcap.TransferSpec, error) {
			listed, err := specs.List("", "")
			out := make([]fedcap.TransferSpec, 0, len(listed))
			for _, spec := range listed {
				out = append(out, transferSpec(spec))
			}
			return out, err
		},
		Roadmaps: func() ([]fedcap.TransferRoadmap, error) {
			listed, err := Roadmaps(s.Root, s.FS).List()
			out := make([]fedcap.TransferRoadmap, 0, len(listed))
			for _, roadmap := range listed {
				refs := append(append([]string{}, roadmap.DependsOn...), roadmap.Consumes...)
				for _, milestone := range roadmap.Milestones {
					refs = append(append(refs, milestone.Specs...), milestone.Consumes...)
					refs = append(refs, specapi.ExplicitAfterRefs(milestone.After)...)
				}
				out = append(out, fedcap.TransferRoadmap{Slug: roadmap.Slug, Refs: refs})
			}
			return out, err
		},
		Terminal: func(slug string) bool {
			state, err := Closeouts(s).GetCloseoutState("spec:" + slug)
			return err == nil && state.Terminal
		},
		Revision: func() (string, error) { return transferGitRevision(s.Root) },
		Requests: func() ([]fedcap.TransferRequestView, error) {
			views, err := history.ListActionRequests()
			out := make([]fedcap.TransferRequestView, 0, len(views))
			for _, view := range views {
				out = append(out, fedcap.TransferRequestView{ID: view.Request.ID, Origin: view.Request.Origin, Project: view.Request.Project,
					State: view.State, Live: view.State == ActionStateOpen || view.State == ActionStateAnswered})
			}
			return out, err
		},
		Invalidate: func(id, execution, reason, key string) error {
			event := ActionEvent{Type: ActionEventInvalidated, Actor: "agent:pose-spec-transfer", Execution: execution, Reason: reason, IdempotencyKey: key}
			_, err := ActionWrites(s).appendActionEvent(id, event, -1, engineEffects().Now())
			if errors.Is(err, ErrActionNotOpen) {
				return nil
			}
			return err
		},
	}
}

func transferSpec(spec Spec) fedcap.TransferSpec {
	return fedcap.TransferSpec{Slug: spec.Slug, Status: spec.Status, Path: spec.Path, Body: spec.Body, DependsOn: spec.DependsOn}
}
