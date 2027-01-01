package pose

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	specapi "github.com/harne8/pose-mcp/internal/specs"
)

// replayOrigins is how many weekly forecasts a calibration recreates.
const replayOrigins = 12

// Calibration recreates past forecasts of the whole scope. At each weekly
// origin the members come from the catalogue Git had then, and the training
// stops at that instant.
type Calibration struct {
	Origins        []ReplayedForecast `json:"origins"`
	Implementation ReplayScore        `json:"implementation"`
	Acceptance     ReplayScore        `json:"acceptance"`
}

type ReplayedForecast struct {
	AsOf           time.Time         `json:"as_of"`
	Revision       string            `json:"revision,omitempty"`
	Work           int               `json:"work"`
	Unavailable    string            `json:"unavailable,omitempty"`
	Implementation *ReplayedDelivery `json:"implementation,omitempty"`
	Acceptance     *ReplayedDelivery `json:"acceptance,omitempty"`
}

// ReplayedDelivery compares one percentile pair with what happened. Outcome is
// observed, bounded, late, pending, unknown or unforecastable. Late says a
// percentile date passed with a member still open. Bounded says the closure of
// an undated member settles at least one percentile.
type ReplayedDelivery struct {
	P50       *time.Time `json:"p50"`
	P85       *time.Time `json:"p85"`
	Completed *time.Time `json:"completed_at,omitempty"`
	Outcome   string     `json:"outcome"`
	Within50  *bool      `json:"within_p50,omitempty"`
	Within85  *bool      `json:"within_p85,omitempty"`
}

// ReplayScore counts each percentile over the origins that settle it.
type ReplayScore struct {
	Scored50 int `json:"scored_p50"`
	Within50 int `json:"within_p50"`
	Scored85 int `json:"scored_p85"`
	Within85 int `json:"within_p85"`
}

func (s *ReplayScore) add(d *ReplayedDelivery) {
	if d == nil {
		return
	}
	for _, v := range []struct {
		hit            *bool
		scored, within *int
	}{{d.Within50, &s.Scored50, &s.Within50}, {d.Within85, &s.Scored85, &s.Within85}} {
		if v.hit == nil {
			continue
		}
		*v.scored++
		if *v.hit {
			*v.within++
		}
	}
}

// scoreReplay judges one replayed forecast at now. The completion lies between
// the last dated event and the last closure: a closed member without its event
// had it by then, and undated members reached the phase at no known date. An
// open member puts the completion after now. A percentile is
// settled only when both ends fall on the same side of it. Cancelled members
// left the scope.
func scoreReplay(f Forecast, work []string, dates map[string]time.Time, undated map[string]bool, current map[string]Spec, now time.Time) *ReplayedDelivery {
	d := &ReplayedDelivery{P50: f.P50, P85: f.P85, Outcome: "unforecastable"}
	if f.P50 == nil && f.P85 == nil {
		return d
	}
	var earliest, latest time.Time
	open, exact, bounded := false, 0, true
	for _, slug := range work {
		sp, known := current[slug]
		at := dates[slug]
		if sp.Status == "cancelled" {
			continue
		}
		if !at.IsZero() && !at.After(now) {
			exact++
			earliest, latest = laterOf(earliest, at), laterOf(latest, at)
			continue
		}
		if undated[slug] {
			bounded = false
			continue
		}
		if known && sp.Status != "done" {
			open = true
			continue
		}
		closed, err := time.Parse(time.DateOnly, sp.CompletedAt)
		if err != nil {
			bounded = false
			continue
		}
		exact = -len(work)
		latest = laterOf(latest, closed.Add(24*time.Hour))
	}
	if open {
		earliest, bounded = laterOf(earliest, now), false
	}
	judge := func(limit *time.Time) *bool {
		if limit == nil {
			return nil
		}
		late := open && !now.Before(*limit) || earliest.After(*limit)
		if !late && (!bounded || latest.IsZero() || latest.After(*limit)) {
			return nil
		}
		hit := !late
		return &hit
	}
	d.Within50, d.Within85 = judge(f.P50), judge(f.P85)
	settled := d.Within50 != nil || d.Within85 != nil
	switch {
	case bounded && exact > 0:
		d.Completed, d.Outcome = &latest, "observed"
	case open && settled:
		d.Outcome = "late"
	case open:
		d.Outcome = "pending"
	case settled:
		d.Outcome = "bounded"
	default:
		d.Outcome = "unknown"
	}
	return d
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// phaseDates is the last event of a phase per spec.
func phaseDates(rows []PhaseRow, phase string) map[string]time.Time {
	out := map[string]time.Time{}
	for _, row := range rows {
		for _, event := range row.Events {
			if event.Phase == phase && event.At.After(out[row.Spec]) {
				out[row.Spec] = event.At
			}
		}
	}
	return out
}

func (s FlowReader) calibrate(scope string, now time.Time, rows []PhaseRow, current map[string]Spec) (*Calibration, error) {
	tree := &catalogueHistory{root: s.root, files: s.files, batch: &gitBatchReader{root: s.root, governed: true}, blobs: map[string][]byte{}}
	defer tree.batch.close()
	ready, accepted := phaseDates(rows, "ready"), phaseDates(rows, "accepted")
	undated := map[string]bool{}
	for _, row := range rows {
		if row.undated && current[row.Spec].Status != "done" {
			undated[row.Spec] = true
		}
	}
	c := &Calibration{Origins: []ReplayedForecast{}}
	for i := 1; i <= replayOrigins; i++ {
		o := ReplayedForecast{AsOf: now.Add(-time.Duration(i) * forecastWeek)}
		revision, err := tree.revisionAt(o.AsOf)
		if err != nil {
			return nil, err
		}
		if revision == "" {
			o.Unavailable = "no revision this old"
			c.Origins = append(c.Origins, o)
			continue
		}
		o.Revision = revision
		specs, roadmaps, err := tree.catalogue(revision)
		if err != nil {
			return nil, err
		}
		work, err := s.estimateIn(func(name string) (*Roadmap, error) {
			if rm := roadmaps[name]; rm != nil {
				return rm, nil
			}
			return nil, fmt.Errorf("roadmap %s absent", name)
		}, scope, specs)
		if err != nil {
			o.Unavailable = err.Error()
			c.Origins = append(c.Origins, o)
			continue
		}
		o.Work = len(work)
		if len(work) == 0 {
			o.Unavailable = "no open work"
			c.Origins = append(c.Origins, o)
			continue
		}
		// Whether an undated member was implemented by then is not known, so it
		// counts as remaining.
		h := throughputHistory(rows, specs, o.AsOf)
		o.Implementation = scoreReplay(simulateDelivery(h.ready, o.AsOf, h.remaining(work)), work, ready, undated, current, now)
		o.Acceptance = scoreReplay(simulateDelivery(h.accepted, o.AsOf, len(work)), work, accepted, nil, current, now)
		c.Implementation.add(o.Implementation)
		c.Acceptance.add(o.Acceptance)
		c.Origins = append(c.Origins, o)
	}
	if !tree.batch.finishGoverned() {
		return nil, fmt.Errorf("incomplete catalogue history")
	}
	return c, nil
}

// catalogueHistory reads the specs and roadmaps of past revisions without a
// checkout. Most files do not change between two weeks, so blobs are kept.
type catalogueHistory struct {
	root  string
	files Files
	batch *gitBatchReader
	blobs map[string][]byte
	size  int
}

const (
	replayBlobLimit  = 4 << 20
	replayTotalLimit = 256 << 20
)

// revisionAt is the last revision of the mainline at an instant. Following the
// first parent keeps out work that had not been merged yet.
func (h *catalogueHistory) revisionAt(at time.Time) (string, error) {
	raw, err := CaptureGovernanceRawHistoryGitIn(h.files, h.root, "estimate-replay", 1024, "rev-list", "-1", "--first-parent", "--before="+at.UTC().Format(time.RFC3339), "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (h *catalogueHistory) read(id string) ([]byte, error) {
	if raw, ok := h.blobs[id]; ok {
		return raw, nil
	}
	raw, err := h.batch.read(id, replayBlobLimit)
	if err != nil {
		return nil, err
	}
	if h.size += len(raw); h.size > replayTotalLimit {
		return nil, fmt.Errorf("catalogue history is too large to replay")
	}
	h.blobs[id] = raw
	return raw, nil
}

// sectionBlobs reads the sections of a split spec from the tree.
type sectionBlobs map[string][]byte

func (b sectionBlobs) ReadFile(name string) ([]byte, error) {
	if raw, ok := b[filepath.ToSlash(name)]; ok {
		return raw, nil
	}
	return nil, fs.ErrNotExist
}

// catalogue reads both layouts: a revision older than the instance's migration
// still keeps its specs where that layout put them.
func (h *catalogueHistory) catalogue(revision string) (map[string]Spec, map[string]*Roadmap, error) {
	dirs := map[string]string{}
	args := []string{"ls-tree", "-rz", "--full-name", revision, "--"}
	for _, kind := range []string{"specs", "roadmaps"} {
		for _, dir := range instanceRelsOfEveryLayout(kind) {
			if dirs[dir] == "" {
				dirs[dir] = kind
				args = append(args, dir)
			}
		}
	}
	prefix, err := queueProjectPrefix(h.root)
	if err != nil {
		return nil, nil, err
	}
	raw, err := CaptureGovernanceRawHistoryGitIn(h.files, h.root, "estimate-replay", 32<<20, args...)
	if err != nil {
		return nil, nil, err
	}
	specs, roadmaps, split := map[string]Spec{}, map[string]*Roadmap{}, map[string]sectionBlobs{}
	for _, record := range bytes.Split(raw, []byte{0}) {
		meta, name, ok := strings.Cut(string(record), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[0] != "100644" && fields[0] != "100755" || !strings.HasSuffix(name, ".md") {
			continue
		}
		name = strings.TrimPrefix(name, prefix)
		kind, rel := "", ""
		for dir, k := range dirs {
			if r, ok := strings.CutPrefix(name, dir+"/"); ok {
				kind, rel = k, r
			}
		}
		parent, base := path.Split(rel)
		parent = strings.TrimSuffix(parent, "/")
		if kind == "" || strings.Contains(parent, "/") || strings.EqualFold(base, "README.md") || kind == "roadmaps" && parent != "" {
			continue
		}
		body, err := h.read(fields[2])
		if err != nil {
			return nil, nil, err
		}
		if kind == "roadmaps" {
			slug := strings.TrimSuffix(base, ".md")
			rm, err := specapi.ParseRoadmap(body, name, slug, false)
			if err != nil {
				return nil, nil, err
			}
			roadmaps[slug] = rm
			continue
		}
		if parent != "" && base != "spec.md" {
			if split[parent] == nil {
				split[parent] = sectionBlobs{}
			}
			split[parent][path.Join(parent, base)] = body
			continue
		}
		slug := specFilenameSlug(strings.TrimSuffix(base, ".md"))
		if parent != "" {
			slug = specFilenameSlug(parent)
			delete(split, parent)
		}
		sp, err := specapi.Parse(string(body), name, slug, false, false)
		if err != nil {
			return nil, nil, err
		}
		specs[sp.Slug] = *sp
	}
	for dir, sections := range split {
		slug := specFilenameSlug(dir)
		if _, known := specs[slug]; known {
			continue
		}
		var files []string
		for _, section := range splitSpecSectionFiles {
			if _, ok := sections[path.Join(dir, section)]; ok {
				files = append(files, path.Join(dir, section))
			}
		}
		if len(files) == 0 {
			continue
		}
		sp, err := specapi.ParseSplit(sections, dir, slug, files, false)
		if err != nil {
			return nil, nil, err
		}
		specs[slug] = *sp
	}
	return specs, roadmaps, nil
}
