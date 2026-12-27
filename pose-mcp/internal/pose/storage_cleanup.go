package pose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"
)

// CleanupPlan selects at most one public document. A move retains every
// byte. Evidence, unknown files and private state are never purge targets.
type CleanupPlan struct {
	Schema     int          `json:"schema_version"`
	Project    string       `json:"project_id"`
	Revision   string       `json:"revision"`
	Day        string       `json:"utc_day"`
	Policy     string       `json:"policy_digest"`
	References string       `json:"references_digest"`
	Selection  string       `json:"selection,omitempty"`
	Complete   bool         `json:"complete"`
	Class      StorageClass `json:"class"`
	Action     string       `json:"action"`
	Reason     string       `json:"reason"`
	Bytes      int64        `json:"logical_bytes"`
	Recovered  int64        `json:"net_recovered_bytes"`
	Object     string       `json:"object_digest,omitempty"`
	Digest     string       `json:"plan_digest"`
}

func PlanStorageCleanup(ctx context.Context, root, selection string, now time.Time) (CleanupPlan, error) {
	var empty CleanupPlan
	g, err := storageReferenceView(ctx, root)
	if err != nil {
		return empty, err
	}
	p := CleanupPlan{Schema: 1, Project: g.project, Day: now.UTC().Format(time.DateOnly), Policy: g.policy, References: g.cleanupInputs, Selection: selection, Class: StorageUnknown, Complete: len(g.losses) == 0, Action: "keep", Reason: "no-selection", Bytes: g.inventory.Logical.Bytes}
	if g.inventory.Git != nil {
		p.Revision = g.inventory.Git.Head.Commit
	}
	binding := ""
	if selection != "" {
		family := path.Dir(selection)
		name := path.Base(selection)
		notes := family == InstanceRel(root, "knowledge")
		if !notes && family != InstanceRel(root, "reports") || path.Clean(selection) != selection || strings.ContainsAny(selection, "\\\r\n") || !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md") || ValidateArtifactPathSyntax(selection) != nil {
			return empty, errors.New("select one project knowledge note or report")
		}
		p.Class = StorageArtifact(g.inventory.Layout, selection).Custody().Class
		dir, err := OpenInstanceDir(root, family, false)
		if err != nil {
			return empty, errors.New("unavailable document directory")
		}
		defer dir.Close()
		data, info, exists, err := ReadRegularIn(dir, name, storageRecordLimit)
		if err != nil || !exists || !ownedByCurrentUser(path.Join(root, selection), info) || fileIdentity(info) == "" {
			return empty, errors.New("selected document unavailable or unowned")
		}
		p.Bytes = info.Size()
		binding = fileIdentity(info)
		p.Object = sha256Prefixed(data)
		p.Reason = "retained"
		if notes {
			fm, _ := SplitFrontmatter(string(data))
			expires, e := time.Parse(time.DateOnly, fm["expires_at"])
			if e == nil && expires.Before(now.UTC()) {
				p.Action, p.Reason = "archive", "expired-note"
			}
		} else if len(name) > 11 && name[10] == '-' {
			date, e := time.Parse(time.DateOnly, name[:10])
			if e == nil && date.Before(now.UTC().AddDate(0, 0, -120)) {
				p.Action, p.Reason = "archive", "stale-report"
			}
		}
		if g.declared {
			p.Action, p.Reason = "block", "shared-protections"
		}
		if arc, e := OpenInstanceDir(root, family+"/archive", false); e == nil {
			_, e = arc.Lstat(name)
			arc.Close()
			if !os.IsNotExist(e) {
				p.Action, p.Reason = "block", "occupied-archive"
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return empty, fmt.Errorf("unsafe archive directory")
		}
	}
	if !p.Complete || p.Revision == "" {
		p.Action, p.Reason = "block", "incomplete-coverage"
	}
	p.Digest = storageDigest([]any{"storage-cleanup/v1", p, binding})
	return p, nil
}
