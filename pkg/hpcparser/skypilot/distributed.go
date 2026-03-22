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

	// Changed indicates whether any translations were applied.
	Changed bool

	// Warnings contains human-readable messages about translations performed.
	// Each entry describes one translation or removal.
	Warnings []string
}

// srunRe matches Slurm srun command invocations, capturing optional flags and the payload.
var srunRe = regexp.MustCompile(`(?m)^(\s*)(srun)(\s+(?:-[^\s]+\s+\S+\s+|--\w[\w-]*(?:=\S+|\s+\S+)\s+)*)(.*?)(\s*)$`)

// mpiRe matches mpirun/mpiexec invocations.
var mpiRe = regexp.MustCompile(`(?m)^(\s*)(mpirun|mpiexec)((?:\s+(?:-[a-zA-Z]+(?:\s+\S+)?|--\w[\w-]*(?:=\S+)?))*)(\s+.+?)(\s*)$`)

// ibrunRe matches ibrun invocations.
var ibrunRe = regexp.MustCompile(`(?m)^(\s*)(ibrun)((?:\s+(?:-[a-zA-Z]+(?:\s+\S+)?|--\w[\w-]*(?:=\S+)?))*)(\s+.+?)(\s*)$`)

// moduleRe matches module load/unload/purge commands.
var moduleRe = regexp.MustCompile(`(?m)^(\s*)(module\s+(?:load|unload|purge|add|rm|swap)\S*.*)(\s*)$`)

// TranslateHPCCommands replaces HPC scheduler-specific commands in the script body
// with cloud-compatible equivalents and removes commands that have no cloud analog.
//
// Translations applied:
//   - srun → torchrun with SkyPilot distributed environment variables
//   - mpirun/mpiexec → torchrun (approximate; warns user to verify)
//   - ibrun → torchrun (approximate; warns user to verify)
//   - module load/unload/purge → removed with explanatory comment
//
// The numNodes parameter is used to build the torchrun invocation.
func TranslateHPCCommands(script string, numNodes int) TranslationResult {
	result := TranslationResult{Script: script}

	lines := strings.Split(script, "\n")
	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		// Skip comments and shebangs
		if strings.HasPrefix(trimmed, "#") {
			continue
		}

		// module commands
		if moduleRe.MatchString(line) {
			original := strings.TrimSpace(line)
			comment := fmt.Sprintf("# [hpcparser] Removed: %s (no module system in cloud; use pip/conda in setup section)", original)
			lines[i] = comment
			result.Changed = true
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Removed %s on line %d (no module system in cloud)", original, lineNum))
			continue
		}

		// srun
		if srunMatch := matchSrun(line); srunMatch != "" {
			original := strings.TrimSpace(line)
			torchrun := buildTorchrun(srunMatch)
			commentLine := fmt.Sprintf("# [hpcparser] Translated from: %s", original)
			indentMatch := leadingWhitespace(line)
			lines[i] = commentLine + "\n" + indentMatch + torchrun
			result.Changed = true
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Translated srun to torchrun on line %d", lineNum))
			continue
		}

		// mpirun/mpiexec
		if cmd, payload := matchMPI(line); cmd != "" {
			original := strings.TrimSpace(line)
			torchrun := buildTorchrun(payload)
			indent := leadingWhitespace(line)
			approxComment := fmt.Sprintf("# [hpcparser] WARNING: %s translation is approximate; verify torchrun compatibility", cmd)
			commentLine := fmt.Sprintf("# [hpcparser] Translated from: %s", original)
			lines[i] = commentLine + "\n" + approxComment + "\n" + indent + torchrun
			result.Changed = true
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Translated %s to torchrun on line %d (approximate)", cmd, lineNum))
			continue
		}

		// ibrun
		if payload := matchIbrun(line); payload != "" {
			original := strings.TrimSpace(line)
			torchrun := buildTorchrun(payload)
			indent := leadingWhitespace(line)
			approxComment := fmt.Sprintf("# [hpcparser] WARNING: ibrun translation is approximate")
			commentLine := fmt.Sprintf("# [hpcparser] Translated from: %s", original)
			lines[i] = commentLine + "\n" + approxComment + "\n" + indent + torchrun
			result.Changed = true
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Translated ibrun to torchrun on line %d (approximate)", lineNum))
			continue
		}
	}

	if result.Changed {
		result.Script = strings.Join(lines, "\n")
	}

	return result
}

// matchSrun returns the command payload if the line is an srun invocation, else "".
func matchSrun(line string) string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "srun") {
		return ""
	}

	// Strip "srun" prefix
	rest := strings.TrimPrefix(trimmed, "srun")
	if rest == "" || (!strings.HasPrefix(rest, " ") && !strings.HasPrefix(rest, "\t")) {
		return ""
	}
	rest = strings.TrimSpace(rest)

	// Strip srun flags: --flag=value, --flag value, -f value
	flagRe := regexp.MustCompile(`^(?:--[\w-]+=\S+|--[\w-]+\s+\S+|-[a-zA-Z]\s+\S+|-[a-zA-Z]=\S+)\s*`)
	for {
		m := flagRe.FindString(rest)
		if m == "" {
			break
		}
		rest = strings.TrimSpace(rest[len(m):])
	}

	return rest
}

// matchMPI returns (cmd, payload) if the line is an mpirun/mpiexec invocation, else ("", "").
func matchMPI(line string) (string, string) {
	trimmed := strings.TrimSpace(line)
	var cmd string
	if strings.HasPrefix(trimmed, "mpirun") {
		cmd = "mpirun"
	} else if strings.HasPrefix(trimmed, "mpiexec") {
		cmd = "mpiexec"
	} else {
		return "", ""
	}

	rest := strings.TrimSpace(trimmed[len(cmd):])

	// Strip MPI flags
	flagRe := regexp.MustCompile(`^(?:--?\w[\w-]*(?:=\S+|\s+\S+)?)\s*`)
	for {
		m := flagRe.FindString(rest)
		if m == "" {
			break
		}
		rest = strings.TrimSpace(rest[len(m):])
	}

	return cmd, rest
}

// matchIbrun returns the command payload if the line is an ibrun invocation, else "".
func matchIbrun(line string) string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "ibrun") {
		return ""
	}
	rest := strings.TrimSpace(trimmed[len("ibrun"):])

	// Strip ibrun flags
	flagRe := regexp.MustCompile(`^(?:--?\w[\w-]*(?:=\S+|\s+\S+)?)\s*`)
	for {
		m := flagRe.FindString(rest)
		if m == "" {
			break
		}
		rest = strings.TrimSpace(rest[len(m):])
	}

	return rest
}

// buildTorchrun builds a torchrun invocation with SkyPilot distributed env vars.
func buildTorchrun(payload string) string {
	return fmt.Sprintf("torchrun --nnodes=$SKYPILOT_NUM_NODES --nproc_per_node=$SKYPILOT_NUM_GPUS_PER_NODE %s", payload)
}

// leadingWhitespace returns the leading whitespace of a line.
func leadingWhitespace(line string) string {
	for i, r := range line {
		if r != ' ' && r != '\t' {
			return line[:i]
		}
	}
	return ""
}
