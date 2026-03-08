package skypilot

import (
	"fmt"
	"regexp"
	"strings"
)

// TranslationResult holds the output of HPC-to-cloud command translation.
type TranslationResult struct {
	Script   string   // transformed script body
	Warnings []string // human-readable warnings about translations made
	Changed  bool     // whether any translations were applied
}

// Package-level compiled patterns for HPC command matching.
var (
	// srunPattern matches srun with optional flags, capturing the remaining command.
	// Flags are short (-n4, -N2) or long (--ntasks=4, --nodes=2, --ntasks-per-node=1).
	srunPattern = regexp.MustCompile(`^\s*srun\s+((?:--?\w[\w-]*(?:=\S+)?\s+)*)(.+)$`)

	// mpiPattern matches mpirun, mpiexec, or ibrun with optional flags, capturing the command.
	mpiPattern = regexp.MustCompile(`^\s*(mpirun|mpiexec|ibrun)\s+((?:--?\w[\w-]*(?:=\S+)?\s+)*)(.+)$`)

	// modulePattern matches module load/purge/swap/unload commands.
	modulePattern = regexp.MustCompile(`^\s*module\s+(load|purge|swap|unload)\b(.*)$`)
)

// torchrunPrefix returns the torchrun command prefix using SkyPilot env vars.
func torchrunPrefix() string {
	return "torchrun" +
		" --nnodes=$SKYPILOT_NUM_NODES" +
		" --nproc_per_node=$SKYPILOT_NUM_GPUS_PER_NODE" +
		" --master_addr=$(head -n1 ~/sky_workdir/sky_ray_ip)"
}

// TranslateHPCCommands processes a script body line-by-line, translating HPC-specific
// commands (srun, mpirun, mpiexec, ibrun, module load/purge/swap/unload) to
// cloud-compatible equivalents using SkyPilot environment variables.
//
// numNodes is the number of nodes requested; if <= 1 and no distributed commands
// are found in the script, it returns the script unchanged with Changed=false.
func TranslateHPCCommands(scriptBody string, numNodes int) TranslationResult {
	lines := strings.Split(scriptBody, "\n")
	result := TranslationResult{
		Warnings: []string{},
	}

	var outputLines []string
	changed := false

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and comments.
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			outputLines = append(outputLines, line)
			continue
		}

		// Check for module load/purge/swap/unload.
		if m := modulePattern.FindStringSubmatch(line); m != nil {
			action := m[1]
			rest := strings.TrimSpace(m[2])
			var detail string
			if rest != "" {
				detail = fmt.Sprintf("module %s %s", action, rest)
			} else {
				detail = fmt.Sprintf("module %s", action)
			}
			outputLines = append(outputLines,
				fmt.Sprintf("# [hpcparser] Removed: %s (no module system in cloud; use pip/conda in setup section)", detail))
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Removed %s on line %d", detail, lineNum))
			changed = true
			continue
		}

		// Check for srun.
		if m := srunPattern.FindStringSubmatch(line); m != nil {
			command := strings.TrimSpace(m[2])
			originalCmd := strings.TrimSpace(line)
			outputLines = append(outputLines,
				fmt.Sprintf("# [hpcparser] Translated from: %s", originalCmd),
				fmt.Sprintf("%s %s", torchrunPrefix(), command))
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Translated srun to torchrun on line %d", lineNum))
			changed = true
			continue
		}

		// Check for mpirun/mpiexec/ibrun.
		if m := mpiPattern.FindStringSubmatch(line); m != nil {
			launcher := m[1]
			command := strings.TrimSpace(m[3])
			originalCmd := strings.TrimSpace(line)
			outputLines = append(outputLines,
				fmt.Sprintf("# [hpcparser] Translated from: %s", originalCmd),
				fmt.Sprintf("# [hpcparser] WARNING: %s translation is approximate; verify torchrun compatibility", launcher),
				fmt.Sprintf("%s %s", torchrunPrefix(), command))
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Translated %s to torchrun on line %d (approximate)", launcher, lineNum))
			changed = true
			continue
		}

		// No HPC command found; pass through unchanged.
		outputLines = append(outputLines, line)
	}

	if !changed {
		result.Script = scriptBody
		result.Changed = false
		return result
	}

	result.Script = strings.Join(outputLines, "\n")
	result.Changed = true
	return result
}
