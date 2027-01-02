package federation

import (
	"errors"
	"time"
)

// TransferSpec is what a transfer reads of a spec.
type TransferSpec struct {
	Slug, Status, Path, Body string
	DependsOn                []string
}

// TransferRoadmap is a roadmap and every reference a transfer may rewrite in it.
type TransferRoadmap struct {
	Slug string
	Refs []string
}

// TransferRequestView is an action request of the source project. Live is one
// still open or answered.
type TransferRequestView struct {
	ID, Origin, Project, State string
	Live                       bool
}

// ErrSpecAbsent and ErrSpecConflict are the two refusals of TransferProject.Spec
// a new destination tells apart.
var (
	ErrSpecAbsent   = errors.New("spec absent")
	ErrSpecConflict = errors.New("spec identity conflict")
)

// TransferProject is one project as the operation sees it. Root is where the
// package writes; the functions read through the operation's own binding.
type TransferProject struct {
	Root  string
	Files ReadFiles
	// Capable refuses a project that did not adopt spec transfers.
	Capable  func() error
	Spec     func(slug string) (TransferSpec, error)
	Specs    func() ([]TransferSpec, error)
	Roadmaps func() ([]TransferRoadmap, error)
	// Terminal reports a closed spec.
	Terminal func(slug string) bool
	// Revision is the head of a checkout whose top is the project root.
	Revision func() (string, error)
	Requests func() ([]TransferRequestView, error)
	// Invalidate closes one request of the source. A request that is no
	// longer open is not an error.
	Invalidate func(id, execution, reason, key string) error
}

// TransferText edits spec and roadmap documents.
type TransferText struct {
	SetLifecycle      func(content, slug, status string) string
	RewriteReferences func(content string, refs []string, replacement string, roadmap bool) string
	Frontmatter       func(content string) (map[string]string, string)
}

// Transfers plans, applies and recovers authority transfers between projects.
// It is the only writer of another project: the caller supplies what it may
// open and who authorized it.
type Transfers struct {
	Layout InstanceLayout
	Text   TransferText
	Now    func() time.Time
	// Projects are the registered ids; Open is nil without a registry.
	Projects  func() []string
	Open      func(id string) (TransferProject, error)
	Authorize func(id string) bool
	// Guard runs callback holding the write lease of every affected project,
	// on projects bound to that lease.
	Guard func(plan SpecTransferPlan, authorized map[string]bool, operation string, callback func(Transfers) error) error
	// Lock takes the transfer lock of each affected project and the lifecycle
	// lock of both specs, and returns their release.
	Lock func(plan SpecTransferPlan) (func(), error)
}

func (t Transfers) records(project TransferProject) TransferRecords {
	return t.Layout.RecordsIn(osFiles{}, project.Root)
}

func (t Transfers) path(root, name string) string {
	return t.Layout.RecordsIn(osFiles{}, root).path(name)
}

func (t Transfers) authorized(id string) bool { return t.Authorize == nil || t.Authorize(id) }
