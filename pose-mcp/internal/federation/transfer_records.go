package federation

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// ReadFiles is the view a reader takes of an operation's files.
type ReadFiles interface {
	Lstat(name string) (fs.FileInfo, error)
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	EvalSymlinks(name string) (string, error)
}

// osFiles is the filesystem itself: a transfer plans and writes against the
// live projects, never a snapshot of them.
type osFiles struct{}

func (osFiles) Lstat(name string) (fs.FileInfo, error)     { return os.Lstat(name) }
func (osFiles) ReadFile(name string) ([]byte, error)       { return os.ReadFile(name) }
func (osFiles) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(name) }
func (osFiles) EvalSymlinks(name string) (string, error)   { return filepath.EvalSymlinks(name) }

// InstanceLayout resolves a layout-1 name under the instance directory: Rel
// to its project-relative path in root's layout, Spellings to the path of
// every layout.
type InstanceLayout struct {
	Rel       func(root, name string) string
	Spellings func(name string) []string
}

// TransferRecords are the plans, receipts and redirects one project keeps.
// Reads go through Files; the writes always go to the filesystem.
type TransferRecords struct {
	Layout InstanceLayout
	Files  ReadFiles
	Root   string
}

// RecordsIn binds the records of the project at root to an operation's files.
func (l InstanceLayout) RecordsIn(files ReadFiles, root string) TransferRecords {
	if files == nil {
		files = osFiles{}
	}
	return TransferRecords{Layout: l, Files: files, Root: root}
}

func (r TransferRecords) path(name string) string {
	return filepath.Join(r.Root, filepath.FromSlash(r.Layout.Rel(r.Root, name)))
}

func (r TransferRecords) RedirectPath(slug string) string {
	if !filepath.IsLocal(slug) {
		return ""
	}
	return filepath.Join(r.path("transfers/redirects"), slug+".json")
}

func (r TransferRecords) redirected(slug string) bool {
	_, err := os.Lstat(r.RedirectPath(slug))
	return err == nil
}

func (r TransferRecords) OperationDir(operationID string) string {
	return filepath.Join(r.path("transfers"), operationID)
}

func (r TransferRecords) planRel(operationID string) string {
	return r.Layout.Rel(r.Root, "transfers/"+operationID+"/plan.json")
}

func (r TransferRecords) PlanFile(operationID string) string {
	return filepath.Join(r.OperationDir(operationID), "plan.json")
}

// TransferListing is what one read of a project's transfer directory found: either a state
// that holds for every identity (code), or the plans of its operations in directory order. A
// plan that did not read stays in its place with its error, so the order in which a bad entry
// is met is the order of a fresh read.
type TransferListing struct {
	code    string
	entries []TransferEntry
}

type TransferEntry struct {
	name string
	plan SpecTransferPlan
	err  error
}

func (r TransferRecords) List() TransferListing {
	transfersDir := r.path("transfers")
	info, err := r.Files.Lstat(transfersDir)
	if os.IsNotExist(err) {
		return TransferListing{}
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(r.Files, r.Root, transfersDir) {
		return TransferListing{code: "transfer-state-invalid"}
	}
	entries, err := r.Files.ReadDir(transfersDir)
	if err != nil {
		return TransferListing{code: "transfer-state-unavailable"}
	}
	if len(entries) > maxSpecTransferOperationsRead {
		return TransferListing{code: "transfer-state-invalid"}
	}
	var listing TransferListing
	for _, entry := range entries {
		if !entry.IsDir() || !IsTransferID(entry.Name()) {
			continue
		}
		plan, err := r.Plan(entry.Name())
		listing.entries = append(listing.entries, TransferEntry{name: entry.Name(), plan: plan, err: err})
	}
	return listing
}

// incompleteTransferFor reads the transfer directory for one identity.
func (r TransferRecords) Incomplete(identity core.ArtifactRef) (string, bool) {
	return r.IncompleteIn(identity, r.List())
}

// incompleteTransferIn answers for one identity from a listing, which an operation reads once
// and every resolution of the operation then shares.
func (r TransferRecords) IncompleteIn(identity core.ArtifactRef, listing TransferListing) (string, bool) {
	if listing.code != "" {
		return listing.code, true
	}
	for _, entry := range listing.entries {
		plan, err := entry.plan, entry.err
		if err != nil || plan.OperationID != entry.name {
			return "transfer-state-invalid", true
		}
		impacted := false
		for _, impact := range plan.ImpactedReferences {
			if impact.ProjectID == identity.Project && impact.Owner == identity {
				impacted = true
				break
			}
		}
		if plan.Source != identity && plan.Destination != identity && !impacted {
			continue
		}
		status, err := r.Status(entry.name, identity.Project)
		if err == nil && status.Phase != "activated" {
			return entry.name, true
		}
		if err != nil {
			return "transfer-state-invalid", true
		}
	}
	return "", false
}

func (r TransferRecords) Redirect(identity core.ArtifactRef, capable func() error) (SpecTransferRedirect, bool, error) {
	if !filepath.IsLocal(identity.Slug) {
		return SpecTransferRedirect{}, false, transferError("invalid-spec-redirect")
	}
	path := r.RedirectPath(identity.Slug)
	redirectRel, _ := filepath.Rel(r.Root, path)
	if err := transferPathClean(r.Files, r.Root, filepath.ToSlash(redirectRel)); err != nil {
		return SpecTransferRedirect{}, false, transferError("invalid-spec-redirect")
	}
	info, err := r.Files.Lstat(path)
	if os.IsNotExist(err) {
		return SpecTransferRedirect{}, false, nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !pathWithin(r.Files, r.Root, path) {
		return SpecTransferRedirect{}, false, transferError("invalid-spec-redirect")
	}
	if info.Size() > 64<<10 {
		return SpecTransferRedirect{}, false, transferError("redirect-too-large")
	}
	raw, err := r.Files.ReadFile(path)
	if err != nil {
		return SpecTransferRedirect{}, false, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var redirect SpecTransferRedirect
	if err := decoder.Decode(&redirect); err != nil {
		return redirect, false, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	expectedRedirect := SpecTransferSchemaVersion
	if redirect.Mode == SpecTransferModeReconcileTerminal {
		expectedRedirect = SpecReconcileSchemaVersion
	} else if redirect.Mode != "" || len(redirect.OpenObligations) != 0 {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	if redirect.SchemaVersion != expectedRedirect || !IsTransferID(redirect.OperationID) || redirect.Source != identity || validateTransferIdentity(redirect.Destination) != nil || redirect.Destination.Project == identity.Project {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	if err := capable(); err != nil {
		return redirect, false, err
	}
	planRel := r.planRel(redirect.OperationID)
	if err := transferPathClean(r.Files, r.Root, planRel); err != nil {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	plan, err := r.Plan(redirect.OperationID)
	if err != nil || r.Layout.ValidatePlan(plan) != nil || plan.Source != redirect.Source || plan.Destination != redirect.Destination || plan.Request.Mode != redirect.Mode || !bytes.Equal(PlanRedirect(plan), core.CanonicalJSON(redirect)) {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	status, err := r.Status(redirect.OperationID, identity.Project)
	if err != nil || status.Phase != "activated" {
		return redirect, false, transferError("invalid-spec-redirect")
	}
	return redirect, true, nil
}

func (r TransferRecords) Plan(operationID string) (SpecTransferPlan, error) {
	path := r.PlanFile(operationID)
	var plan SpecTransferPlan
	info, err := r.Files.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return plan, transferError("invalid-plan")
	}
	raw, err := r.Files.ReadFile(path)
	if err != nil {
		return plan, err
	}
	if len(raw) > 2<<20 {
		return plan, transferError("plan-too-large")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return plan, transferError("invalid-plan")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return plan, transferError("invalid-plan")
	}
	if plan.SchemaVersion != expectedTransferPlanSchema(plan) || !IsTransferID(plan.OperationID) || plan.OperationID != OperationID(plan) || plan.Digest == "" || plan.Digest != PlanDigest(plan) {
		return plan, transferError("plan-digest-mismatch")
	}
	return plan, nil
}

func (r TransferRecords) Status(operationID, projectID string) (SpecTransferStatus, error) {
	status := SpecTransferStatus{SchemaVersion: SpecTransferSchemaVersion, OperationID: operationID, ProjectID: projectID}
	if !IsTransferID(operationID) {
		return status, transferError("invalid-operation-id")
	}
	planRel := r.planRel(operationID)
	if err := transferPathClean(r.Files, r.Root, planRel); err != nil {
		return status, transferError("operation-not-found")
	}
	plan, err := r.Plan(operationID)
	if err != nil {
		return status, transferError("operation-not-found")
	}
	if projectID == "" {
		projectID = plan.Source.Project
	}
	if !slices.Contains(plan.AffectedProjects, projectID) {
		return status, transferError("operation-not-found")
	}
	status.ProjectID, status.PlanDigest, status.Source, status.Destination = projectID, plan.Digest, plan.Source, plan.Destination
	status.Phase = "planned"
	journal := filepath.Join(r.OperationDir(operationID), "journal")
	journalRel, _ := filepath.Rel(r.Root, journal)
	if err := transferPathClean(r.Files, r.Root, filepath.ToSlash(journalRel)); err != nil {
		return status, transferError("journal-unavailable")
	}
	entries, err := r.Files.ReadDir(journal)
	if err != nil {
		if os.IsNotExist(err) {
			return status, nil
		}
		return status, transferError("journal-unavailable")
	}
	if len(entries) > maxSpecTransferJournalEntries {
		return status, transferError("journal-invalid")
	}
	phaseRank := map[string]int{"planned": 0, "prepared": 1, "source-retired": 2, "activated": 3}
	seenPhases := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		receiptPath := filepath.Join(journal, entry.Name())
		info, err := r.Files.Lstat(receiptPath)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > 256<<10 {
			return status, transferError("journal-invalid")
		}
		raw, err := r.Files.ReadFile(receiptPath)
		if err != nil {
			return status, transferError("journal-unavailable")
		}
		var receipt SpecTransferReceipt
		if json.Unmarshal(raw, &receipt) != nil || receipt.SchemaVersion != SpecTransferSchemaVersion || receipt.OperationID != operationID || receipt.PlanDigest != plan.Digest {
			return status, transferError("journal-invalid")
		}
		if entry.Name() != receipt.Phase+".json" || phaseRank[receipt.Phase] == 0 && receipt.Phase != "planned" || seenPhases[receipt.Phase] {
			return status, transferError("journal-invalid")
		}
		if !slices.Contains(plan.AffectedProjects, receipt.ProjectID) || receipt.Phase == "source-retired" && receipt.ProjectID != plan.Source.Project {
			return status, transferError("journal-invalid")
		}
		seenPhases[receipt.Phase] = true
		if receipt.ProjectID == projectID && phaseRank[receipt.Phase] > phaseRank[status.Phase] {
			status.Phase, status.UpdatedAt = receipt.Phase, receipt.RecordedAt
		}
	}
	return status, nil
}

func (r TransferRecords) sourceRetired(plan SpecTransferPlan) bool {
	sourcePath := filepath.Join(r.Root, filepath.FromSlash(plan.SourcePath))
	archivePath := filepath.Join(r.OperationDir(plan.OperationID), "source-spec.md")
	redirectPath := r.RedirectPath(plan.Source.Slug)
	for path, expected := range map[string]string{
		sourcePath:   plan.SourceStubDigest,
		archivePath:  plan.SourceDigest,
		redirectPath: plan.SourceRedirectDigest,
	} {
		raw, err := os.ReadFile(path)
		if err != nil || core.DigestHex(raw) != expected {
			return false
		}
	}
	status, err := r.Status(plan.OperationID, plan.Source.Project)
	return err == nil && (status.Phase == "source-retired" || status.Phase == "activated")
}

// VerifiedTransferStub reports whether raw is the redirect stub a completed
// transfer or reconciliation left for slug in the project at root, and names
// the canonical task. The redirect, its plan and its activation receipt must
// verify, and the file must be byte-identical to the rendered stub.
func (r TransferRecords) VerifiedStub(slug, raw string, capable func() error) (core.ArtifactRef, bool) {
	path := r.RedirectPath(slug)
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Size() > 64<<10 {
		return core.ArtifactRef{}, false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return core.ArtifactRef{}, false
	}
	var probe SpecTransferRedirect
	if json.Unmarshal(content, &probe) != nil || probe.Source.Slug != slug {
		return core.ArtifactRef{}, false
	}
	redirect, ok, err := r.Redirect(probe.Source, capable)
	if err != nil || !ok || raw != RedirectStub(redirect.Source, redirect.Destination) {
		return core.ArtifactRef{}, false
	}
	return redirect.Destination, true
}

func (r TransferRecords) EnsureOperation(operationID string) error {
	base := r.path("transfers")
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, r.Root, base) {
		return transferError("path-escape")
	}
	path := r.OperationDir(operationID)
	if info, err := os.Lstat(path); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, r.Root, path) {
			return transferError("path-escape")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return CreateDirectory(path)
}

func (r TransferRecords) ensureJournal(operationID string) error {
	if err := r.EnsureOperation(operationID); err != nil {
		return err
	}
	path := filepath.Join(r.OperationDir(operationID), "journal")
	if info, err := os.Lstat(path); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !pathWithin(osFiles{}, r.Root, path) {
			return transferError("path-escape")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return CreateDirectory(path)
}

func (r TransferRecords) Record(plan SpecTransferPlan, projectID, phase string, files []string, now time.Time) error {
	if err := r.ensureJournal(plan.OperationID); err != nil {
		return err
	}
	path := filepath.Join(r.OperationDir(plan.OperationID), "journal", phase+".json")
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return transferError("path-escape")
	}
	if raw, err := os.ReadFile(path); err == nil {
		var existing SpecTransferReceipt
		if json.Unmarshal(raw, &existing) != nil || existing.SchemaVersion != SpecTransferSchemaVersion || existing.OperationID != plan.OperationID || existing.PlanDigest != plan.Digest || existing.ProjectID != projectID || existing.Phase != phase {
			return transferError("append-only-record-conflict")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	receipt := SpecTransferReceipt{SchemaVersion: SpecTransferSchemaVersion, OperationID: plan.OperationID, PlanDigest: plan.Digest, ProjectID: projectID, Phase: phase, Files: uniqueStrings(files), RecordedAt: now.UTC().Format(time.RFC3339Nano)}
	return WriteExclusive(path, core.CanonicalJSON(receipt))
}

func transferPathClean(files ReadFiles, root, relative string) error {
	if relative == "" || filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" {
		return transferError("path-escape")
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return transferError("path-escape")
	}
	base, err := files.EvalSymlinks(root)
	if err != nil {
		return transferError("path-escape")
	}
	current := base
	for _, part := range strings.Split(clean, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := files.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return transferError("path-escape")
		}
		rel, err := filepath.Rel(base, current)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return transferError("path-escape")
		}
	}
	return nil
}

func pathWithin(files ReadFiles, root, path string) bool {
	within, err := core.PathWithin(files, root, path)
	return err == nil && within
}
