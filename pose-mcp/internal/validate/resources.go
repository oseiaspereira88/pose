package validate

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Resources is what a run may use. memoryKnown separates an empty
// reading from none; unresolved says a cgroup applies whose limits could not
// be located.
type Resources struct {
	CPUs        float64
	Memory      uint64
	MemoryKnown bool
	Unresolved  bool
}

func (r *Resources) limitMemory(available uint64) {
	if !r.MemoryKnown || available < r.Memory {
		r.Memory, r.MemoryKnown = available, true
	}
}

func (r *Resources) limitCPU(quota, period float64) {
	if quota > 0 && period > 0 && quota/period < r.CPUs {
		r.CPUs = quota / period
	}
}

// DefaultJobs is half the cores, bounded by the memory available at
// roughly 1.5 GiB per check — a Go test link is what filled a small machine —
// and by 8, never below 1; while the budget is not established it stays at 4
// or below.
func DefaultJobs(available Resources) int {
	jobs := int(available.CPUs / 2)
	if available.MemoryKnown {
		if byMemory := int(available.Memory / (3 << 29)); byMemory < jobs {
			jobs = byMemory
		}
	}
	if (!available.MemoryKnown || available.Unresolved) && jobs > 4 {
		jobs = 4
	}
	if jobs > 8 {
		jobs = 8
	}
	if jobs < 1 {
		jobs = 1
	}
	return jobs
}

// AllJobs is every core, bounded by the memory available at roughly
// 1.5 GiB per check, never below 1 (machine.jobs=all, spec
// pose-machine-use-settings R1).
func AllJobs(available Resources) int {
	jobs := int(available.CPUs)
	if available.MemoryKnown {
		if byMemory := int(available.Memory / (3 << 29)); byMemory < jobs {
			jobs = byMemory
		}
	}
	// Without an effective memory budget (an unresolved cgroup, or a platform
	// whose memory is not read) all is as conservative as auto (batch review
	// F1).
	if (!available.MemoryKnown || available.Unresolved) && jobs > 4 {
		jobs = 4
	}
	if jobs < 1 {
		jobs = 1
	}
	return jobs
}

// cgroupMount is one mounted cgroup hierarchy: the subtree root it exposes,
// where, and, for v1, its controllers.
type cgroupMount struct {
	root, point string
	controllers []string
	unified     bool
}

// decodeMountField undoes mountinfo's octal escapes of whitespace and
// backslashes (review round 3, B6a).
func decodeMountField(field string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(field)
}

// parseCgroupMounts reads the cgroup hierarchies of /proc/self/mountinfo.
func parseCgroupMounts(raw string) []cgroupMount {
	var mounts []cgroupMount
	for _, line := range strings.Split(raw, "\n") {
		before, after, ok := strings.Cut(line, " - ")
		fields, tail := strings.Fields(before), strings.Fields(after)
		if !ok || len(fields) < 5 || len(tail) < 3 {
			continue
		}
		mount := cgroupMount{root: decodeMountField(fields[3]), point: decodeMountField(fields[4])}
		switch tail[0] {
		case "cgroup2":
			mount.unified = true
		case "cgroup":
			mount.controllers = strings.Split(tail[2], ",")
		default:
			continue
		}
		mounts = append(mounts, mount)
	}
	return mounts
}

// visibleCgroupDirs translates a cgroup path into the directories of mount,
// innermost first, up to the mount's own root; false when the path is not in
// that subtree.
func (m cgroupMount) visibleCgroupDirs(path string) ([]string, bool) {
	// A membership that names a parent (a namespace-relative "/.." path)
	// is outside every view: it is unresolved, never joined onto the mount
	// (batch round 15, machine-use CgroupMembershipContainment).
	for _, part := range strings.Split(path, "/") {
		if part == ".." || part == "." {
			return nil, false
		}
	}
	root := strings.TrimRight(m.root, "/")
	if path != root && !strings.HasPrefix(path, root+"/") {
		return nil, false
	}
	relative := strings.TrimPrefix(path, root)
	var dirs []string
	for {
		dirs = append(dirs, strings.TrimRight(m.point, "/")+relative)
		if relative == "" {
			return dirs, true
		}
		relative = relative[:strings.LastIndex(relative, "/")]
	}
}

// EffectiveResources reads the machine's cores and available memory
// and narrows them to the limits of the process's cgroup and its visible
// ancestors, v2 and v1, located through the process's own mounts, so a
// container is judged by its budget (review rounds 1–2, B6). read is
// os.ReadFile outside tests.
func EffectiveResources(read func(string) ([]byte, error), cores int) Resources {
	found := Resources{CPUs: float64(cores)}
	if raw, err := read("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if rest, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
				if fields := strings.Fields(rest); len(fields) > 0 {
					if kib, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
						found.limitMemory(kib * 1024)
					}
				}
			}
		}
	}
	membership, err := read("/proc/self/cgroup")
	if err != nil {
		// Where cgroup hierarchies are mounted, one applies that this
		// process cannot place itself in: the budget is not established
		// (batch review, machine-use F1). Without any, none applies.
		raw, mountErr := read("/proc/self/mountinfo")
		if (mountErr == nil && len(parseCgroupMounts(string(raw))) > 0) || (mountErr != nil && !errors.Is(mountErr, os.ErrNotExist)) {
			found.Unresolved = true
		}
		return found
	}
	var mounts []cgroupMount
	if raw, err := read("/proc/self/mountinfo"); err == nil {
		mounts = parseCgroupMounts(string(raw))
	}
	number := func(path string) (uint64, bool) {
		raw, err := read(path)
		if err != nil {
			return 0, false
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
		return n, err == nil
	}
	memoryLimit := func(limitFile, usedFile string) {
		// A limit file that exists but cannot be read, or holds neither a
		// number nor "max", leaves the budget unresolved (batch review round
		// 5, memory-limit-read-failure).
		// One read of the limit is both judged and used (batch review round
		// 6, memory-limit-read-twice).
		var limit uint64
		ok := false
		if raw, err := read(limitFile); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				found.Unresolved = true
			}
		} else if text := strings.TrimSpace(string(raw)); text != "max" {
			n, perr := strconv.ParseUint(text, 10, 64)
			if perr != nil {
				found.Unresolved = true
			} else {
				limit, ok = n, true
			}
		}
		if ok && limit < 1<<62 {
			used, usedKnown := number(usedFile)
			if !usedKnown {
				// A finite limit with unknown usage is not free memory: the
				// limit still bounds it, and the budget is unresolved.
				found.Unresolved = true
			}
			if used > limit {
				used = limit
			}
			found.limitMemory(limit - used)
		}
	}
	// A hierarchy that applies but is not mounted where this process can see
	// it leaves the budget unknown, not unlimited.
	// A hierarchy can be mounted more than once, a narrower view hiding the
	// ancestors a fuller one shows: every view counts (review round 3, B6b).
	resolve := func(path string, match func(cgroupMount) bool) []string {
		var all []string
		for _, mount := range mounts {
			if match(mount) {
				if dirs, ok := mount.visibleCgroupDirs(path); ok {
					all = append(all, dirs...)
				}
			}
		}
		if len(all) == 0 {
			found.Unresolved = true
		}
		// A subtree-only view hides the ancestors above its root, whose
		// limits may still bind: without a view of the hierarchy root the
		// budget is not established (batch review round 6,
		// all-misses-hidden-cgroup-ancestors).
		reachesRoot := false
		for _, mount := range mounts {
			if match(mount) && strings.TrimRight(mount.root, "/") == "" {
				reachesRoot = true
			}
		}
		if len(all) > 0 && !reachesRoot {
			found.Unresolved = true
		}
		return all
	}
	hasController := func(name string) func(cgroupMount) bool {
		return func(m cgroupMount) bool {
			for _, controller := range m.controllers {
				if controller == name {
					return true
				}
			}
			return false
		}
	}
	v1Memory := false
	for _, mount := range mounts {
		if !mount.unified && slices.Contains(mount.controllers, "memory") {
			v1Memory = true
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(membership)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		path := strings.TrimRight(parts[2], "/")
		if parts[1] == "" {
			// The true root of a cgroup v2 hierarchy has no memory.max: one
			// at a view's root means a namespace presents a subtree as /,
			// whose hidden ancestors may still bind (batch review round 7,
			// N2).
			for _, mount := range mounts {
				if mount.unified && strings.TrimRight(mount.root, "/") == "" {
					point := strings.TrimRight(mount.point, "/")
					if _, err := read(point + "/memory.max"); err == nil {
						found.Unresolved = true
					}
					// A view whose root lists no memory controller is a
					// namespace whose parent did not delegate it: a hidden
					// ancestor may still limit (batch review round 9).
					// On a hybrid host memory belongs to a v1 hierarchy and
					// is absent from v2 by design (round 11, N51).
					if controllers, err := read(point + "/cgroup.controllers"); !v1Memory && (err != nil || !slices.Contains(strings.Fields(string(controllers)), "memory")) {
						found.Unresolved = true
					}
				}
			}
			for _, dir := range resolve(path, func(m cgroupMount) bool { return m.unified }) {
				memoryLimit(dir+"/memory.max", dir+"/memory.current")
				if cpu, err := read(dir + "/cpu.max"); err == nil {
					if fields := strings.Fields(string(cpu)); len(fields) == 2 {
						quota, errQuota := strconv.ParseFloat(fields[0], 64)
						period, errPeriod := strconv.ParseFloat(fields[1], 64)
						if errQuota == nil && errPeriod == nil {
							found.limitCPU(quota, period)
						}
					}
				}
			}
			continue
		}
		controllers := "," + parts[1] + ","
		if strings.Contains(controllers, ",memory,") {
			// The smallest limit any visible directory sets: an inherited
			// limit below it comes from an ancestor this view hides (batch
			// review round 12, N59).
			dirs := resolve(path, hasController("memory"))
			visibleMin := uint64(1 << 62)
			for _, dir := range dirs {
				if local, ok := number(dir + "/memory.limit_in_bytes"); ok && local < visibleMin {
					visibleMin = local
				}
			}
			for _, dir := range dirs {
				memoryLimit(dir+"/memory.limit_in_bytes", dir+"/memory.usage_in_bytes")
				// v1 reports the limit inherited from every ancestor, hidden
				// ones included, as memory.stat's hierarchical_memory_limit
				// (batch review round 8, N2).
				// A limit that comes from a hidden ancestor is shared with
				// siblings whose usage is not visible, and a sample without
				// the field establishes nothing: either way the budget is
				// not established (batch review round 9).
				inherited := false
				if stat, err := read(dir + "/memory.stat"); err == nil {
					for _, line := range strings.Split(string(stat), "\n") {
						if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "hierarchical_memory_limit" {
							limit, err := strconv.ParseUint(fields[1], 10, 64)
							if err != nil {
								break
							}
							inherited = true
							if limit < 1<<62 {
								// Usage that cannot be read is not zero (round
								// 11, N54).
								used, usedOK := number(dir + "/memory.usage_in_bytes")
								if !usedOK {
									found.Unresolved = true
								}
								if used > limit {
									used = limit
								}
								found.limitMemory(limit - used)
								// An inherited limit that some visible
								// directory sets is a visible ancestor's,
								// whose own limit and usage were read (round
								// 11, N53); one below every visible limit is
								// a hidden ancestor's, shared with siblings
								// this view cannot see (round 12, N59).
								if limit < visibleMin {
									found.Unresolved = true
								}
							}
						}
					}
				}
				if !inherited {
					found.Unresolved = true
				}
			}
		}
		if strings.Contains(controllers, ",cpu,") {
			for _, dir := range resolve(path, hasController("cpu")) {
				quota, okQuota := number(dir + "/cpu.cfs_quota_us")
				period, okPeriod := number(dir + "/cpu.cfs_period_us")
				if okQuota && okPeriod {
					found.limitCPU(float64(quota), float64(period))
				}
			}
		}
	}
	return found
}

type JobChoice struct {
	Mode, Source            string
	N                       int
	Invalid, FileUnreadable bool
}

// ResolveJobs keeps flag precedence and samples resources only for automatic limits.
func ResolveJobs(jobs int, verbose bool, read func() JobChoice, sample func() Resources) (int, string) {
	jobsSource := "flag"
	if jobs == 0 {
		// machine.jobs, then the engine's default (spec
		// pose-machine-use-settings R2).
		choice := read()
		// The machine is sampled only for a choice that uses it (batch
		// review round 8, N7).
		var resources Resources
		if choice.Mode != "fixed" {
			resources = sample()
		}
		switch choice.Mode {
		case "fixed":
			jobs, jobsSource = choice.N, "setting machine.jobs"
		case "all":
			jobs, jobsSource = AllJobs(resources), "setting machine.jobs=all"
			// Which branch all took is said: the memory budget, or the
			// ceiling of 4 when that budget is not established (batch review
			// round 7, N5).
			if !resources.MemoryKnown || resources.Unresolved {
				jobsSource += ", memory budget not established: at most 4"
			}
		default:
			// Where auto came from is reported, and a stored value set aside
			// says why (batch review F2).
			jobs, jobsSource = DefaultJobs(resources), "auto ("+choice.Source+")"
			if choice.Source == "setting machine.jobs" {
				jobsSource = "setting machine.jobs=auto"
			}
			if choice.Invalid {
				// A source label, never the rejected value (batch review,
				// machine-use F2).
				jobsSource = "auto: machine.jobs was set aside as not valid"
				if choice.FileUnreadable {
					jobsSource = "auto: the settings file was set aside as unreadable"
				}
			}
		}
	}
	if verbose {
		jobs, jobsSource = 1, "--verbose"
	}
	return jobs, jobsSource
}
