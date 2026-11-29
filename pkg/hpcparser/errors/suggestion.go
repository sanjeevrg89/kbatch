// Package errors provides structured error types, suggestion engine, and formatters
// for HPC job script parsing diagnostics.
package errors

import (
	"regexp"
	"sort"
	"strings"
)

// LevenshteinDistance computes the minimum edit distance between two strings.
// It operates on runes for Unicode safety.
func LevenshteinDistance(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)

	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	// Use single row optimization.
	prev := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}

	for i := 1; i <= la; i++ {
		curr := make([]int, lb+1)
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min3(del, ins, sub)
		}
		prev = curr
	}
	return prev[lb]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// KnownDirectives maps scheduler names to their recognized directive flags.
var KnownDirectives = map[string][]string{
	"slurm": {
		"--job-name", "--nodes", "--ntasks", "--cpus-per-task", "--mem",
		"--mem-per-cpu", "--time", "--partition", "--account", "--qos",
		"--output", "--error", "--workdir", "--chdir", "--mail-user",
		"--mail-type", "--dependency", "--constraint", "--array", "--gres",
		"--exclusive", "--requeue", "--begin", "--nodelist", "--exclude",
	},
	"pbs": {
		"-N", "-l", "-q", "-A", "-o", "-e", "-M", "-m", "-W", "-j", "-J", "-S",
	},
	"lsf": {
		"-J", "-n", "-q", "-o", "-e", "-M", "-W", "-R", "-m", "-P", "-G", "-app", "-w",
	},
	"gridengine": {
		"-N", "-l", "-q", "-o", "-e", "-M", "-m", "-pe", "-cwd", "-V", "-S", "-t",
		"-tc", "-hold_jid", "-hold_jid_ad",
	},
	"htcondor": {
		"executable", "arguments", "universe", "request_cpus", "request_memory",
		"request_disk", "queue", "log", "output", "error", "notification", "requirements",
	},
	"loadleveler": {
		"job_name", "job_type", "class", "node", "tasks_per_node",
		"wall_clock_limit", "output", "error", "queue", "account_no",
		"dependency",
	},
}

// SuggestDirective finds the closest known directive for an unknown flag.
// It returns the best match if within the edit distance threshold, or "" if none found.
// Single-character flags (len <= 2, e.g. "-N") never get suggestions.
func SuggestDirective(unknown string, scheduler string) string {
	directives, ok := KnownDirectives[scheduler]
	if !ok {
		return ""
	}

	// Never suggest for very short inputs.
	if len(unknown) <= 2 {
		return ""
	}

	maxDist := 2
	if len(unknown) > 8 {
		maxDist = 3
	}

	type candidate struct {
		name string
		dist int
	}
	var best []candidate

	bestDist := maxDist + 1
	for _, d := range directives {
		// Skip single-char flags as candidates.
		if len(d) <= 2 {
			continue
		}
		// Exact match means the directive is known -- no suggestion needed.
		if d == unknown {
			return ""
		}
		dist := LevenshteinDistance(unknown, d)
		if dist <= maxDist && dist < bestDist {
			best = []candidate{{name: d, dist: dist}}
			bestDist = dist
		} else if dist == bestDist && dist <= maxDist {
			best = append(best, candidate{name: d, dist: dist})
		}
	}

	if len(best) == 0 {
		return ""
	}

	// Tie-break alphabetically.
	sort.Slice(best, func(i, j int) bool {
		return best[i].name < best[j].name
	})
	return best[0].name
}

// TypoPattern describes a common typo pattern with its fix and explanation.
type TypoPattern struct {
	Pattern string // regex pattern
	Fix     string // suggested fix
	Message string // explanation
}

// CommonTypos lists frequently observed typo patterns in HPC scripts.
var CommonTypos = []TypoPattern{
	{
		Pattern: `--mem\s+\d+[GMKT]?`,
		Fix:     "--mem=VALUE",
		Message: "use = instead of space for memory (e.g., --mem=4G)",
	},
	{
		Pattern: `--time\s+\d`,
		Fix:     "--time=VALUE",
		Message: "use = instead of space for time limit",
	},
	{
		Pattern: `--gres\s+gpu`,
		Fix:     "--gres=gpu:N",
		Message: "use = for gres (e.g., --gres=gpu:2)",
	},
	// Cross-scheduler array syntax confusion.
	{
		Pattern: `#SBATCH\s+.*-J\s+\d`,
		Fix:     "#SBATCH --array=RANGE",
		Message: "-J is PBS/LSF array syntax; use --array for Slurm",
	},
	{
		Pattern: `#PBS\s+.*--array`,
		Fix:     "#PBS -J RANGE",
		Message: "--array is Slurm syntax; use -J for PBS",
	},
	{
		Pattern: `#SBATCH\s+.*-t\s+\d+-\d+`,
		Fix:     "#SBATCH --array=START-END",
		Message: "-t RANGE is SGE array syntax; use --array for Slurm",
	},
	// Cross-scheduler dependency syntax confusion.
	{
		Pattern: `#SBATCH\s+.*-hold_jid`,
		Fix:     "#SBATCH --dependency=afterok:JOBID",
		Message: "-hold_jid is SGE syntax; use --dependency for Slurm",
	},
	{
		Pattern: `#PBS\s+.*--dependency`,
		Fix:     "#PBS -W depend=afterok:JOBID",
		Message: "--dependency is Slurm syntax; use -W depend for PBS",
	},
	{
		Pattern: `#SBATCH\s+.*-[Ww]\s+depend`,
		Fix:     "#SBATCH --dependency=TYPE:JOBID",
		Message: "-W depend is PBS syntax; use --dependency for Slurm",
	},
	{
		Pattern: `#\$\s+.*--dependency`,
		Fix:     "#$ -hold_jid JOBID",
		Message: "--dependency is Slurm syntax; use -hold_jid for SGE",
	},
	{
		Pattern: `#BSUB\s+.*--dependency`,
		Fix:     `#BSUB -w "done(JOBID)"`,
		Message: "--dependency is Slurm syntax; use -w for LSF",
	},
}

// compiledTypos holds pre-compiled regex patterns for CommonTypos.
var compiledTypos []*regexp.Regexp

func init() {
	compiledTypos = make([]*regexp.Regexp, len(CommonTypos))
	for i, t := range CommonTypos {
		compiledTypos[i] = regexp.MustCompile(t.Pattern)
	}
}

// DetectTypo checks a raw line against common typo patterns.
// Returns the first matching TypoPattern, or nil if no match.
func DetectTypo(rawLine string) *TypoPattern {
	for i, re := range compiledTypos {
		if re.MatchString(rawLine) {
			return &CommonTypos[i]
		}
	}
	return nil
}

// SchedulerPrefixes maps directive comment prefixes to scheduler names.
var SchedulerPrefixes = map[string]string{
	"#SBATCH": "slurm",
	"#PBS":    "pbs",
	"#BSUB":   "lsf",
	"#$":      "gridengine",
	"#@":      "loadleveler",
}

// DetectCrossScheduler checks if a line belongs to a different scheduler.
// Returns the foreign scheduler name and true if a cross-scheduler directive is found.
func DetectCrossScheduler(line string, currentScheduler string) (foreignScheduler string, found bool) {
	trimmed := strings.TrimSpace(line)
	for prefix, scheduler := range SchedulerPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			if scheduler != currentScheduler {
				return scheduler, true
			}
			// Line belongs to the current scheduler -- not foreign.
			return "", false
		}
	}
	return "", false
}
