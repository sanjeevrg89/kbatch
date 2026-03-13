package envvar

import (
	"regexp"
	"sort"
	"strings"
)

// FilenameToken maps a single output-filename substitution token across
// scheduler formats. For example, "job_id" maps Slurm's %j to PBS's
// $PBS_JOBID, LSF's %J, etc.
type FilenameToken struct {
	// Canonical is the scheduler-neutral concept (e.g., "job_id").
	Canonical string

	// Tokens maps each scheduler to its filename substitution token.
	// Missing keys mean the scheduler has no equivalent token.
	Tokens map[SchedulerID]string

	// Description is a human-readable explanation.
	Description string
}

// FilenameTokenTable is the cross-reference table for filename pattern
// tokens across all schedulers.
var FilenameTokenTable = []FilenameToken{
	{
		Canonical:   "job_id",
		Tokens:      map[SchedulerID]string{Slurm: "%j", PBS: "$PBS_JOBID", LSF: "%J", GridEngine: "$JOB_ID", HTCondor: "$(ClusterId)", LoadLeveler: "$(jobid)"},
		Description: "Job identifier in output filename",
	},
	{
		Canonical:   "array_job_id",
		Tokens:      map[SchedulerID]string{Slurm: "%A"},
		Description: "Array parent job ID in output filename (Slurm only)",
	},
	{
		Canonical:   "array_index",
		Tokens:      map[SchedulerID]string{Slurm: "%a", PBS: "$PBS_ARRAY_INDEX", LSF: "%I", GridEngine: "$SGE_TASK_ID", HTCondor: "$(ProcId)", LoadLeveler: "$(stepid)"},
		Description: "Array task index in output filename",
	},
	{
		Canonical:   "job_name",
		Tokens:      map[SchedulerID]string{Slurm: "%x"},
		Description: "Job name in output filename (Slurm only)",
	},
	{
		Canonical:   "user_name",
		Tokens:      map[SchedulerID]string{Slurm: "%u"},
		Description: "User name in output filename (Slurm only)",
	},
	{
		Canonical:   "hostname",
		Tokens:      map[SchedulerID]string{Slurm: "%N", HTCondor: "$(Node)", LoadLeveler: "$(hostname)"},
		Description: "Node hostname in output filename",
	},
	{
		Canonical:   "task_id",
		Tokens:      map[SchedulerID]string{Slurm: "%t"},
		Description: "Task ID in output filename (Slurm only)",
	},
}

// TranslateFilenamePattern replaces all recognized filename tokens in
// pattern from the source scheduler format to the target scheduler format.
//
// Tokens with no equivalent in the target scheduler are left unchanged.
// The function uses single-pass replacement to correctly handle compound
// patterns like "%A_%a".
func TranslateFilenamePattern(pattern string, fromScheduler, toScheduler SchedulerID) string {
	// Build a mapping from source tokens to target tokens.
	replacements := make(map[string]string)
	for _, ft := range FilenameTokenTable {
		src, srcOK := ft.Tokens[fromScheduler]
		if !srcOK || src == "" {
			continue
		}
		dst, dstOK := ft.Tokens[toScheduler]
		if !dstOK || dst == "" {
			// No equivalent -- leave unchanged
			continue
		}
		replacements[src] = dst
	}

	if len(replacements) == 0 {
		return pattern
	}

	// Build a regex that matches any source token, longest first to
	// prevent partial matches (e.g., %A before %a would not cause issues
	// since they are distinct, but $PBS_ARRAY_INDEX before $PBS_ARRAY_ID).
	tokens := make([]string, 0, len(replacements))
	for src := range replacements {
		tokens = append(tokens, src)
	}
	// Sort by length descending for longest-match-first.
	sort.Slice(tokens, func(i, j int) bool {
		return len(tokens[i]) > len(tokens[j])
	})

	// Escape each token for regex and join with |.
	escaped := make([]string, len(tokens))
	for i, tok := range tokens {
		escaped[i] = regexp.QuoteMeta(tok)
	}
	re := regexp.MustCompile(strings.Join(escaped, "|"))

	return re.ReplaceAllStringFunc(pattern, func(match string) string {
		if dst, ok := replacements[match]; ok {
			return dst
		}
		return match
	})
}
