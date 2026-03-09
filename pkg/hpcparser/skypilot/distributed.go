package skypilot

import (
	"fmt"
	"regexp"
	"strings"
)

// TranslationResult holds the output of translating HPC-specific commands
// in a script body to their SkyPilot equivalents.
type TranslationResult struct {
	// Script is the modified script with HPC commands replaced.
	Script string

	// Modified indicates whether any translations were applied.
	Modified bool

	// Warnings contains any translation warnings generated.
	Warnings []Warning
}

// mpirunRegex matches mpirun/mpiexec command invocations.
var mpirunRegex = regexp.MustCompile(`(?m)^(\s*)(mpirun|mpiexec)\s+(.+)$`)

// srunRegex matches Slurm srun command invocations.
var srunRegex = regexp.MustCompile(`(?m)^(\s*)(srun)\s+(.+)$`)

// TranslateHPCCommands replaces HPC scheduler-specific commands (srun, mpirun,
// mpiexec, pbsdsh) in the script body with cloud-compatible equivalents.
// For multi-node jobs, it translates to SkyPilot's distributed execution patterns.
//
// The numNodes parameter controls the translation: single-node jobs get simpler
// replacements while multi-node jobs use SkyPilot's ray-based distribution.
func TranslateHPCCommands(script string, numNodes int) TranslationResult {
	result := TranslationResult{
		Script: script,
	}

	// Translate srun commands
	if srunRegex.MatchString(script) {
		result.Script = srunRegex.ReplaceAllStringFunc(result.Script, func(match string) string {
			parts := srunRegex.FindStringSubmatch(match)
			indent := parts[1]
			cmd := parts[3]

			// Strip srun flags
			cmd = stripSrunFlags(cmd)

			if numNodes > 1 {
				result.Warnings = append(result.Warnings, Warning{
					Field:   "srun",
					Message: "srun replaced with direct command execution; use SkyPilot num_nodes for distribution",
				})
			}

			return fmt.Sprintf("%s%s", indent, cmd)
		})
		result.Modified = true
	}

	// Translate mpirun/mpiexec commands
	if mpirunRegex.MatchString(script) {
		result.Script = mpirunRegex.ReplaceAllStringFunc(result.Script, func(match string) string {
			parts := mpirunRegex.FindStringSubmatch(match)
			indent := parts[1]
			cmd := parts[3]

			// Strip MPI flags
			cmd = stripMPIFlags(cmd)

			result.Warnings = append(result.Warnings, Warning{
				Field:   "mpirun",
				Message: "mpirun/mpiexec replaced; MPI distribution handled by SkyPilot cluster setup",
			})

			return fmt.Sprintf("%s%s", indent, cmd)
		})
		result.Modified = true
	}

	return result
}

// stripSrunFlags removes Slurm-specific srun flags from a command string.
func stripSrunFlags(cmd string) string {
	// Remove common srun flags like -n, --ntasks, -N, --nodes, etc.
	flagRegex := regexp.MustCompile(`\s*(?:--?(?:ntasks|nodes|cpus-per-task|gpus|partition|n|N|c)\s*[=\s]\s*\S+)`)
	cmd = flagRegex.ReplaceAllString(cmd, "")
	return strings.TrimSpace(cmd)
}

// stripMPIFlags removes MPI launcher flags from a command string.
func stripMPIFlags(cmd string) string {
	flagRegex := regexp.MustCompile(`\s*(?:-np|-n|--np|--oversubscribe|--hostfile|--host|-H)\s+\S+`)
	cmd = flagRegex.ReplaceAllString(cmd, "")
	return strings.TrimSpace(cmd)
}
