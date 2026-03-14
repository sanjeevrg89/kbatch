package generator

import (
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/envvar"
)

// SubstituteEnvVars replaces scheduler-specific environment variables in
// body with their equivalents for the target scheduler.
//
// For example, when converting from Slurm to PBS:
//
//	$SLURM_JOB_ID      -> $PBS_JOBID
//	${SLURM_JOB_NAME}  -> ${PBS_JOBNAME}
//
// Variables that have no equivalent in the target scheduler are left unchanged.
// Replacements are processed longest-first to avoid partial matches
// (e.g., $SLURM_JOB_NAME is replaced before $SLURM_JOB_N could match).
func SubstituteEnvVars(body string, sourceScheduler, targetScheduler string) string {
	if body == "" {
		return ""
	}

	srcID := envvar.SchedulerID(strings.ToLower(sourceScheduler))
	tgtID := envvar.SchedulerID(strings.ToLower(targetScheduler))

	if srcID == tgtID {
		return body
	}

	// Build replacement pairs from the global variable table.
	type replacement struct {
		srcVar string
		tgtVar string
	}

	var replacements []replacement
	for _, entry := range envvar.GlobalTable.Entries() {
		srcName, hasSrc := entry.Names[srcID]
		tgtName, hasTgt := entry.Names[tgtID]
		if hasSrc && srcName != "" && hasTgt && tgtName != "" {
			replacements = append(replacements, replacement{
				srcVar: srcName,
				tgtVar: tgtName,
			})
		}
	}

	if len(replacements) == 0 {
		return body
	}

	// Sort longest-first to avoid partial matches.
	sort.Slice(replacements, func(i, j int) bool {
		return len(replacements[i].srcVar) > len(replacements[j].srcVar)
	})

	// Apply replacements for both $VAR and ${VAR} forms.
	result := body
	for _, r := range replacements {
		// Replace ${VAR} form first (more specific).
		result = strings.ReplaceAll(result, "${"+r.srcVar+"}", "${"+r.tgtVar+"}")
		// Replace $VAR form.
		result = strings.ReplaceAll(result, "$"+r.srcVar, "$"+r.tgtVar)
	}

	return result
}
